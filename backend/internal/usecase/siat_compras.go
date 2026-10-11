package usecase

import (
	"context"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type ComprasValidacionInput struct {
	CodigoRecepcion string `json:"codigoRecepcion"`
	TipoCompra      int    `json:"tipoCompra"`
}

type CompraAnulacionInput struct {
	TipoCompra      int    `json:"tipoCompra"`
	NroFactura      int64  `json:"nroFactura"`
	NitProveedor    int64  `json:"nitProveedor"`
	CodAutorizacion string `json:"codAutorizacion"`
	NroDuiDim       string `json:"nroDuiDim"`
}

func (uc *SiatUsecase) purchaseLifecycle(ctx context.Context, companyID, posID string) (*domain.Company, *domain.PointOfSale, ports.FiscalPurchaseQuery, ports.FiscalPurchaseLifecycle, error) {
	company, pos, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, nil, ports.FiscalPurchaseQuery{}, nil, err
	}
	if uc.credentials == nil {
		return nil, nil, ports.FiscalPurchaseQuery{}, nil, domain.NewConflictError("El servicio de credenciales no está configurado")
	}
	svc, err := uc.resolveService(ctx, companyID)
	if err != nil {
		return nil, nil, ports.FiscalPurchaseQuery{}, nil, err
	}
	lifecycle, ok := svc.(ports.FiscalPurchaseLifecycle)
	if !ok {
		return nil, nil, ports.FiscalPurchaseQuery{}, nil, domain.NewConflictError("El adaptador fiscal no soporta validación/anulación de compras")
	}
	if err := uc.credentials.EnsureCuis(ctx, company, pos); err != nil {
		return nil, nil, ports.FiscalPurchaseQuery{}, nil, err
	}
	cufd, err := uc.credentials.EnsureCufd(ctx, company, pos)
	if err != nil {
		return nil, nil, ports.FiscalPurchaseQuery{}, nil, err
	}
	return company, pos, ports.FiscalPurchaseQuery{CodigoAmbiente: company.Ambiente.CodigoAmbiente(), Nit: company.Nit,
		CodigoSucursal: pos.CodigoSucursal, CodigoPuntoVenta: pos.CodigoPuntoVenta, Cuis: *pos.Cuis, Cufd: cufd.Cufd}, lifecycle, nil
}

func (uc *SiatUsecase) ValidarCompras(ctx context.Context, companyID, posID string, body ComprasValidacionInput) (*ComprasResultado, error) {
	if strings.TrimSpace(body.CodigoRecepcion) == "" || (body.TipoCompra != 0 && (body.TipoCompra < 1 || body.TipoCompra > 5)) {
		return nil, domain.NewBadRequestError("codigoRecepcion es obligatorio; tipoCompra debe estar entre 1 y 5")
	}
	if uc.sentPackageRepo == nil {
		return nil, domain.NewConflictError("El repositorio de paquetes no está configurado")
	}
	pkg, err := uc.sentPackageRepo.GetByCodigoRecepcion(body.CodigoRecepcion)
	if err != nil || pkg == nil || pkg.CompanyId != companyID || pkg.PointOfSaleId != posID || pkg.Type != domain.PackageTypeCompras {
		return nil, domain.NewNotFoundError("Paquete de compras no encontrado para esta empresa y POS")
	}
	company, pos, query, svc, err := uc.purchaseLifecycle(ctx, companyID, posID)
	if err != nil {
		return nil, err
	}
	query.CodigoRecepcion = body.CodigoRecepcion
	response, err := svc.ValidatePurchases(ctx, query)
	if err != nil {
		return nil, err
	}
	return &ComprasResultado{Company: company, PointOfSale: pos, Response: &response}, nil
}

func (uc *SiatUsecase) AnularCompra(ctx context.Context, companyID, posID string, body CompraAnulacionInput) (*ComprasResultado, error) {
	if body.NroFactura <= 0 || body.NitProveedor <= 0 || strings.TrimSpace(body.CodAutorizacion) == "" || (body.TipoCompra != 0 && (body.TipoCompra < 1 || body.TipoCompra > 5)) {
		return nil, domain.NewBadRequestError("nroFactura, nitProveedor y codAutorizacion son obligatorios; tipoCompra debe estar entre 1 y 5")
	}
	company, pos, query, svc, err := uc.purchaseLifecycle(ctx, companyID, posID)
	if err != nil {
		return nil, err
	}
	response, err := svc.AnnulPurchase(ctx, ports.FiscalPurchaseAnnulment{FiscalPurchaseQuery: query,
		NroFactura: body.NroFactura, NitProveedor: body.NitProveedor, CodAutorizacion: body.CodAutorizacion, NroDuiDim: body.NroDuiDim})
	if err != nil {
		return nil, err
	}
	return &ComprasResultado{Company: company, PointOfSale: pos, Response: &response}, nil
}
