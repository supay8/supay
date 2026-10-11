package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

// EnviarCompras registra en el SIAT un paquete de facturas de compras
// (recepcionPaqueteCompras, Etapa XII) conservando la identidad fiscal del POS.
func (uc *SiatUsecase) EnviarCompras(ctx context.Context, companyID, posID string, body ComprasInput) (*ComprasResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(body.Archivo) == "" || strings.TrimSpace(body.HashArchivo) == "" {
		return nil, domain.NewBadRequestError("archivo y hashArchivo son obligatorios (Base64 del TAR.GZ y su SHA-256)")
	}

	company, pointOfSale, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}
	if uc.credentials == nil {
		return nil, domain.NewConflictError("El servicio de credenciales no está configurado")
	}
	if err := uc.credentials.EnsureCuis(ctx, company, pointOfSale); err != nil {
		return nil, err
	}
	cufd, err := uc.credentials.EnsureCufd(ctx, company, pointOfSale)
	if err != nil {
		return nil, err
	}

	req := ports.FiscalPurchase{
		Descripcion:      body.Descripcion,
		TipoCompra:       body.TipoCompra,
		CodigoAmbiente:   company.Ambiente.CodigoAmbiente(),
		CodigoSistema:    "",
		Nit:              company.Nit,
		CodigoSucursal:   pointOfSale.CodigoSucursal,
		CodigoPuntoVenta: pointOfSale.CodigoPuntoVenta,
		Cuis:             *pointOfSale.Cuis,
		Cufd:             cufd.Cufd,
		Archivo:          body.Archivo,
		HashArchivo:      body.HashArchivo,
		CantidadFacturas: body.CantidadFacturas,
		Gestion:          body.Gestion,
		Periodo:          body.Periodo,
		FechaEnvio:       body.FechaEnvio,
	}

	svc, err := uc.resolveService(ctx, company.ID)
	if err != nil {
		return nil, err
	}
	result, err := svc.SendPurchases(ctx, req)
	if err != nil {
		return nil, err
	}
	if result.Transaccion && strings.TrimSpace(result.CodigoRecepcion) != "" {
		if uc.sentPackageRepo == nil {
			return nil, domain.NewConflictError("Compra recibida por SIAT (" + result.CodigoRecepcion + "), pero no hay repositorio para conservar la recepción")
		}
		// Estos códigos son metadatos internos requeridos por la base; no se
		// envían al servicio de compras. Se conserva la identidad fiscal real.
		pkg := &domain.SentPackage{
			CompanyId: company.ID, PointOfSaleId: pointOfSale.ID,
			CodigoRecepcion: result.CodigoRecepcion, Type: domain.PackageTypeCompras,
			CodigoDocumentoSector: 19, CodigoTipoFactura: 1, CodigoEmision: 1,
			CantidadFacturas: body.CantidadFacturas, HashArchivo: body.HashArchivo,
			Cuis: *pointOfSale.Cuis, Cufd: cufd.Cufd,
			Status: domain.PackageStatusPending, SentAt: time.Now(),
		}
		if err := uc.sentPackageRepo.Create(pkg); err != nil {
			return nil, domain.NewConflictError("Compra recibida por SIAT (" + result.CodigoRecepcion + "), pero no se pudo conservar la recepción; no reenvíe el paquete")
		}
	}
	return &ComprasResultado{Company: company, PointOfSale: pointOfSale, Response: &result}, nil
}

// FirmarFactura firma digitalmente el XML de una factura con el certificado de
// la empresa (Etapa VIII - Firma Digital).
func (uc *SiatUsecase) FirmarFactura(ctx context.Context, companyID, posID string, body FirmaInput) (*FirmaResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(body.Xml) == "" {
		return nil, domain.NewBadRequestError("xml es obligatorio (la cadena del XML de la factura a firmar)")
	}
	company, pointOfSale, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}
	svc, err := uc.resolveService(ctx, company.ID)
	if err != nil {
		return nil, err
	}
	result, err := svc.SignXML(ctx, ports.FiscalSignRequest{Xml: body.Xml})
	if err != nil {
		return nil, err
	}
	return &FirmaResultado{Company: company, PointOfSale: pointOfSale, Response: &result}, nil
}
