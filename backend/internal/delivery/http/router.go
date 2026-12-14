package http

import (
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/config"
	"github.com/brandsrx/supay/internal/delivery/http/modules"
	"github.com/brandsrx/supay/internal/observability"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
)

// maxBodyBytes limita el tamaño del cuerpo de las peticiones (10 MB): los
// endpoints masivos aceptan hasta 500 facturas por paquete.
const maxBodyBytes int64 = 10 << 20

type v1Module interface {
	modules.Module
	RegisterV1Routes(chi.Router)
}

type AuthRoutes interface {
	RegisterPublicRoutes(chi.Router)
	RegisterProtectedRoutes(chi.Router)
}

type AuthOptions struct {
	Routes            AuthRoutes
	Tokens            AccessTokenVerifier
	Memberships       CompanyMembershipLookup
	PersonalSandbox   http.HandlerFunc
	SignedDownload    http.HandlerFunc
	APIUsage          ports.APIUsageRecorder
	CloudProvisioning http.HandlerFunc
	Readiness         http.HandlerFunc
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok","message":"Supay API running"}`))
}

// NewEmailWorkerRouter exposes only the private Cloud Tasks target. Deploying
// RUN_MODE=email-worker as a separate, IAM-private Cloud Run service allows
// email delivery to scale independently from the public API.
func NewEmailWorkerRouter(sendInvoiceEmail http.HandlerFunc) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(RequestIDHeader)
	r.Use(RecoverErrors)
	r.Use(middleware.Timeout(9 * time.Minute))
	r.Get("/health", healthHandler)
	r.Post("/internal/tasks/send-invoice-email", sendInvoiceEmail)
	return r
}

func registerModules(r chi.Router, registered []modules.Module, v1 bool) {
	for _, m := range registered {
		register := m.RegisterRoutes
		if v1 {
			if versioned, ok := m.(v1Module); ok {
				register = versioned.RegisterV1Routes
			}
		}
		if prefix := m.PathPrefix(); prefix != "" {
			r.Route(prefix, register)
		} else {
			register(r)
		}
	}
}

func registerTenantRoutes(r chi.Router, registered []modules.Module, lookup ApiKeyLookup, auth AuthOptions, v1 bool) {
	r.Group(func(protected chi.Router) {
		if auth.Tokens != nil && auth.Memberships != nil {
			protected.Use(TenantAccessMiddleware(lookup, auth.Tokens, auth.Memberships, auth.APIUsage))
		} else if lookup != nil {
			protected.Use(TenantMiddleware(lookup, auth.APIUsage))
		}
		registerModules(protected, registered, v1)
	})
}

func registerAuthRoutes(r chi.Router, auth AuthOptions) {
	if auth.Routes == nil && auth.PersonalSandbox == nil {
		return
	}
	r.Route("/auth", func(routes chi.Router) {
		if auth.Routes != nil {
			routes.Group(func(public chi.Router) {
				public.Use(RateLimitIP(1, 10, 5*time.Minute))
				auth.Routes.RegisterPublicRoutes(public)
			})
		}
		if auth.Tokens != nil {
			routes.Group(func(protected chi.Router) {
				protected.Use(UserMiddleware(auth.Tokens))
				if auth.Routes != nil {
					auth.Routes.RegisterProtectedRoutes(protected)
				}
				if auth.PersonalSandbox != nil {
					protected.Post("/sandbox", auth.PersonalSandbox)
				}
			})
		}
	})
}

// NewRouter construye el router de Chi con todas las rutas de la API.
// lookup resuelve API keys a tenants. Si lookup es nil la API queda abierta
// (útil para tests de handlers aislados).
func NewRouter(cfg config.Config, modules []modules.Module, lookup ApiKeyLookup, authOptions ...AuthOptions) http.Handler {
	if lookup == nil && !allowsMissingTenantLookup(cfg) {
		panic("tenant API key lookup no configurado fuera de un entorno de test")
	}
	r := chi.NewRouter()
	metrics := observability.DefaultMetrics()
	var auth AuthOptions
	if len(authOptions) > 0 {
		auth = authOptions[0]
	}

	r.Use(middleware.RequestID)
	r.Use(observability.HTTPMiddleware(metrics))
	r.Use(RequestIDHeader)
	r.Use(RecoverErrors)
	r.Use(middleware.Timeout(60 * time.Second))
	r.Use(LimitBody(maxBodyBytes))
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		RespondNotFound(w, "La ruta solicitada no existe en esta versión de la API.")
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		WriteErrorBody(w, http.StatusMethodNotAllowed, CodeMethodNotAllowed, "El método HTTP utilizado no está permitido para esta ruta.")
	})
	allowedOrigins := cfg.CORSAllowedOrigins
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"http://0.0.0.0:3000",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
		}
	}
	corsMiddleware := cors.New(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token", "X-Requested-With", "X-API-Key", "X-Company-ID"},
		AllowCredentials: true,
		ExposedHeaders:   []string{"X-Request-ID", "X-API-Version"},
		MaxAge:           300,
	})

	r.Use(corsMiddleware.Handler)

	r.Get("/health", healthHandler)
	if auth.Readiness != nil {
		r.Get("/ready", auth.Readiness)
	}
	if auth.SignedDownload != nil {
		r.Get("/storage/download", auth.SignedDownload)
	}
	if cfg.DeploymentMode != "cloud" || cfg.CloudMetricsEnabled {
		r.Method(http.MethodGet, "/metrics", metrics.Handler())
	}
	registerAuthRoutes(r, auth)

	// Las rutas sin versión se conservan durante la transición. /v1 es el
	// contrato público estable y permite que cada módulo adapte su payload.
	registerTenantRoutes(r, modules, lookup, auth, false)
	r.Route("/v1", func(v1 chi.Router) {
		v1.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-API-Version", "v1")
				next.ServeHTTP(w, r)
			})
		})
		v1.Get("/health", healthHandler)
		if cfg.DeploymentMode != "cloud" || cfg.CloudMetricsEnabled {
			v1.Method(http.MethodGet, "/metrics", metrics.Handler())
		}
		if cfg.DeploymentMode == "cloud" && auth.CloudProvisioning != nil {
			v1.Post("/internal/companies", auth.CloudProvisioning)
		}
		registerAuthRoutes(v1, auth)
		registerTenantRoutes(v1, modules, lookup, auth, true)
	})

	return r
}

func allowsMissingTenantLookup(cfg config.Config) bool {
	if strings.EqualFold(strings.TrimSpace(cfg.DeploymentMode), "test") {
		return true
	}
	for _, name := range []string{"GO_ENV", "APP_ENV"} {
		if strings.EqualFold(strings.TrimSpace(os.Getenv(name)), "test") {
			return true
		}
	}
	return false
}
