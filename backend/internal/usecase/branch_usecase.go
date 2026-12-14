package usecase

import (
	"errors"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type BranchUsecase struct {
	repo        ports.BranchRepository
	companyRepo ports.CompanyRepository
	posRepo     ports.PointOfSaleRepository
}

func NewBranchUsecase(repo ports.BranchRepository, companyRepo ports.CompanyRepository, posRepo ports.PointOfSaleRepository) *BranchUsecase {
	return &BranchUsecase{repo: repo, companyRepo: companyRepo, posRepo: posRepo}
}

type CreateBranchRequest struct {
	CompanyID      string `json:"companyId"`
	CodigoSucursal int    `json:"codigoSucursal"`
	Name           string `json:"name"`
	Address        string `json:"address"`
}

type UpdateBranchRequest struct {
	CodigoSucursal *int    `json:"codigoSucursal,omitempty"`
	Name           *string `json:"name,omitempty"`
	Address        *string `json:"address,omitempty"`
	Active         *bool   `json:"active,omitempty"`
}

func (uc *BranchUsecase) Create(req CreateBranchRequest) (*domain.Branch, error) {
	if req.CompanyID == "" {
		return nil, domain.NewBadRequestError("company_id es obligatorio")
	}
	if req.Name == "" {
		return nil, domain.NewBadRequestError("name es obligatorio")
	}
	if req.CodigoSucursal < 0 {
		return nil, domain.NewBadRequestError("codigo_sucursal debe ser mayor o igual a 0")
	}
	if _, err := uc.companyRepo.GetByID(req.CompanyID); err != nil {
		return nil, domain.NewNotFoundError("empresa no encontrada")
	}
	if existing, err := uc.repo.GetByCompanyAndSucursal(req.CompanyID, req.CodigoSucursal); err == nil && existing != nil {
		return nil, domain.ErrBranchSucursalConflict
	}

	b := &domain.Branch{
		CompanyID:      req.CompanyID,
		CodigoSucursal: req.CodigoSucursal,
		Name:           req.Name,
		Address:        req.Address,
		Active:         true,
		CreatedAt:      time.Now(),
	}
	if err := uc.repo.Create(b); err != nil {
		return nil, err
	}
	return b, nil
}

func (uc *BranchUsecase) GetByID(id string) (*domain.Branch, error) {
	b, err := uc.repo.GetByID(id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewNotFoundError("sucursal no encontrada")
		}
		return nil, err
	}
	return b, nil
}

func (uc *BranchUsecase) List(companyID string) ([]*domain.Branch, error) {
	return uc.repo.List(companyID)
}

func (uc *BranchUsecase) Update(req UpdateBranchRequest, id string) (*domain.Branch, error) {
	b, err := uc.GetByID(id)
	if err != nil {
		return nil, err
	}
	if req.CodigoSucursal != nil {
		if *req.CodigoSucursal < 0 {
			return nil, domain.NewBadRequestError("codigo_sucursal debe ser mayor o igual a 0")
		}
		b.CodigoSucursal = *req.CodigoSucursal
	}
	if req.Name != nil {
		b.Name = *req.Name
	}
	if req.Address != nil {
		b.Address = *req.Address
	}
	if req.Active != nil {
		b.Active = *req.Active
	}
	if err := uc.repo.Update(b); err != nil {
		return nil, err
	}
	return b, nil
}

func (uc *BranchUsecase) Delete(id string) error {
	if _, err := uc.GetByID(id); err != nil {
		return err
	}
	if uc.posRepo != nil {
		pointsOfSale, err := uc.posRepo.ListByBranch(id)
		if err != nil {
			return err
		}
		if len(pointsOfSale) > 0 {
			return domain.NewConflictError("la sucursal tiene puntos de venta activos; elimínelos primero")
		}
	}
	return uc.repo.Delete(id)
}
