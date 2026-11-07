package postgres

import (
	"context"
	"errors"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"gorm.io/gorm"
)

type CompanyBootstrap struct{ db *gorm.DB }

func NewCompanyBootstrap(db *gorm.DB) *CompanyBootstrap { return &CompanyBootstrap{db: db} }

var _ ports.CompanyBootstrap = (*CompanyBootstrap)(nil)
var _ ports.CloudCompanyBootstrap = (*CompanyBootstrap)(nil)

func (b *CompanyBootstrap) WithinOrganizationTransaction(ctx context.Context, organizationID string, run func(*domain.Company, ports.CompanyRepository, ports.APIKeyRepository) error) error {
	return repositoryError(b.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Transaction-scoped locks work through Neon's transaction pooler too.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", organizationID).Error; err != nil {
			return err
		}
		var organization string
		result := tx.Raw("SELECT id FROM auth.organizations WHERE id = ? FOR KEY SHARE", organizationID).Scan(&organization)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domain.NewBadRequestError("la organización de identidad no existe")
		}
		companies := &PostgresCompanyRepository{db: tx}
		var tenant models.Company
		err := tx.Where("auth_organization_id = ?", organizationID).First(&tenant).Error
		var existing *domain.Company
		if err == nil {
			// Do not recreate or reactivate a disabled tenant on a retry.
			var active bool
			if err := tx.Model(&models.Company{}).Select("is_active").Where("id = ?", tenant.ID).Scan(&active).Error; err != nil {
				return err
			}
			if !active {
				return domain.NewConflictError("la empresa vinculada está desactivada")
			}
			existing, err = companies.withTenantConfig(&tenant)
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			err = nil
		}
		if err != nil {
			return err
		}
		return run(existing, companies, NewPostgresApiKeyRepository(tx))
	}))
}

func (b *CompanyBootstrap) WithinTransaction(run func(ports.CompanyRepository, ports.APIKeyRepository) error) error {
	return repositoryError(b.db.Transaction(func(tx *gorm.DB) error {
		return run(NewPostgresCompanyRepository(tx), NewPostgresApiKeyRepository(tx))
	}))
}
func (r *PostgresApiKeyRepository) MaxActiveKeys(tenantID string) (int, error) {
	var config models.TenantConfig
	err := r.db.Where("tenant_id = ?", tenantID).First(&config).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 10, nil
	}
	return config.MaxAPIKeys, repositoryError(err)
}

func apiKeyModel(key *domain.ApiKey) models.ApiKey {
	return models.ApiKey{ID: key.ID, CompanyId: key.CompanyId, KeyHash: key.KeyHash, KeyPrefix: key.KeyPrefix, Name: key.Name, Scopes: key.Scopes, IsActive: key.IsActive, LastUsedAt: key.LastUsedAt, ExpiresAt: key.ExpiresAt, CreatedAt: key.CreatedAt, UpdatedAt: key.UpdatedAt}
}
func apiKeyDomain(key models.ApiKey) domain.ApiKey {
	return domain.ApiKey{ID: key.ID, CompanyId: key.CompanyId, KeyHash: key.KeyHash, KeyPrefix: key.KeyPrefix, Name: key.Name, Scopes: key.Scopes, IsActive: key.IsActive, LastUsedAt: key.LastUsedAt, ExpiresAt: key.ExpiresAt, CreatedAt: key.CreatedAt, UpdatedAt: key.UpdatedAt}
}
