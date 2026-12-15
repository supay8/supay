package usecase

import "github.com/brandsrx/supay/internal/domain"

func (uc *BranchUsecase) AssertCompany(id, companyID string) error {
	item, err := uc.GetByID(id)
	if err != nil {
		return err
	}
	if item.CompanyID != companyID {
		return domain.NewNotFoundError("sucursal no encontrada")
	}
	return nil
}
func (uc *PointOfSaleUsecase) AssertCompany(id, companyID string) error {
	item, err := uc.GetByID(id)
	if err != nil {
		return err
	}
	if item.CompanyId != companyID {
		return domain.NewNotFoundError("punto de venta no encontrado")
	}
	return nil
}
func (uc *PointOfSaleUsecase) AssertBranchCompany(id, companyID string) error {
	item, err := uc.branch.GetByID(id)
	if err != nil {
		return err
	}
	if item.CompanyID != companyID {
		return domain.NewNotFoundError("sucursal no encontrada")
	}
	return nil
}
