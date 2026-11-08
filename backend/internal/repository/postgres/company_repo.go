package postgres

import (
	"encoding/json"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type PostgresCompanyRepository struct {
	db *gorm.DB
}

func NewPostgresCompanyRepository(db *gorm.DB) ports.CompanyRepository {
	return &PostgresCompanyRepository{db: db}
}

func (r *PostgresCompanyRepository) Create(c *domain.Company) error {
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		return createCompany(tx, c)
	}); err != nil {
		if isUniqueViolation(err) {
			return repositoryError(domain.ErrCompanyNitConflict)
		}
		return repositoryError(err)
	}
	return nil
}

// createCompany persiste tenant + configuración usando la transacción recibida.
// auth_repo también lo usa para crear atómicamente la membresía owner.
func createCompany(db *gorm.DB, c *domain.Company) error {
	modalidad := c.Modalidad
	if modalidad == 0 {
		modalidad = 1
	}
	tenant := models.Company{
		ID:                 uuid.NewString(),
		Sandbox:            c.Sandbox,
		WorkspaceParentID:  optionalString(c.WorkspaceAccountID),
		AuthOrganizationID: optionalString(c.AuthOrganizationID),
		Nit:                c.Nit,
		BusinessName:       c.BusinessName,
		Municipio:          c.Municipio,
		Direccion:          c.Direccion,
		Telefono:           c.Telefono,
		CodigoActividad:    c.CodigoActividad,
		PiePagina:          c.PiePagina,
		UsuarioSiat:        c.UsuarioSiat,
	}
	settings, err := tenantSettings(nil, c.CertificateWebhookURL, c.InvoiceEmailEnabled, c.SandboxScenario)
	if err != nil {
		return err
	}
	config := models.TenantConfig{
		TenantID:        tenant.ID,
		Ambiente:        models.SiatEnvironment(c.Ambiente),
		CodigoModalidad: modalidad,
		TokenDelegado:   c.EncryptedTokenDelegado,
		Settings:        settings,
	}

	if err := db.Create(&tenant).Error; err != nil {
		return err
	}
	if err := db.Create(&config).Error; err != nil {
		return err
	}

	c.WorkspaceAccountID = workspaceAccountID(&tenant)
	c.ID = tenant.ID
	c.CreatedAt = tenant.CreatedAt
	c.UpdatedAt = tenant.UpdatedAt
	return nil
}

func (r *PostgresCompanyRepository) GetByNit(nit string) (*domain.Company, error) {
	var tenant models.Company
	if err := r.db.Where("nit = ? AND is_active = true", nit).First(&tenant).Error; err != nil {
		return nil, repositoryError(err)
	}
	return r.withTenantConfig(&tenant)
}

func (r *PostgresCompanyRepository) GetByID(id string) (*domain.Company, error) {
	var tenant models.Company
	if err := r.db.Where("id = ? AND is_active = true", id).First(&tenant).Error; err != nil {
		return nil, repositoryError(err)
	}
	return r.withTenantConfig(&tenant)
}

func (r *PostgresCompanyRepository) withTenantConfig(tenant *models.Company) (*domain.Company, error) {
	var config models.TenantConfig
	if err := r.db.Where("tenant_id = ?", tenant.ID).First(&config).Error; err != nil {
		return nil, err
	}
	tenant.Ambiente = config.Ambiente
	tenant.Modalidad = config.CodigoModalidad
	tenant.Config = config
	return toDomainCompany(tenant), nil
}

func toDomainCompany(dbModel *models.Company) *domain.Company {
	ambiente := dbModel.Ambiente
	modalidad := dbModel.Modalidad
	if dbModel.Config.TenantID != "" {
		ambiente = dbModel.Config.Ambiente
		modalidad = dbModel.Config.CodigoModalidad
	}
	return &domain.Company{
		Sandbox:                dbModel.Sandbox,
		SandboxScenario:        sandboxScenario(dbModel.Config.Settings),
		WorkspaceAccountID:     workspaceAccountID(dbModel),
		ID:                     dbModel.ID,
		AuthOrganizationID:     stringValue(dbModel.AuthOrganizationID),
		Nit:                    dbModel.Nit,
		BusinessName:           dbModel.BusinessName,
		Ambiente:               domain.SiatEnvironment(ambiente),
		Modalidad:              modalidad,
		Municipio:              dbModel.Municipio,
		Direccion:              dbModel.Direccion,
		Telefono:               dbModel.Telefono,
		CodigoActividad:        dbModel.CodigoActividad,
		PiePagina:              dbModel.PiePagina,
		UsuarioSiat:            dbModel.UsuarioSiat,
		CertificateWebhookURL:  certificateWebhookURL(json.RawMessage(dbModel.Config.Settings)),
		InvoiceEmailEnabled:    invoiceEmailEnabled(json.RawMessage(dbModel.Config.Settings)),
		EncryptedTokenDelegado: dbModel.Config.TokenDelegado,
		CreatedAt:              dbModel.CreatedAt,
		UpdatedAt:              dbModel.UpdatedAt,
	}
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (r *PostgresCompanyRepository) Update(c *domain.Company) error {
	var tenant models.Company
	if err := r.db.Where("id = ?", c.ID).First(&tenant).Error; err != nil {
		return repositoryError(err)
	}
	var tenantConfig models.TenantConfig
	if err := r.db.Where("tenant_id = ?", c.ID).First(&tenantConfig).Error; err != nil {
		return repositoryError(err)
	}

	tenant.Nit = c.Nit
	tenant.BusinessName = c.BusinessName
	modalidad := c.Modalidad
	if modalidad == 0 {
		modalidad = 1
	}
	tenant.Municipio = c.Municipio
	tenant.Direccion = c.Direccion
	tenant.Telefono = c.Telefono
	tenant.CodigoActividad = c.CodigoActividad
	tenant.PiePagina = c.PiePagina
	tenant.UsuarioSiat = c.UsuarioSiat

	settings, err := tenantSettings(tenantConfig.Settings, c.CertificateWebhookURL, c.InvoiceEmailEnabled, c.SandboxScenario)
	if err != nil {
		return repositoryError(err)
	}
	if err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&tenant).Error; err != nil {
			return err
		}
		return tx.Model(&models.TenantConfig{}).Where("tenant_id = ?", c.ID).Updates(map[string]any{
			"ambiente":         models.SiatEnvironment(c.Ambiente),
			"codigo_modalidad": modalidad,
			"token_delegado":   c.EncryptedTokenDelegado,
			"settings":         settings,
			"updated_at":       gorm.Expr("now()"),
		}).Error
	}); err != nil {
		if isUniqueViolation(err) {
			return repositoryError(domain.ErrCompanyNitConflict)
		}
		return repositoryError(err)
	}

	c.UpdatedAt = tenant.UpdatedAt
	return nil
}

func tenantSettings(raw datatypes.JSON, webhookURL string, emailEnabled bool, scenario ...string) (datatypes.JSON, error) {
	settings := make(map[string]any)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return nil, err
		}
	}
	if len(scenario) > 0 {
		settings["sandbox_scenario"] = scenario[0]
	}
	// Normaliza el formato legacy top-level al bloque canónico.
	delete(settings, "certificate_webhook_url")
	alerts, _ := settings["certificate_alerts"].(map[string]any)
	if alerts == nil {
		alerts = make(map[string]any)
	}
	if webhookURL == "" {
		delete(alerts, "webhook_url")
	} else {
		alerts["webhook_url"] = webhookURL
	}
	if len(alerts) == 0 {
		delete(settings, "certificate_alerts")
	} else {
		settings["certificate_alerts"] = alerts
	}
	emailConfig, _ := settings["invoice_email"].(map[string]any)
	if emailConfig == nil {
		emailConfig = make(map[string]any)
	}
	emailConfig["enabled"] = emailEnabled
	settings["invoice_email"] = emailConfig
	encoded, err := json.Marshal(settings)
	return datatypes.JSON(encoded), err
}

func invoiceEmailEnabled(raw json.RawMessage) bool {
	var settings struct {
		InvoiceEmail struct {
			Enabled bool `json:"enabled"`
		} `json:"invoice_email"`
	}
	return json.Unmarshal(raw, &settings) == nil && settings.InvoiceEmail.Enabled
}

func (r *PostgresCompanyRepository) Delete(id string) error {
	return repositoryError(r.db.Model(&models.Company{}).Where("id = ? AND is_active = true", id).
		Update("is_active", false).Error)
}

func sandboxScenario(raw datatypes.JSON) string {
	var s struct {
		Scenario string `json:"sandbox_scenario"`
	}
	_ = json.Unmarshal(raw, &s)
	return s.Scenario
}

func workspaceAccountID(c *models.Company) string {
	if c.WorkspaceParentID != nil {
		return *c.WorkspaceParentID
	}
	return c.ID
}
