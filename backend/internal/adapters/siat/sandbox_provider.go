package siat

import (
	"context"

	"github.com/brandsrx/supay/internal/adapters/siat/sandbox"
	"github.com/brandsrx/supay/internal/ports"
)

// SandboxProvider selects the fiscal backend using the persisted tenant setting.
type SandboxProvider struct {
	companies ports.CompanyRepository
	real      ports.FiscalServiceProvider
	store     ports.SandboxStore
}

func NewSandboxProvider(companies ports.CompanyRepository, real ports.FiscalServiceProvider, stores ...ports.SandboxStore) *SandboxProvider {
	p := &SandboxProvider{companies: companies, real: real}
	if len(stores) > 0 {
		p.store = stores[0]
	}
	return p
}
func (p *SandboxProvider) GetForCompany(ctx context.Context, id string) (ports.FiscalService, error) {
	company, err := p.companies.GetByID(id)
	if err != nil {
		return nil, err
	}
	if company.Sandbox {
		return sandbox.NewWorkspaceService(id, p.store, sandboxSerializer{}, company.SandboxScenario), nil
	}
	return p.real.GetForCompany(ctx, id)
}
func (p *SandboxProvider) Invalidate(id string) { p.real.Invalidate(id) }
