package ports

import (
	"context"

	"github.com/brandsrx/supay/internal/domain"
)

type APIKeyRepository interface {
	Create(*domain.ApiKey) error
	ListByTenant(string) ([]domain.ApiKey, error)
	Deactivate(string, string) error
	MaxActiveKeys(string) (int, error)
}

// CompanyBootstrap runs all writes on the same transaction-bound repositories.
type CompanyBootstrap interface {
	WithinTransaction(func(CompanyRepository, APIKeyRepository) error) error
}

// CloudCompanyBootstrap serializes provisioning by organization across replicas.
// existing is nil only for a new organization; all repositories share one transaction.
type CloudCompanyBootstrap interface {
	WithinOrganizationTransaction(context.Context, string, func(existing *domain.Company, companies CompanyRepository, keys APIKeyRepository) error) error
}
