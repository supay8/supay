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
	workspaces, err := repo.ListWorkspaces(ctx, id)
	if err != nil {
		return nil, err
	}
	result := make([]*domain.Company, 0, len(workspaces))
	for _, workspace := range workspaces {
		if !workspace.Sandbox {
			result = append(result, workspace)
		}
	}
	return result, nil
}
func (uc *CompanyUsecase) CreateWorkspace(ctx context.Context, id string, req RegisterCompanyRequest) (*domain.Company, error) {
	if req.Sandbox {
		return nil, domain.NewBadRequestError("el sandbox es personal; use POST /auth/sandbox")
	}
	repo, ok := uc.repo.(ports.CompanyWorkspaces)
	if !ok {
		return nil, domain.NewConflictError("espacios no disponibles")
	}
	source, err := uc.GetByID(id)
	if err != nil {
		return nil, err
	}
	if source.Sandbox {
		return nil, domain.NewBadRequestError("cree las empresas desde Empresas; el sandbox es personal")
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

func (uc *CompanyUsecase) GetOrCreatePersonalSandbox(ctx context.Context, provider, userID string) (*domain.Company, error) {
	if provider != "jwt" && provider != "better_auth" {
		return nil, domain.NewBadRequestError("proveedor de identidad inválido")
	}
	if userID == "" {
		return nil, domain.NewUnauthorizedError("sesión no válida")
	}
	repo, ok := uc.repo.(ports.PersonalSandboxRepository)
	if !ok {
		return nil, domain.NewConflictError("sandbox personal no disponible")
	}
	company, err := prepareBootstrapCompany(BootstrapCompanyRequest{
		RegisterCompanyRequest: RegisterCompanyRequest{
			Sandbox:      true,
			BusinessName: "Sandbox personal",
		},
	})
	if err != nil {
		return nil, err
	}
	return repo.EnsurePersonalSandbox(ctx, provider, userID, company)
}
