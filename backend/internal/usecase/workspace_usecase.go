package usecase

import (
	"context"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

func (uc *CompanyUsecase) Workspaces(ctx context.Context, id string) ([]*domain.Company, error) {
	repo, ok := uc.repo.(ports.CompanyWorkspaces)
	if !ok {
		return nil, domain.NewConflictError("espacios no disponibles")
	}
	return repo.ListWorkspaces(ctx, id)
}
func (uc *CompanyUsecase) CreateWorkspace(ctx context.Context, id string, req RegisterCompanyRequest) (*domain.Company, error) {
	repo, ok := uc.repo.(ports.CompanyWorkspaces)
	if !ok {
		return nil, domain.NewConflictError("espacios no disponibles")
	}
	source, err := uc.GetByID(id)
	if err != nil {
		return nil, err
	}
	// Returning the existing workspace requires no onboarding fields.
	workspaces, err := repo.ListWorkspaces(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, workspace := range workspaces {
		if workspace.Sandbox == req.Sandbox {
			return workspace, nil
		}
	}
	if req.BusinessName == "" {
		req.BusinessName = source.BusinessName
	}
	req.AuthOrganizationID = ""
	company, err := prepareBootstrapCompany(BootstrapCompanyRequest{RegisterCompanyRequest: req})
	if err != nil {
		return nil, err
	}
	workspace, err := repo.EnsureWorkspace(ctx, id, company)
	if err != nil {
		return nil, bootstrapError(err)
	}
	return workspace, nil
}
