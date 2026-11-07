package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

// CredentialService implementa CredentialProvider centralizando la lógica de
// CUIS/CUFD que antes vivía duplicada en SiatUsecase: construir la solicitud
// con la identidad de la empresa/PV, llamar al SIAT y persistir el resultado.
type CredentialService struct {
	guard                ports.FiscalRenewalGuard
	posLoader            ports.FiscalPOSReader
	posRepo              ports.CredentialPosStore
	cufdRepo             ports.CredentialCufdStore
	siatService          ports.FiscalCredentials
	modalidad            int
	provider             ports.FiscalServiceProvider
	cuisRenewalLead      time.Duration
	cuisFallbackValidity time.Duration
}

const (
	defaultCuisRenewalLead      = 30 * 24 * time.Hour
	defaultCuisFallbackValidity = 365 * 24 * time.Hour
)

func NewCredentialService(posRepo ports.CredentialPosStore, cufdRepo ports.CredentialCufdStore, siatService ports.FiscalCredentials, modalidad int) *CredentialService {
	return &CredentialService{
		posRepo: posRepo, cufdRepo: cufdRepo, siatService: siatService, modalidad: modalidad,
		cuisRenewalLead: defaultCuisRenewalLead, cuisFallbackValidity: defaultCuisFallbackValidity,
	}
}

// NewCredentialServiceWithProvider crea el servicio con resolución por empresa via provider.
func NewCredentialServiceWithProvider(posRepo ports.CredentialPosStore, cufdRepo ports.CredentialCufdStore, provider ports.FiscalServiceProvider, modalidad int) *CredentialService {
	return &CredentialService{
		posRepo: posRepo, cufdRepo: cufdRepo, provider: provider, modalidad: modalidad,
		cuisRenewalLead: defaultCuisRenewalLead, cuisFallbackValidity: defaultCuisFallbackValidity,
	}
}

// SetProvider inyecta el provider multi-tenant después de construir (para wiring sin ciclo).
func (s *CredentialService) SetProvider(p ports.FiscalServiceProvider) { s.provider = p }

// SetRenewalPolicy permite que el scheduler y la resolución lazy compartan la
// misma política de vigencia. Los valores no positivos conservan los defaults.
func (s *CredentialService) SetRenewalPolicy(cuisLead, cuisFallbackValidity time.Duration) {
	if cuisLead > 0 {
		s.cuisRenewalLead = cuisLead
	}
	if cuisFallbackValidity > 0 {
		s.cuisFallbackValidity = cuisFallbackValidity
	}
}

// CuisNeedsRenewal informa si el CUIS falta o entra en la ventana preventiva.
// Los registros legacy sin ninguna fecha se consideran utilizables; la
// migración de fase 8 completa la expiración de los registros persistidos.
func CuisNeedsRenewal(pos *domain.PointOfSale, now time.Time, lead, fallbackValidity time.Duration) bool {
	if pos == nil || pos.Cuis == nil || *pos.Cuis == "" {
		return true
	}
	if pos.CuisExpiresAt != nil {
		// SIAT may return the same still-valid CUIS (980). Do not ask again
		// on every sale during its advance-renewal window.
		if pos.CuisExpiresAt.After(now) && pos.CuisCreatedAt != nil && now.Sub(*pos.CuisCreatedAt) < time.Hour {
			return false
		}
		return !pos.CuisExpiresAt.After(now.Add(lead))
	}
	if pos.CuisCreatedAt != nil {
		return !pos.CuisCreatedAt.Add(fallbackValidity).After(now.Add(lead))
	}
	return false
}

func (s *CredentialService) effectiveModalidad() int {
	if s.modalidad <= 0 {
		return fiscal.ModalidadElectronica
	}
	return s.modalidad
}

func (s *CredentialService) effectiveModalidadForCompany(company *domain.Company) int {
	if company != nil && company.Modalidad != 0 {
		return company.Modalidad
	}
	return s.effectiveModalidad()
}

func (s *CredentialService) resolveClient(ctx context.Context, company *domain.Company) (ports.FiscalCredentials, error) {
	if s.provider != nil && company != nil && company.ID != "" {
		if svc, err := s.provider.GetForCompany(ctx, company.ID); err == nil && svc != nil {
			return svc, nil
		} else if s.siatService == nil {
			if err != nil {
				return nil, err
			}
			return nil, ErrSiatNoDisponible
		}
	}
	if s.siatService == nil {
		return nil, ErrSiatNoDisponible
	}
	return s.siatService, nil
}

// EnsureCuis garantiza que el punto de venta tenga un CUIS persistido y fuera
// de la ventana preventiva de renovación.
func (s *CredentialService) ensureCuis(ctx context.Context, company *domain.Company, pos *domain.PointOfSale) error {
	now := time.Now().In(fiscal.LaPaz)
	if !CuisNeedsRenewal(pos, now, s.cuisRenewalLead, s.cuisFallbackValidity) {
		return nil
	}
	_, err := s.refreshCuis(ctx, company, pos)
	return err
}

// EnsureCufd devuelve el CUFD vigente del punto de venta, solicitando uno
// nuevo al SIAT cuando no existe o venció (validez ~24h).
func (s *CredentialService) ensureCufd(ctx context.Context, company *domain.Company, pos *domain.PointOfSale) (*domain.Cufd, error) {
	previousCuis := ""
	if pos.Cuis != nil {
		previousCuis = *pos.Cuis
	}
	if err := s.ensureCuis(ctx, company, pos); err != nil {
		return nil, err
	}
	cuisChanged := pos.Cuis != nil && previousCuis != *pos.Cuis

	if cufd, err := s.cufdRepo.GetActiveByPos(pos.ID); err == nil && cufd != nil {
		now := time.Now().In(fiscal.LaPaz)
		if !cuisChanged && cufdMatchesCuis(cufd, pos) && cufd.Active && !now.Before(cufd.ValidFrom) && now.Before(cufd.ValidTo) {
			return cufd, nil
		}
	} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	resp, err := s.requestCufd(ctx, company, pos)
	if err != nil {
		return nil, err
	}
	now := time.Now().In(fiscal.LaPaz)
	cufd := &domain.Cufd{
		PointOfSaleID: pos.ID,
		Cufd:          resp.Codigo,
		ControlCode:   resp.CodigoControl,
		Direccion:     resp.Direccion,
		ValidFrom:     now,
		ValidTo:       resp.FechaVigencia,
		Active:        true,
	}
	if err := s.cufdRepo.Create(cufd); err != nil {
		slog.Error("no se pudo persistir el cufd", "pos_id", pos.ID, "error", err)
		return nil, &domain.OperationError{Cause: err, Reason: "CREDENTIAL_PERSISTENCE_FAILED", Operation: "fiscal.cufd", Message: "El SIAT entregó el CUFD, pero no se pudo guardar.", Action: "Revise la referencia de diagnóstico antes de volver a emitir."}
	}
	return cufd, nil
}

// RefreshCuis solicita un CUIS nuevo aunque el punto de venta ya tenga uno
// (endpoint explícito POST /point-of-sales/{id}/cuis).
func (s *CredentialService) refreshCuis(ctx context.Context, company *domain.Company, pos *domain.PointOfSale) (*ports.CuisResult, error) {
	resp, err := s.requestCuis(ctx, company, pos)
	if err != nil {
		return nil, err
	}
	pos.Cuis = &resp.Codigo
	now := time.Now().In(fiscal.LaPaz)
	pos.CuisCreatedAt = &now
	expiresAt := resp.FechaVigencia
	if !expiresAt.After(now) {
		expiresAt = now.Add(s.cuisFallbackValidity)
	}
	pos.CuisExpiresAt = &expiresAt
	if err := s.posRepo.Update(pos); err != nil {
		slog.Error("no se pudo persistir el cuis en el punto de venta", "pos_id", pos.ID, "error", err)
		return nil, domain.NewConflictError("no se pudo persistir el cuis en el punto de venta")
	}
	return resp, nil
}

// RefreshCufd solicita un CUFD nuevo aunque exista uno vigente (endpoint
// explícito POST /point-of-sales/{id}/cufd).
func (s *CredentialService) refreshCufd(ctx context.Context, company *domain.Company, pos *domain.PointOfSale) (*ports.CufdResult, *domain.Cufd, error) {
	if err := s.ensureCuis(ctx, company, pos); err != nil {
		return nil, nil, err
	}
	resp, err := s.requestCufd(ctx, company, pos)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().In(fiscal.LaPaz)
	cufd := &domain.Cufd{
		PointOfSaleID: pos.ID,
		Cufd:          resp.Codigo,
		ControlCode:   resp.CodigoControl,
		Direccion:     resp.Direccion,
		ValidFrom:     now,
		ValidTo:       resp.FechaVigencia,
		Active:        true,
	}
	if err := s.cufdRepo.Create(cufd); err != nil {
		slog.Error("no se pudo persistir el cufd", "pos_id", pos.ID, "error", err)
		return nil, nil, &domain.OperationError{Cause: err, Reason: "CREDENTIAL_PERSISTENCE_FAILED", Operation: "fiscal.cufd", Message: "El SIAT entregó el CUFD, pero no se pudo guardar.", Action: "Revise la referencia de diagnóstico antes de volver a emitir."}
	}
	return resp, cufd, nil
}

func (s *CredentialService) requestCuis(ctx context.Context, company *domain.Company, pos *domain.PointOfSale) (*ports.CuisResult, error) {
	client, err := s.resolveClient(ctx, company)
	if err != nil {
		return nil, err
	}
	req := ports.CredentialRequest{
		CodigoAmbiente:   company.Ambiente.CodigoAmbiente(),
		CodigoSistema:    "",
		Nit:              company.Nit,
		CodigoSucursal:   pos.CodigoSucursal,
		CodigoModalidad:  s.effectiveModalidadForCompany(company),
		CodigoPuntoVenta: resolveCodigoPuntoVenta(pos),
	}
	if pos.Cuis != nil && *pos.Cuis != "" {
		req.Cuis = *pos.Cuis
	}
	resp, err := client.RequestCUIS(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.Codigo == "" {
		return nil, domain.NewConflictError("el siat no entregó un cuis válido para el punto de venta")
	}
	return &resp, nil
}

func (s *CredentialService) requestCufd(ctx context.Context, company *domain.Company, pos *domain.PointOfSale) (*ports.CufdResult, error) {
	client, err := s.resolveClient(ctx, company)
	if err != nil {
		return nil, err
	}
	if err := s.ensureCuis(ctx, company, pos); err != nil {
		return nil, err
	}
	req := ports.CredentialRequest{
		CodigoAmbiente:   company.Ambiente.CodigoAmbiente(),
		CodigoSistema:    "",
		Nit:              company.Nit,
		CodigoSucursal:   pos.CodigoSucursal,
		CodigoModalidad:  s.effectiveModalidadForCompany(company),
		CodigoPuntoVenta: resolveCodigoPuntoVenta(pos),
		Cuis:             *pos.Cuis,
	}
	resp, err := client.RequestCUFD(ctx, req)
	if err != nil {
		return nil, err
	}
	if !resp.Transaccion || resp.Codigo == "" || !resp.FechaVigencia.After(time.Now()) {
		return nil, domain.NewConflictError("el SIAT no entregó un CUFD confirmado con vigencia futura para el punto de venta")
	}
	return &resp, nil
}

// SetRenewalGuard enables cross-instance coordination without broadening the
// small store interfaces used by embedded clients and existing tests.
func (s *CredentialService) SetRenewalGuard(g ports.FiscalRenewalGuard, loader ports.FiscalPOSReader) {
	s.guard = g
	s.posLoader = loader
}
func (s *CredentialService) withRenewal(ctx context.Context, company *domain.Company, pos *domain.PointOfSale, fn func() error) error {
	if s.guard == nil {
		return fn()
	}
	return s.guard.WithFiscalLock(ctx, company.ID+":"+pos.ID, func(context.Context) error {
		if s.posLoader != nil {
			fresh, err := s.posLoader.GetByID(pos.ID)
			if err != nil {
				return err
			}
			if fresh.CompanyId != company.ID || !fresh.IsActive {
				return domain.NewNotFoundError("punto de venta no encontrado")
			}
			*pos = *fresh
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return fn()
	})
}
func (s *CredentialService) EnsureCuis(ctx context.Context, c *domain.Company, p *domain.PointOfSale) error {
	return s.withRenewal(ctx, c, p, func() error { return s.ensureCuis(ctx, c, p) })
}
func (s *CredentialService) EnsureCufd(ctx context.Context, c *domain.Company, p *domain.PointOfSale) (out *domain.Cufd, err error) {
	err = s.withRenewal(ctx, c, p, func() error { var e error; out, e = s.ensureCufd(ctx, c, p); return e })
	return
}
func (s *CredentialService) RefreshCuis(ctx context.Context, c *domain.Company, p *domain.PointOfSale) (out *ports.CuisResult, err error) {
	err = s.withRenewal(ctx, c, p, func() error { var e error; out, e = s.refreshCuis(ctx, c, p); return e })
	return
}
func (s *CredentialService) RefreshCufd(ctx context.Context, c *domain.Company, p *domain.PointOfSale) (result *ports.CufdResult, out *domain.Cufd, err error) {
	err = s.withRenewal(ctx, c, p, func() error { var e error; result, out, e = s.refreshCufd(ctx, c, p); return e })
	return
}

// The persisted CUIS refresh timestamp survives restarts. A failed CUFD request
// after CUIS rotation must not make the next attempt reuse its predecessor.
func cufdMatchesCuis(c *domain.Cufd, p *domain.PointOfSale) bool {
	return p.CuisCreatedAt == nil || !c.ValidFrom.Before(*p.CuisCreatedAt)
}
