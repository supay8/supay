package http

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
)

const apiKeyHeader = "X-API-Key"

// ApiKeyLookup es el contrato mínimo que necesita el middleware para resolver
// una API key a un tenant. La implementación real vive en el repositorio.
type ApiKeyLookup interface {
	FindByPrefix(prefix string) (*models.ApiKey, error)
	TouchLastUsed(id string) error
}

type AccessTokenVerifier interface {
	VerifyAccessToken(raw string) (userID string, err error)
}

type CompanyMembershipLookup interface {
	HasCompanyAccess(userID, companyID string) (bool, error)
}

// TenantMiddleware autentica la petición por X-API-Key e inyecta el company_id
// en el contexto. Es el único mecanismo de resolución de tenant; no se acepta
// header X-Company-Id.
func TenantMiddleware(lookup ApiKeyLookup, recorders ...ports.APIUsageRecorder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			provided := strings.TrimSpace(r.Header.Get(apiKeyHeader))
			if provided == "" {
				writeErrorBody(w, http.StatusUnauthorized, errorBody{
					Code:    CodeUnauthorized,
					Message: "no autorizado: falta el header X-API-Key",
				})
				return
			}

			key, ok := resolveAPIKey(provided, lookup)
			if !ok {
				writeErrorBody(w, http.StatusUnauthorized, errorBody{
					Code:    CodeUnauthorized,
					Message: "no autorizado: API key inválida o inactiva",
				})
				return
			}

			companyID := key.CompanyId
			ctx := WithCompanyID(r.Context(), companyID)
			// Fallback temporal para no romper el provider SIAT durante la transición.
			ctx = fiscal.WithCompanyID(ctx, companyID)
			r = r.WithContext(ctx)
			serveAPIRequest(w, r, next, companyID, key.ID, recorders)
		})
	}
}

// UserMiddleware autentica una sesión humana sin exigir todavía una empresa.
// Se usa en /auth/me y /auth/companies.
func UserMiddleware(verifier AccessTokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, ok := authenticatedUserID(r, verifier)
			if !ok {
				writeErrorBody(w, http.StatusUnauthorized, errorBody{
					Code: CodeUnauthorized, Message: "sesión inválida o expirada",
				})
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUserID(r.Context(), userID)))
		})
	}
}

// TenantAccessMiddleware conserva X-API-Key para integraciones y añade el flujo
// del frontend: Bearer JWT + X-Company-ID. El JWT identifica al usuario y la
// membresía en base de datos autoriza el tenant en cada petición.
func TenantAccessMiddleware(lookup ApiKeyLookup, verifier AccessTokenVerifier, memberships CompanyMembershipLookup, recorders ...ports.APIUsageRecorder) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if provided := strings.TrimSpace(r.Header.Get(apiKeyHeader)); provided != "" {
				key, ok := resolveAPIKey(provided, lookup)
				if !ok {
					writeErrorBody(w, http.StatusUnauthorized, errorBody{Code: CodeUnauthorized, Message: "API key inválida o inactiva"})
					return
				}
				companyID := key.CompanyId
				ctx := WithCompanyID(r.Context(), companyID)
				ctx = fiscal.WithCompanyID(ctx, companyID)
				guarded := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if !companyPathMatches(r.URL.Path, companyID) {
						writeErrorBody(w, http.StatusForbidden, errorBody{Code: CodeForbidden, Message: "la empresa de la ruta no coincide con la credencial"})
						return
					}
					next.ServeHTTP(w, r)
				})
				serveAPIRequest(w, r.WithContext(ctx), guarded, companyID, key.ID, recorders)
				return
			}

			userID, ok := authenticatedUserID(r, verifier)
			if !ok {
				writeErrorBody(w, http.StatusUnauthorized, errorBody{Code: CodeUnauthorized, Message: "envíe Authorization: Bearer <token> o X-API-Key"})
				return
			}
			companyID := strings.TrimSpace(r.Header.Get("X-Company-ID"))
			pathCompanyID, hasPathCompany := companyIDFromPath(r.URL.Path)
			if companyID == "" && hasPathCompany {
				// En rutas explícitas como /companies/{id}/api-keys la URL ya
				// selecciona el tenant. Esto permite crear la primera API key
				// usando únicamente el JWT del usuario.
				companyID = pathCompanyID
			}
			if companyID == "" {
				writeErrorBody(w, http.StatusBadRequest, errorBody{Code: CodeValidation, Message: "falta el header X-Company-ID"})
				return
			}
			allowed, err := memberships.HasCompanyAccess(userID, companyID)
			if err != nil {
				writeErrorBody(w, http.StatusInternalServerError, errorBody{Code: CodeInternal, Message: "error interno del servidor"})
				return
			}
			if !allowed || !companyPathMatches(r.URL.Path, companyID) {
				writeErrorBody(w, http.StatusForbidden, errorBody{Code: CodeForbidden, Message: "el usuario no tiene acceso a esta empresa"})
				return
			}

			ctx := WithUserID(r.Context(), userID)
			ctx = WithCompanyID(ctx, companyID)
			ctx = fiscal.WithCompanyID(ctx, companyID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func authenticatedUserID(r *http.Request, verifier AccessTokenVerifier) (string, bool) {
	if verifier == nil {
		return "", false
	}
	authorization := strings.TrimSpace(r.Header.Get("Authorization"))
	parts := strings.Fields(authorization)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	userID, err := verifier.VerifyAccessToken(parts[1])
	return userID, err == nil && userID != ""
}

// companyIDFromPath obtiene el tenant cuando la ruta ya lo declara de forma
// explícita, por ejemplo /companies/{tenantID}/api-keys.
func companyIDFromPath(path string) (string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i, part := range parts {
		if part == "companies" && i+1 < len(parts) {
			companyID := strings.TrimSpace(parts[i+1])
			return companyID, companyID != ""
		}
	}
	return "", false
}

// companyPathMatches impide que una credencial del tenant A opere endpoints
// explícitos /companies/{tenantB}/... conservados por compatibilidad.
func companyPathMatches(path, companyID string) bool {
	pathCompanyID, ok := companyIDFromPath(path)
	return !ok || pathCompanyID == companyID
}

// resolveTenant busca la API key en la tabla api_keys por prefijo y verifica
// el hash. Devuelve (companyID, true) si tiene éxito.
func resolveTenant(provided string, lookup ApiKeyLookup) (string, bool) {
	key, ok := resolveAPIKey(provided, lookup)
	if !ok {
		return "", false
	}
	return key.CompanyId, true
}
func resolveAPIKey(provided string, lookup ApiKeyLookup) (*models.ApiKey, bool) {
	if lookup == nil {
		return nil, false
	}
	prefix := extractKeyPrefix(provided)
	if prefix == "" {
		return nil, false
	}
	key, err := lookup.FindByPrefix(prefix)
	if err != nil || key == nil || !key.IsActive || strings.TrimSpace(key.CompanyId) == "" {
		return nil, false
	}
	if !verifyAPIKey(provided, key.KeyHash) {
		return nil, false
	}
	// Actualizar last_used_at de forma fire-and-forget.
	_ = lookup.TouchLastUsed(key.ID)
	return key, true
}

// extractKeyPrefix extrae un prefijo identificador de una API key con formato
// sup_<entorno>_<prefijo>_<secreto>. Un formato inválido devuelve vacío para
// impedir consultas de repositorio con entrada arbitraria.
func extractKeyPrefix(key string) string {
	parts := strings.Split(key, "_")
	if len(parts) == 4 && parts[0] == "sup" && (parts[1] == "live" || parts[1] == "test") && parts[2] != "" && parts[3] != "" {
		return strings.Join(parts[:len(parts)-1], "_")
	}
	return ""
}

// verifyAPIKey compara una API key plana con su hash almacenado.
// La implementación real se inyecta desde el contenedor (bcrypt).
var verifyAPIKey = func(plain, hash string) bool {
	return false
}

// SetVerifyAPIKey permite inyectar la función de verificación (usado en
// contenedor/router y tests).
func SetVerifyAPIKey(fn func(plain, hash string) bool) {
	verifyAPIKey = fn
}

// LimitBody acota el tamaño del cuerpo de las peticiones para evitar que un
// payload enorme consuma memoria antes de ser validado.
func LimitBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimiterIP implementa un token bucket por IP para limitar peticiones.
type RateLimiterIP struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
	rate    int
	burst   int
	cleanup *time.Ticker
}

type tokenBucket struct {
	tokens     float64
	lastRefill time.Time
}

func newTokenBucket(rate, burst int) *tokenBucket {
	return &tokenBucket{
		tokens:     float64(burst),
		lastRefill: time.Now(),
	}
}
func (tb *tokenBucket) take(rate, burst int) bool {
	now := time.Now()
	elapsed := now.Sub(tb.lastRefill).Seconds()
	tb.tokens += elapsed * float64(rate)
	if tb.tokens > float64(burst) {
		tb.tokens = float64(burst)
	}
	tb.lastRefill = now
	if tb.tokens >= 1 {
		tb.tokens--
		return true
	}
	return false
}

// RateLimitIP crea un middleware que limita las peticiones por IP.
// rate: peticiones permitidas por segundo (sustained rate).
// burst: máximo burst permitido.
// cleanupInterval: cada cuánto limpiar buckets inactivos.
func RateLimitIP(rate, burst int, cleanupInterval time.Duration) func(http.Handler) http.Handler {
	rl := &RateLimiterIP{
		buckets: make(map[string]*tokenBucket),
		rate:    rate,
		burst:   burst,
	}

	if cleanupInterval > 0 {
		rl.cleanup = time.NewTicker(cleanupInterval)
		go func() {
			for range rl.cleanup.C {
				rl.mu.Lock()
				now := time.Now()
				for ip, bucket := range rl.buckets {
					if now.Sub(bucket.lastRefill) > 10*time.Minute {
						delete(rl.buckets, ip)
					}
				}
				rl.mu.Unlock()
			}
		}()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			rl.mu.Lock()
			bucket, ok := rl.buckets[ip]
			if !ok {
				bucket = newTokenBucket(rate, burst)
				rl.buckets[ip] = bucket
			}
			allowed := bucket.take(rate, burst)
			rl.mu.Unlock()

			if !allowed {
				writeErrorBody(w, http.StatusTooManyRequests, errorBody{
					Code:    CodeRateLimited,
					Message: "demasiadas peticiones, intente más tarde",
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request) string {
	// Check X-Forwarded-For header first (for proxied requests)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Take the first IP in the list
		if idx := strings.Index(xff, ","); idx != -1 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}
	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}
	// Fall back to RemoteAddr
	return r.RemoteAddr
}
