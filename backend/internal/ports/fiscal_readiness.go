package ports

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
)

// FiscalRenewalGuard coordinates renewal across HTTP requests and replicas.
// The callback persists with its ordinary repositories, not the lock transaction.
type FiscalRenewalGuard interface {
	WithFiscalLock(context.Context, string, func(context.Context) error) error
}

type FiscalReadiness interface {
	EnsureReady(context.Context, string, string) error
}

type FiscalMaintenance interface {
	Maintain(context.Context, string, string) error
}

type FiscalCompanyReader interface {
	GetByID(string) (*domain.Company, error)
}
type FiscalPOSReader interface {
	GetByID(string) (*domain.PointOfSale, error)
}
type FiscalCatalogRefresher interface {
	RefreshCatalog(context.Context, string, string, string) error
}
