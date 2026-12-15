package config

import (
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	emailprovider "github.com/brandsrx/supay/internal/adapters/email"
	"github.com/brandsrx/supay/internal/adapters/siat"
)

type Config struct {
	DatabaseURL        string
	AutoMigrate        bool
	Port               string
	RunMode            RunMode
	CORSAllowedOrigins []string
	// SIAT y SiatModalidad se mantienen por compatibilidad pero están
	// desacoplados: ya no se valida NIT/Token/Cert al iniciar. El
	// SiatClientProvider resuelve credenciales por CompanyId.
	// Deprecated: no usar en código nuevo; preferir SiatInfra. Sunset: 2026-12-31.
	SIAT          siat.Config `json:"-"`
	SiatModalidad int         `json:"-"`
	// SiatInfra contiene solo parámetros de infraestructura compartida.
	SiatInfra SiatInfraConfig
	// APIKey se conserva para compatibilidad de configuración. Las API keys de
	// tenants se generan y validan contra la tabla api_keys.
	APIKey string
	// JWT autentica usuarios del frontend. La empresa activa no se incluye en
	// el token; se autoriza por membresía en cada petición.
	JWTSecret    string
	JWTIssuer    string
	JWTAccessTTL time.Duration
	// BetterAuth configura la validación de los access tokens emitidos por el
	// plugin JWT/JWKS de Better Auth. Solo se usa en DEPLOYMENT_MODE=cloud.
	BetterAuth        BetterAuthConfig
	CloudProvisioning CloudProvisioningConfig
	// EncryptionKey es la llave maestra AES-GCM para cifrar tokens y P12 por empresa.
	EncryptionKey        string
	DeploymentMode       string // selfhosted (user-managed) | cloud (our Google Cloud Run service)
	StorageDriver        string // local | r2
	StoragePath          string // base path para driver local
	StorageSigningSecret string
	StoragePresignTTL    time.Duration
	StoragePublicURL     string
	R2                   R2Config
	AllowCustomIssueDate bool // dev-only: permite POST /invoices con issue_date arbitrario
	Maintenance          MaintenanceConfig
	Queue                QueueConfig
	InvoiceEmail         InvoiceEmailConfig
	CloudMetricsEnabled  bool
}

func (c Config) ShutdownTimeout() time.Duration {
	if c.DeploymentMode == "cloud" {
		return 8 * time.Second // leave room before Cloud Run's forced termination
	}
	return 30 * time.Second
}

// RunMode controls which components run, independently from deployment mode.
type RunMode string

const (
	RunModeWeb         RunMode = "web"
	RunModeWorker      RunMode = "worker"
	RunModeBoth        RunMode = "both"
	RunModeEmailWorker RunMode = "email-worker"
)

func (m RunMode) Valid() bool {
	return m == RunModeWeb || m == RunModeWorker || m == RunModeBoth || m == RunModeEmailWorker
}

func (m RunMode) RunsWeb() bool {
	return m == RunModeWeb || m == RunModeBoth || m == RunModeEmailWorker
}

func (m RunMode) RunsWorker() bool { return m == RunModeWorker || m == RunModeBoth }

func (m RunMode) RunsAPI() bool { return m == RunModeWeb || m == RunModeBoth }

func (m RunMode) RunsEmailWorker() bool { return m == RunModeEmailWorker }

// BetterAuthConfig es el contrato cloud entre Next.js/Better Auth y la API Go.
// Go nunca necesita la llave privada: descarga y cachea únicamente el JWKS
// público y valida issuer/audience antes de aceptar el subject como user ID.
type BetterAuthConfig struct {
	URL          string
	JWKSURL      string
	Issuer       string
	Audience     string
	JWKSCacheTTL time.Duration
	HTTPTimeout  time.Duration
}

type CloudProvisioningConfig struct {
	Audience       string
	ServiceAccount string
}

// SiatInfraConfig retiene solo infra compartida, sin credenciales por empresa.
type SiatInfraConfig struct {
	BaseURL        string
	CodigoAmbiente int
	CodigoSistema  string
	Timeout        time.Duration
	// EmissionTimeout es lo máximo que una venta espera al SIN (preparación +
	// recepción) antes de pasar a contingencia. Menor o igual que Timeout.
	EmissionTimeout time.Duration
	// SlowThreshold: si una emisión en curso supera este tiempo, las demás
	// ventas de la empresa salen en contingencia sin hacer fila.
	SlowThreshold time.Duration
	// OutageCooldown: tras una falla del SIN, cuánto tiempo las ventas nuevas
	// van directo a contingencia antes de volver a intentar en línea.
	OutageCooldown time.Duration
	TraceId        string
	UserAgent      string
	Modalidad      int // default fallback, override por certificado/empresa
}

// R2Config is required in cloud and optional for self-hosted installations.
type R2Config struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	PublicURL       string
	Endpoint        string // override opcional, por defecto https://<account>.r2.cloudflarestorage.com
}

// MaintenanceConfig controla el scheduler liviano de la fase 8. Todos los
// intervalos son configurables para poder acelerar pruebas y despliegues.
type MaintenanceConfig struct {
	Enabled               bool
	CredentialInterval    time.Duration
	CertificateInterval   time.Duration
	JobTimeout            time.Duration
	CufdRenewalLead       time.Duration
	CuisRenewalLead       time.Duration
	CuisFallbackValidity  time.Duration
	NotificationTimeout   time.Duration
	CertificateWebhookURL string
}

// QueueConfig controls the PostgreSQL outbox dispatcher, River workers,
// tenant fairness and SIAT circuit breaker used by phase 9.
type QueueConfig struct {
	Enabled             bool
	DispatchInterval    time.Duration
	DispatchBatchSize   int
	OutboxLockTimeout   time.Duration
	MaxWorkers          int
	MaxAttempts         int
	JobTimeout          time.Duration
	SoftStopTimeout     time.Duration
	RetryBase           time.Duration
	RetryMax            time.Duration
	TenantRatePerSecond float64
	TenantRateBurst     int
	CircuitThreshold    int
	CircuitCooldown     time.Duration
}

type InvoiceEmailConfig struct {
	Enabled                 bool
	Provider                string
	ProjectID               string
	Location                string
	Queue                   string
	WorkerURL               string
	Audience                string
	TaskServiceAccountEmail string
	DispatchBatchSize       int
	PublishLockTimeout      time.Duration
	DeliveryLockTimeout     time.Duration
	SMTPHost                string
	SMTPPort                int
	SMTPAuth                string
	SMTPUsername            string
	SMTPPassword            string
	From                    string
	FromName                string
	SMTPTimeout             time.Duration
}

func (c InvoiceEmailConfig) ProviderConfig() emailprovider.Config {
	return emailprovider.Config{Provider: c.Provider, SMTP: emailprovider.SMTPConfig{
		Host: c.SMTPHost, Port: c.SMTPPort, Auth: c.SMTPAuth, Username: c.SMTPUsername, Password: c.SMTPPassword,
		From: c.From, FromName: c.FromName, Timeout: c.SMTPTimeout,
	}}
}

func Load() Config {
	runMode := RunMode(strings.ToLower(strings.TrimSpace(getEnv("RUN_MODE", string(RunModeBoth)))))
	ambiente := parseInt(getEnv("SIAT_AMBIENTE", "2"), siat.AmbientePruebas)
	if ambiente != siat.AmbienteProduccion {
		ambiente = siat.AmbientePruebas
	}

	baseURL := strings.TrimSpace(os.Getenv("SIAT_BASE_URL"))
	if baseURL == "" {
		if ambiente == siat.AmbienteProduccion {
			baseURL = "https://siat.impuestos.gob.bo/v2"
		} else {
			baseURL = "https://pilotosiatservicios.impuestos.gob.bo/v2"
		}
	}
	// Infra compartida: sin validar credenciales por empresa
	modalidad := parseInt(getEnv("SIAT_MODALIDAD", "1"), siat.ModalidadElectronica)
	if modalidad != siat.ModalidadElectronica && modalidad != siat.ModalidadComputarizada {
		modalidad = siat.ModalidadElectronica
	}
	siatInfra := SiatInfraConfig{
		BaseURL:        baseURL,
		CodigoAmbiente: ambiente,
		CodigoSistema:  strings.TrimSpace(os.Getenv("SIAT_CODIGO_SISTEMA")),
		Timeout:        parseDuration(getEnv("SIAT_TIMEOUT", "45s"), 45*time.Second),
		TraceId:        strings.TrimSpace(os.Getenv("SIAT_TRACE_ID")),
		UserAgent:      strings.TrimSpace(os.Getenv("SIAT_USER_AGENT")),
		Modalidad:      modalidad,
	}

	if siatInfra.EmissionTimeout <= 0 || (siatInfra.Timeout > 0 && siatInfra.EmissionTimeout > siatInfra.Timeout) {
		siatInfra.EmissionTimeout = min(6*time.Second, siatInfra.Timeout)
	}
	if siatInfra.SlowThreshold <= 0 || siatInfra.SlowThreshold > siatInfra.EmissionTimeout {
		siatInfra.SlowThreshold = siatInfra.EmissionTimeout / 2
	}
	if siatInfra.OutageCooldown <= 0 {
		siatInfra.OutageCooldown = time.Minute
	}

	// Compatibilidad: SIAT legado desde env solo para advertencia, no bloquea arranque
	legacyToken := strings.TrimSpace(os.Getenv("SIAT_TOKEN_DELEGADO"))
	legacyNit := strings.TrimSpace(os.Getenv("SIAT_NIT"))
	legacyP12 := strings.TrimSpace(os.Getenv("SIAT_CERT_P12"))
	if legacyToken != "" || legacyNit != "" || legacyP12 != "" {
		log.Printf("⚠️ Variables SIAT_* legacy detectadas (SIAT_NIT/TOKEN/CERT). Serán ignoradas: configure credenciales por empresa via API/certificates (multi-tenant).")
	}
	// SIAT deprecated vacío (solo para no romper callers antiguos que leen cfg.SIAT.BaseURL)
	siatConfig := siat.Config{
		CodigoAmbiente: ambiente,
		BaseURL:        baseURL,
		TraceId:        siatInfra.TraceId,
		UserAgent:      siatInfra.UserAgent,
		Timeout:        siatInfra.Timeout,
	}

	deploymentMode := parseDeploymentMode(os.Getenv("DEPLOYMENT_MODE"), os.Getenv("SELF_HOSTED"))
	betterAuthURL := strings.TrimRight(strings.TrimSpace(os.Getenv("BETTER_AUTH_URL")), "/")
	betterAuthJWKSURL := strings.TrimSpace(os.Getenv("BETTER_AUTH_JWKS_URL"))
	if betterAuthJWKSURL == "" && betterAuthURL != "" {
		betterAuthJWKSURL = betterAuthURL + "/api/auth/jwks"
	}
	betterAuthIssuer := strings.TrimSpace(os.Getenv("BETTER_AUTH_ISSUER"))
	if betterAuthIssuer == "" {
		betterAuthIssuer = betterAuthURL
	}
	betterAuthAudience := strings.TrimSpace(os.Getenv("BETTER_AUTH_AUDIENCE"))
	if betterAuthAudience == "" {
		betterAuthAudience = betterAuthURL
	}
	rawStorageDriver := strings.TrimSpace(os.Getenv("STORAGE_DRIVER"))
	storageDriver := "local"
	if rawStorageDriver != "" {
		storageDriver = parseStorageDriver(rawStorageDriver)
	}
	// STORAGE_LOCAL_PATH es la ruta del storage local de archivos. Mantener
	// STORAGE_PATH como fallback conserva compatibilidad con instalaciones viejas.
	storagePath := strings.TrimSpace(os.Getenv("STORAGE_PATH"))
	if storagePath == "" && strings.ToLower(storageDriver) == "local" {
		storagePath = "./storage"
	}

	storagePresignTTL, _ := time.ParseDuration(getEnv("STORAGE_PRESIGN_TTL", "5m"))

	r2Cfg := R2Config{
		AccountID:       strings.TrimSpace(os.Getenv("R2_ACCOUNT_ID")),
		AccessKeyID:     strings.TrimSpace(os.Getenv("R2_ACCESS_KEY_ID")),
		SecretAccessKey: strings.TrimSpace(os.Getenv("R2_SECRET_ACCESS_KEY")),
		Bucket:          strings.TrimSpace(os.Getenv("R2_BUCKET")),
		PublicURL:       strings.TrimSpace(os.Getenv("R2_PUBLIC_URL")),
		Endpoint:        strings.TrimSpace(os.Getenv("R2_ENDPOINT")),
	}
	if r2Cfg.Endpoint == "" && r2Cfg.AccountID != "" {
		r2Cfg.Endpoint = "https://" + r2Cfg.AccountID + ".r2.cloudflarestorage.com"
	}

	allowCustomIssueDate := parseBoolEnv("ALLOW_CUSTOM_ISSUE_DATE", ambiente == siat.AmbientePruebas)
	maintenance := MaintenanceConfig{
		Enabled:               parseBoolEnv("MAINTENANCE_ENABLED", true),
		CredentialInterval:    parseDuration(getEnv("CREDENTIAL_RENEWAL_INTERVAL", "1h"), time.Hour),
		CertificateInterval:   parseDuration(getEnv("CERTIFICATE_CHECK_INTERVAL", "24h"), 24*time.Hour),
		JobTimeout:            parseDuration(getEnv("MAINTENANCE_JOB_TIMEOUT", "5m"), 5*time.Minute),
		CufdRenewalLead:       parseDuration(getEnv("CUFD_RENEWAL_LEAD", "4h"), 4*time.Hour),
		CuisRenewalLead:       parseDuration(getEnv("CUIS_RENEWAL_LEAD", "720h"), 30*24*time.Hour),
		CuisFallbackValidity:  parseDuration(getEnv("CUIS_FALLBACK_VALIDITY", "8760h"), 365*24*time.Hour),
		NotificationTimeout:   parseDuration(getEnv("CERTIFICATE_NOTIFICATION_TIMEOUT", "10s"), 10*time.Second),
		CertificateWebhookURL: strings.TrimSpace(os.Getenv("CERTIFICATE_ALERT_WEBHOOK_URL")),
	}
	softStopTimeout := parseDuration(getEnv("EMISSION_SOFT_STOP_TIMEOUT", "10s"), 10*time.Second)
	if softStopTimeout <= 0 || softStopTimeout > 10*time.Second {
		softStopTimeout = 10 * time.Second
	}
	queue := QueueConfig{
		Enabled:             parseBoolEnv("EMISSION_QUEUE_ENABLED", true),
		DispatchInterval:    parseDuration(getEnv("OUTBOX_DISPATCH_INTERVAL", "500ms"), 500*time.Millisecond),
		DispatchBatchSize:   parseInt(getEnv("OUTBOX_DISPATCH_BATCH_SIZE", "100"), 100),
		OutboxLockTimeout:   parseDuration(getEnv("OUTBOX_LOCK_TIMEOUT", "30s"), 30*time.Second),
		MaxWorkers:          parseInt(getEnv("EMISSION_QUEUE_WORKERS", "10"), 10),
		MaxAttempts:         parseInt(getEnv("EMISSION_MAX_ATTEMPTS", "8"), 8),
		JobTimeout:          parseDuration(getEnv("EMISSION_JOB_TIMEOUT", "2m"), 2*time.Minute),
		SoftStopTimeout:     softStopTimeout,
		RetryBase:           parseDuration(getEnv("EMISSION_RETRY_BASE", "2s"), 2*time.Second),
		RetryMax:            parseDuration(getEnv("EMISSION_RETRY_MAX", "5m"), 5*time.Minute),
		TenantRatePerSecond: parseFloat(getEnv("SIAT_TENANT_RATE_PER_SECOND", "2"), 2),
		TenantRateBurst:     parseInt(getEnv("SIAT_TENANT_RATE_BURST", "2"), 2),
		CircuitThreshold:    parseInt(getEnv("SIAT_CIRCUIT_FAILURE_THRESHOLD", "5"), 5),
		CircuitCooldown:     parseDuration(getEnv("SIAT_CIRCUIT_COOLDOWN", "30s"), 30*time.Second),
	}
	invoiceEmail := InvoiceEmailConfig{
		Enabled:                 deploymentMode == "cloud" && parseBoolEnv("INVOICE_EMAIL_ENABLED", true),
		Provider:                emailprovider.ResolveProvider(os.Getenv("EMAIL_PROVIDER"), os.Getenv("SMTP_HOST")),
		ProjectID:               strings.TrimSpace(os.Getenv("GOOGLE_CLOUD_PROJECT")),
		Location:                getEnv("CLOUD_TASKS_LOCATION", "us-central1"),
		Queue:                   getEnv("CLOUD_TASKS_INVOICE_EMAIL_QUEUE", "invoice-emails"),
		WorkerURL:               strings.TrimRight(strings.TrimSpace(os.Getenv("EMAIL_WORKER_URL")), "/"),
		Audience:                strings.TrimSpace(os.Getenv("EMAIL_WORKER_OIDC_AUDIENCE")),
		TaskServiceAccountEmail: strings.TrimSpace(os.Getenv("CLOUD_TASKS_SERVICE_ACCOUNT_EMAIL")),
		DispatchBatchSize:       parseInt(getEnv("EMAIL_TASK_DISPATCH_BATCH_SIZE", "100"), 100),
		PublishLockTimeout:      parseDuration(getEnv("EMAIL_TASK_PUBLISH_LOCK_TIMEOUT", "30s"), 30*time.Second),
		DeliveryLockTimeout:     parseDuration(getEnv("EMAIL_DELIVERY_LOCK_TIMEOUT", "10m"), 10*time.Minute),
		SMTPHost:                strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:                parseInt(getEnv("SMTP_PORT", "587"), 587),
		SMTPAuth:                strings.ToLower(strings.TrimSpace(getEnv("SMTP_AUTH", "auto"))),
		SMTPUsername:            strings.TrimSpace(os.Getenv("SMTP_USERNAME")),
		SMTPPassword:            os.Getenv("SMTP_PASSWORD"),
		From:                    strings.TrimSpace(os.Getenv("EMAIL_FROM")),
		FromName:                getEnv("EMAIL_FROM_NAME", "Supay"),
		SMTPTimeout:             parseDuration(getEnv("SMTP_TIMEOUT", "30s"), 30*time.Second),
	}
	if invoiceEmail.Audience == "" {
		invoiceEmail.Audience = invoiceEmail.WorkerURL
	}

	encryptionKey := strings.TrimSpace(os.Getenv("ENCRYPTION_KEY"))
	if encryptionKey == "" {
		encryptionKey = strings.TrimSpace(os.Getenv("MASTER_ENCRYPTION_KEY"))
	}
	if encryptionKey == "" {
		encryptionKey = strings.TrimSpace(os.Getenv("SIAT_ENCRYPTION_KEY"))
	}
	// No panic aquí; el provider validará al instanciar crypto.Service y logueará warning.
	if encryptionKey == "" {
		log.Printf("⚠️ ENCRYPTION_KEY no configurada: el cifrado de credenciales SIAT quedará deshabilitado hasta configurarla (requerida para multi-tenant seguro)")
	}

	return Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		AutoMigrate: strings.EqualFold(strings.TrimSpace(os.Getenv("AUTO_MIGRATE")), "true"),
		Port:        getEnv("PORT", "8081"),
		RunMode:     runMode,
		CORSAllowedOrigins: parseCSVEnv("CORS_ALLOWED_ORIGINS", []string{
			"http://localhost:3000",
			"http://127.0.0.1:3000",
			"http://0.0.0.0:3000",
			"http://localhost:5173",
			"http://127.0.0.1:5173",
		}),
		SIAT:          siatConfig,
		SiatModalidad: modalidad,
		SiatInfra:     siatInfra,
		APIKey:        strings.TrimSpace(os.Getenv("API_KEY")),
		JWTSecret:     strings.TrimSpace(os.Getenv("JWT_SECRET")),
		JWTIssuer:     getEnv("JWT_ISSUER", "supay-selfhosted"),
		JWTAccessTTL:  parseDuration(getEnv("JWT_ACCESS_TTL", "24h"), 24*time.Hour),
		BetterAuth: BetterAuthConfig{
			URL:          betterAuthURL,
			JWKSURL:      betterAuthJWKSURL,
			Issuer:       betterAuthIssuer,
			Audience:     betterAuthAudience,
			JWKSCacheTTL: parseDuration(getEnv("BETTER_AUTH_JWKS_CACHE_TTL", "1h"), time.Hour),
			HTTPTimeout:  parseDuration(getEnv("BETTER_AUTH_HTTP_TIMEOUT", "5s"), 5*time.Second),
		},
		EncryptionKey:       encryptionKey,
		DeploymentMode:      deploymentMode,
		CloudMetricsEnabled: parseBoolEnv("CLOUD_METRICS_ENABLED", false),
		CloudProvisioning: CloudProvisioningConfig{
			Audience:       strings.TrimSpace(os.Getenv("CLOUD_PROVISIONING_AUDIENCE")),
			ServiceAccount: strings.TrimSpace(os.Getenv("CLOUD_PROVISIONING_SERVICE_ACCOUNT")),
		},
		StorageDriver:        storageDriver,
		StoragePath:          storagePath,
		StorageSigningSecret: os.Getenv("STORAGE_SIGNING_SECRET"),
		StoragePresignTTL:    storagePresignTTL,
		StoragePublicURL:     strings.TrimSpace(os.Getenv("STORAGE_PUBLIC_URL")),
		R2:                   r2Cfg,
		AllowCustomIssueDate: allowCustomIssueDate,
		Maintenance:          maintenance,
		Queue:                queue,
		InvoiceEmail:         invoiceEmail,
	}
}

func (c Config) ValidateRunMode() error {
	if !c.RunMode.Valid() {
		return fmt.Errorf("RUN_MODE debe ser web, worker, both o email-worker")
	}
	return nil
}

func (c Config) ValidateInvoiceEmail() error {
	if !c.InvoiceEmail.Enabled {
		return nil
	}
	if c.DeploymentMode != "cloud" {
		return fmt.Errorf("el email de facturas solo está disponible con DEPLOYMENT_MODE=cloud")
	}
	for name, value := range map[string]string{
		"GOOGLE_CLOUD_PROJECT":              c.InvoiceEmail.ProjectID,
		"CLOUD_TASKS_LOCATION":              c.InvoiceEmail.Location,
		"CLOUD_TASKS_INVOICE_EMAIL_QUEUE":   c.InvoiceEmail.Queue,
		"EMAIL_WORKER_URL":                  c.InvoiceEmail.WorkerURL,
		"CLOUD_TASKS_SERVICE_ACCOUNT_EMAIL": c.InvoiceEmail.TaskServiceAccountEmail,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s es obligatorio para email de facturas", name)
		}
	}
	if !strings.HasPrefix(c.InvoiceEmail.WorkerURL, "https://") {
		return fmt.Errorf("EMAIL_WORKER_URL debe ser HTTPS")
	}
	if c.RunMode.RunsEmailWorker() {
		if _, err := emailprovider.New(c.InvoiceEmail.ProviderConfig()); err != nil {
			return fmt.Errorf("email-worker: %w", err)
		}
	}
	return nil
}

// ValidateAutoMigrate keeps the convenient single-replica self-hosted startup
// path while forcing the SaaS deployment to use the explicit migration Job.
func (c Config) ValidateAutoMigrate(enabled bool) error {
	if enabled && c.DeploymentMode == "cloud" {
		return fmt.Errorf("AUTO_MIGRATE=true no está permitido con DEPLOYMENT_MODE=cloud; ejecute el Job de migración antes del servicio")
	}
	return nil
}

func (c Config) ValidateStorage() error {
	if c.DeploymentMode == "cloud" && c.StorageDriver != "r2" {
		return fmt.Errorf("DEPLOYMENT_MODE=cloud requiere STORAGE_DRIVER=r2")
	}
	if c.DeploymentMode == "cloud" && c.R2.PublicURL != "" {
		return fmt.Errorf("R2_PUBLIC_URL no está permitido en cloud: los artefactos fiscales deben permanecer privados")
	}
	switch c.StorageDriver {
	case "local":
		if len(c.StorageSigningSecret) < 32 {
			return fmt.Errorf("STORAGE_SIGNING_SECRET debe tener al menos 32 caracteres")
		}
	case "r2":
		if c.R2.Bucket == "" || c.R2.AccessKeyID == "" || c.R2.SecretAccessKey == "" || (c.R2.AccountID == "" && c.R2.Endpoint == "") {
			return fmt.Errorf("STORAGE_DRIVER=r2 requiere R2_BUCKET, R2_ACCESS_KEY_ID, R2_SECRET_ACCESS_KEY y R2_ACCOUNT_ID (o R2_ENDPOINT)")
		}
	default:
		return fmt.Errorf("STORAGE_DRIVER debe ser local o r2")
	}
	if c.StoragePresignTTL <= 0 || c.StoragePresignTTL > 24*time.Hour {
		return fmt.Errorf("STORAGE_PRESIGN_TTL debe estar entre 1ns y 24h")
	}
	return nil
}

func (c Config) ValidateAuth() error {
	if c.DeploymentMode != "cloud" {
		if len(c.JWTSecret) < 32 {
			return fmt.Errorf("JWT_SECRET es obligatorio y debe tener al menos 32 caracteres")
		}
		return nil
	}

	if err := validateBetterAuthURL(c.BetterAuth.JWKSURL); err != nil {
		return fmt.Errorf("BETTER_AUTH_JWKS_URL inválida: %w", err)
	}
	if strings.TrimSpace(c.BetterAuth.Issuer) == "" {
		return fmt.Errorf("BETTER_AUTH_ISSUER es obligatorio en modo cloud")
	}
	if strings.TrimSpace(c.BetterAuth.Audience) == "" {
		return fmt.Errorf("BETTER_AUTH_AUDIENCE es obligatorio en modo cloud")
	}
	if c.BetterAuth.JWKSCacheTTL <= 0 {
		return fmt.Errorf("BETTER_AUTH_JWKS_CACHE_TTL debe ser mayor a cero")
	}
	if c.BetterAuth.HTTPTimeout <= 0 || c.BetterAuth.HTTPTimeout > 30*time.Second {
		return fmt.Errorf("BETTER_AUTH_HTTP_TIMEOUT debe estar entre 1ns y 30s")
	}
	return nil
}

func (c Config) ValidateCloudProvisioning() error {
	if c.DeploymentMode != "cloud" || !c.RunMode.RunsAPI() {
		return nil
	}
	u, err := url.Parse(c.CloudProvisioning.Audience)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("CLOUD_PROVISIONING_AUDIENCE debe ser una URL HTTPS del backend")
	}
	sa := c.CloudProvisioning.ServiceAccount
	validAccount, _ := regexp.MatchString(`^[a-z][a-z0-9-]*@[a-z][a-z0-9-]*\.iam\.gserviceaccount\.com$`, sa)
	if !validAccount {
		return fmt.Errorf("CLOUD_PROVISIONING_SERVICE_ACCOUNT debe ser el email de la cuenta de servicio autorizada")
	}
	return nil
}

func validateBetterAuthURL(raw string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return fmt.Errorf("debe ser una URL HTTP(S) absoluta sin credenciales")
	}
	if parsed.Scheme == "https" {
		return nil
	}
	if parsed.Scheme != "http" {
		return fmt.Errorf("el esquema debe ser https")
	}
	host := parsed.Hostname()
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("http solo está permitido para localhost")
}

func parseDeploymentMode(raw, legacySelfHosted string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if v == "" {
		// Legacy SELF_HOSTED=true compat.
		if strings.EqualFold(strings.TrimSpace(legacySelfHosted), "true") || strings.EqualFold(strings.TrimSpace(legacySelfHosted), "1") {
			return "selfhosted"
		}
		return "selfhosted"
	}
	if v == "cloud" {
		return "cloud"
	}
	return "selfhosted"
}

func parseStorageDriver(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "local":
		return "local"
	case "r2":
		return "r2"
	case "none":
		return "none"
	case "":
		return "none"
	default:
		return v
	}
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			return trimmed
		}
	}
	return fallback
}

func parseDuration(value string, fallback time.Duration) time.Duration {
	parsed, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func parseInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func parseInt64(value string, fallback int64) int64 {
	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseFloat(value string, fallback float64) float64 {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}

func parseBoolEnv(key string, fallback bool) bool {
	if raw, ok := os.LookupEnv(key); ok {
		trimmed := strings.ToLower(strings.TrimSpace(raw))
		if trimmed == "true" || trimmed == "1" || trimmed == "yes" {
			return true
		}
		if trimmed == "false" || trimmed == "0" || trimmed == "no" {
			return false
		}
	}
	return fallback
}

func parseCSVEnv(key string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return append([]string(nil), fallback...)
	}
	values := make([]string, 0)
	seen := make(map[string]struct{})
	for value := range strings.SplitSeq(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, duplicate := seen[value]; duplicate {
			continue
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	if len(values) == 0 {
		return append([]string(nil), fallback...)
	}
	return values
}
