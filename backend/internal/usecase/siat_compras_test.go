package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type purchaseTestService struct {
	ports.FiscalOperations
	purchase       ports.FiscalPurchase
	cufdRequest    ports.CredentialRequest
	cufdCalls      int
	purchaseCalls  int
	query          ports.FiscalPurchaseQuery
	annulment      ports.FiscalPurchaseAnnulment
	lifecycleCalls int
}

func (s *purchaseTestService) ValidatePurchases(_ context.Context, req ports.FiscalPurchaseQuery) (ports.FiscalPurchaseResult, error) {
	s.query = req
	s.lifecycleCalls++
	return ports.FiscalPurchaseResult{Transaccion: true, CodigoEstado: 5152, CodigoRecepcion: req.CodigoRecepcion}, nil
}

func (s *purchaseTestService) AnnulPurchase(_ context.Context, req ports.FiscalPurchaseAnnulment) (ports.FiscalPurchaseResult, error) {
	s.annulment = req
	s.lifecycleCalls++
	return ports.FiscalPurchaseResult{Transaccion: false, Mensajes: []ports.FiscalMessage{{Codigo: 3235, Descripcion: "Compra inexistente."}}}, nil
}

func (s *purchaseTestService) RequestCUFD(_ context.Context, req ports.CredentialRequest) (ports.CufdResult, error) {
	s.cufdCalls++
	s.cufdRequest = req
	return ports.CufdResult{Transaccion: true, Codigo: "CUFD-RENOVADO", FechaVigencia: time.Now().Add(24 * time.Hour)}, nil
}

func (s *purchaseTestService) SendPurchases(_ context.Context, req ports.FiscalPurchase) (ports.FiscalPurchaseResult, error) {
	s.purchaseCalls++
	s.purchase = req
	return ports.FiscalPurchaseResult{Transaccion: true, CodigoEstado: 5152, CodigoRecepcion: "RECEPCION-COMPRA"}, nil
}

type purchasePackageRepository struct {
	ports.SentPackageRepository
	saved []*domain.SentPackage
	err   error
}

func (r *purchasePackageRepository) Create(pkg *domain.SentPackage) error {
	if r.err != nil {
		return r.err
	}
	r.saved = append(r.saved, pkg)
	return nil
}

func (r *purchasePackageRepository) GetByCodigoRecepcion(code string) (*domain.SentPackage, error) {
	for _, pkg := range r.saved {
		if pkg.CodigoRecepcion == code {
			return pkg, nil
		}
	}
	return nil, errors.New("not found")
}

func TestComprasConservaIdentidadDelPOSYRenuevaCUFD(t *testing.T) {
	for _, expired := range []bool{false, true} {
		name := "vigente"
		if expired {
			name = "vencido"
		}
		t.Run(name, func(t *testing.T) {
			company, pos := credFixtures()
			pos.CodigoSucursal = 2
			pos.CodigoPuntoVenta = 7
			validTo := time.Now().Add(time.Hour)
			if expired {
				validTo = time.Now().Add(-time.Hour)
			}
			store := &fakeCredCufdStore{existing: &domain.Cufd{
				PointOfSaleID: pos.ID, Cufd: "CUFD-POS-7", Active: true,
				ValidFrom: time.Now().Add(-24 * time.Hour), ValidTo: validTo,
			}}
			posRepo := &fakePointOfSaleRepo{pos: *pos}
			svc := &purchaseTestService{}
			packages := &purchasePackageRepository{}
			uc := &SiatUsecase{
				companyRepo: &fakeCompanyRepo{company: *company}, pointOfSaleRepo: posRepo,
				siatService: svc, sentPackageRepo: packages,
				credentials: NewCredentialService(posRepo, store, svc, 1),
			}
			input := ComprasInput{Archivo: "archivo", HashArchivo: "hash", TipoCompra: 1, CantidadFacturas: 1, Gestion: 2026, Periodo: 10}
			out, err := uc.EnviarCompras(t.Context(), company.ID, pos.ID, input)
			if err != nil {
				t.Fatal(err)
			}
			if svc.purchaseCalls != 1 || svc.purchase.CodigoPuntoVenta != 7 || svc.purchase.CodigoSucursal != 2 || svc.purchase.Cuis != *pos.Cuis || svc.purchase.Nit != company.Nit {
				t.Fatalf("identidad de compra incorrecta: %+v", svc.purchase)
			}
			expectedCufd := "CUFD-POS-7"
			if expired {
				expectedCufd = "CUFD-RENOVADO"
				if svc.cufdCalls != 1 || svc.cufdRequest.CodigoPuntoVenta != 7 || svc.cufdRequest.CodigoSucursal != 2 || len(store.created) != 1 || store.created[0].PointOfSaleID != pos.ID {
					t.Fatalf("renovación CUFD sin identidad/persistencia: %+v", svc.cufdRequest)
				}
			} else if svc.cufdCalls != 0 {
				t.Fatal("se renovó un CUFD vigente")
			}
			if svc.purchase.Cufd != expectedCufd || !out.Response.Transaccion {
				t.Fatalf("CUFD/recepción incorrecta: %+v", svc.purchase)
			}
			if len(packages.saved) != 1 || packages.saved[0].CodigoRecepcion != out.Response.CodigoRecepcion || packages.saved[0].PointOfSaleId != pos.ID || packages.saved[0].Type != domain.PackageTypeCompras {
				t.Fatal("no se persistió la recepción de compras para el POS")
			}
			pkg := packages.saved[0]
			if pkg.CodigoTipoFactura <= 0 || pkg.CodigoEmision <= 0 || pkg.CodigoDocumentoSector <= 0 || pkg.HashArchivo != input.HashArchivo || pkg.Cufd != expectedCufd || pkg.Cuis != *pos.Cuis || pkg.SentAt.IsZero() {
				t.Fatalf("metadatos de recepción inválidos para la base fiscal: %+v", pkg)
			}
		})
	}
}

func purchaseLifecycleFixture() (*SiatUsecase, *purchaseTestService, *purchasePackageRepository, *domain.Company, *domain.PointOfSale) {
	company, pos := credFixtures()
	pos.CodigoSucursal = 2
	pos.CodigoPuntoVenta = 7
	posRepo := &fakePointOfSaleRepo{pos: *pos}
	svc := &purchaseTestService{}
	store := &fakeCredCufdStore{existing: &domain.Cufd{PointOfSaleID: pos.ID, Cufd: "CUFD-7", Active: true, ValidFrom: time.Now().Add(-time.Hour), ValidTo: time.Now().Add(time.Hour)}}
	packages := &purchasePackageRepository{saved: []*domain.SentPackage{{CompanyId: company.ID, PointOfSaleId: pos.ID, Type: domain.PackageTypeCompras, CodigoRecepcion: "RCV"}}}
	uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: *company}, pointOfSaleRepo: posRepo,
		siatService: svc, sentPackageRepo: packages, credentials: NewCredentialService(posRepo, store, svc, 1)}
	return uc, svc, packages, company, pos
}

func TestValidarComprasProtegeRecepcionPorEmpresaPOSTipo(t *testing.T) {
	for _, invalid := range []string{"empresa", "pos", "tipo", "inexistente"} {
		t.Run(invalid, func(t *testing.T) {
			uc, svc, packages, company, pos := purchaseLifecycleFixture()
			code := "RCV"
			switch invalid {
			case "empresa":
				packages.saved[0].CompanyId = "otra"
			case "pos":
				packages.saved[0].PointOfSaleId = "otro"
			case "tipo":
				packages.saved[0].Type = domain.PackageTypePaquete
			case "inexistente":
				code = "NO-EXISTE"
			}
			if _, err := uc.ValidarCompras(t.Context(), company.ID, pos.ID, ComprasValidacionInput{CodigoRecepcion: code}); err == nil {
				t.Fatal("se aceptó una recepción ajena")
			}
			if svc.lifecycleCalls != 0 || svc.cufdCalls != 0 {
				t.Fatal("una recepción ajena alcanzó SIAT")
			}
		})
	}
}

func TestComprasLifecycleConservaIdentidadYRespuestaDeRechazo(t *testing.T) {
	uc, svc, _, company, pos := purchaseLifecycleFixture()
	result, err := uc.ValidarCompras(t.Context(), company.ID, pos.ID, ComprasValidacionInput{CodigoRecepcion: "RCV", TipoCompra: 2})
	if err != nil {
		t.Fatal(err)
	}
	if svc.query.CodigoPuntoVenta != 7 || svc.query.CodigoSucursal != 2 || svc.query.Cufd != "CUFD-7" || svc.query.Cuis != *pos.Cuis || svc.query.Nit != company.Nit || result.Response.CodigoEstado != 5152 {
		t.Fatalf("validación incorrecta: %+v", svc.query)
	}
	input := CompraAnulacionInput{TipoCompra: 2, NroFactura: 123, NitProveedor: 1020304050, CodAutorizacion: "AUT-1", NroDuiDim: "0"}
	result, err = uc.AnularCompra(t.Context(), company.ID, pos.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if svc.annulment.NroFactura != input.NroFactura || svc.annulment.NitProveedor != input.NitProveedor || svc.annulment.CodAutorizacion != input.CodAutorizacion || svc.annulment.NroDuiDim != "0" || svc.annulment.CodigoPuntoVenta != 7 {
		t.Fatalf("anulación incorrecta: %+v", svc.annulment)
	}
	if result.Response.Transaccion || len(result.Response.Mensajes) != 1 || result.Response.Mensajes[0].Codigo != 3235 {
		t.Fatal("se perdió el rechazo real del SIAT")
	}
}

func TestComprasNoOcultaFalloDePersistenciaTrasRecepcion(t *testing.T) {
	uc, svc, packages, company, pos := purchaseLifecycleFixture()
	packages.err = errors.New("database unavailable")
	_, err := uc.EnviarCompras(t.Context(), company.ID, pos.ID, ComprasInput{Archivo: "archivo", HashArchivo: "hash", TipoCompra: 1, CantidadFacturas: 10})
	if err == nil || svc.purchaseCalls != 1 {
		t.Fatal("no se informó el fallo de persistencia posterior a SIAT")
	}
}
