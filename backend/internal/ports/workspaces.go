package ports

import (
	"context"

	"github.com/brandsrx/supay/internal/domain"
)

// CompanyWorkspaces preserves the tenant boundary for each account workspace.
type CompanyWorkspaces interface {
	ListWorkspaces(context.Context, string) ([]*domain.Company, error)
	EnsureWorkspace(context.Context, string, *domain.Company) (*domain.Company, error)
}

type PersonalSandboxRepository interface {
	EnsurePersonalSandbox(context.Context, string, string, *domain.Company) (*domain.Company, error)
}
