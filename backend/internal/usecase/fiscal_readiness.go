package usecase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type preparationFailure struct {
	err   error
	until time.Time
}

// FiscalReadinessService is shared by on-demand emission and scheduled upkeep.
// It never emits a fiscal document, changes an invoice snapshot or renews the
// delegated token/certificate: those remain credentials supplied by the owner.
type FiscalReadinessService struct {
	metrics                *MaintenanceMetrics
	companies              ports.FiscalCompanyReader
	points                 ports.FiscalPOSReader
	cufds                  ports.CredentialCufdStore
	states                 ports.CatalogSyncStateRepository
	credentials            ports.CredentialMaintainer
	catalogs               ports.FiscalCatalogRefresher
	guard                  ports.FiscalRenewalGuard
	lead                   time.Duration
	cuisLead, cuisFallback time.Duration
	now                    func() time.Time
	mu                     sync.Mutex
	failures               map[string]preparationFailure
}

func NewFiscalReadinessService(companies ports.FiscalCompanyReader, points ports.FiscalPOSReader, cufds ports.CredentialCufdStore, states ports.CatalogSyncStateRepository, credentials ports.CredentialMaintainer, catalogs ports.FiscalCatalogRefresher, guard ports.FiscalRenewalGuard, lead time.Duration) *FiscalReadinessService {
	if lead <= 0 {
		lead = 4 * time.Hour
	}
	return &FiscalReadinessService{companies: companies, points: points, cufds: cufds, states: states, credentials: credentials, catalogs: catalogs, guard: guard, lead: lead, cuisLead: defaultCuisRenewalLead, cuisFallback: defaultCuisFallbackValidity, now: time.Now, failures: map[string]preparationFailure{}}
}
func (s *FiscalReadinessService) EnsureReady(ctx context.Context, companyID, posID string) error {
	return s.prepare(ctx, companyID, posID, 0)
}
func (s *FiscalReadinessService) Maintain(ctx context.Context, companyID, posID string) error {
	return s.prepare(ctx, companyID, posID, s.lead)
}

func (s *FiscalReadinessService) load(companyID, posID string) (*domain.Company, *domain.PointOfSale, error) {
	p, e := s.points.GetByID(posID)
	if e != nil {
		return nil, nil, e
	}
	if p.CompanyId != companyID || !p.IsActive {
		return nil, nil, domain.NewNotFoundError("punto de venta no encontrado")
	}
	c, e := s.companies.GetByID(companyID)
	return c, p, e
}
func (s *FiscalReadinessService) current(c *domain.Company, p *domain.PointOfSale, lead time.Duration) (bool, error) {
	if CuisNeedsRenewal(p, s.now(), s.cuisLead, s.cuisFallback) {
		return false, nil
	}
	cf, e := s.cufds.GetActiveByPos(p.ID)
	if e != nil && !errors.Is(e, domain.ErrNotFound) {
		return false, e
	}
	if cf == nil || !cufdMatchesCuis(cf, p) || !cf.Active || s.now().Before(cf.ValidFrom) || !cf.ValidTo.After(s.now().Add(lead)) {
		return false, nil
	}
	states, e := s.states.List(c.ID, p.ID)
	if e != nil {
		return false, e
	}
	byOperation := map[string]*domain.CatalogSyncState{}
	for _, state := range states {
		byOperation[state.Operation] = state
	}
	for _, op := range preparationCatalogOperations(byOperation, lead) {
		state := byOperation[op]
		if !catalogStateUsable(state, s.now(), catalogPreparationMaxAge(lead)) || (lead > 0 && state.Status != "SUCCESS") {
			return false, nil
		}
	}
	return true, nil
}
func (s *FiscalReadinessService) prepare(ctx context.Context, companyID, posID string, lead time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c, p, err := s.load(companyID, posID)
	if err != nil {
		return err
	}
	if ready, e := s.current(c, p, lead); ready || e != nil {
		return e
	}
	key := companyID + ":" + posID
	job := func(ctx context.Context) error {
		// Another request/replica may have completed renewal while this one waited.
		c, p, err := s.load(companyID, posID)
		if err != nil {
			return err
		}
		if ready, e := s.current(c, p, lead); ready || e != nil {
			return e
		}
		s.mu.Lock()
		failure := s.failures[key]
		s.mu.Unlock()
		if s.now().Before(failure.until) {
			return failure.err
		}
		err = s.refresh(ctx, c, p, lead)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for k, f := range s.failures {
			if !s.now().Before(f.until) {
				delete(s.failures, k)
			}
		}
		if err != nil {
			s.failures[key] = preparationFailure{err: err, until: s.now().Add(30 * time.Second)}
		} else {
			delete(s.failures, key)
		}
		return err
	}
	if s.guard != nil {
		return s.guard.WithFiscalLock(ctx, key, job)
	}
	return job(ctx)
}
func (s *FiscalReadinessService) refresh(ctx context.Context, c *domain.Company, p *domain.PointOfSale, lead time.Duration) error {
	before, _ := s.cufds.GetActiveByPos(p.ID)
	previousCuisRefresh := p.CuisCreatedAt
	cf, err := s.credentials.EnsureCufd(ctx, c, p) // CUIS is ensured first inside this service.
	if s.metrics != nil && p.CuisCreatedAt != nil && (previousCuisRefresh == nil || p.CuisCreatedAt.After(*previousCuisRefresh)) {
		s.metrics.cuisRenewed.Add(1)
	}
	if err != nil {
		return fiscalPreparationError(err, "cufd", "No se pudieron renovar las credenciales CUIS/CUFD necesarias para emitir.")
	}
	if lead > 0 && !cf.ValidTo.After(s.now().Add(lead)) {
		if _, cf, err = s.credentials.RefreshCufd(ctx, c, p); err != nil {
			return fiscalPreparationError(err, "cufd", "No se pudo renovar anticipadamente el CUFD.")
		}
	}
	if s.metrics != nil && (before == nil || before.ID != cf.ID) {
		s.metrics.cufdRenewed.Add(1)
	}
	states, err := s.states.List(c.ID, p.ID)
	if err != nil {
		return err
	}
	byOperation := map[string]*domain.CatalogSyncState{}
	for _, state := range states {
		byOperation[state.Operation] = state
	}
	for _, op := range preparationCatalogOperations(byOperation, lead) {
		state := byOperation[op]
		if catalogStateUsable(state, s.now(), catalogPreparationMaxAge(lead)) && (lead == 0 || state.Status == "SUCCESS") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := s.catalogs.RefreshCatalog(ctx, c.ID, p.ID, op); err != nil {
			return fiscalPreparationError(err, op, "No se pudo actualizar automáticamente el catálogo "+op+".")
		}

		slog.Info("catálogo fiscal actualizado automáticamente", "operation", op, "tenant_id", c.ID, "point_of_sale_id", p.ID)
	}
	return nil
}
func fiscalPreparationError(err error, operation, message string) error {
	var diagnostic *domain.OperationError
	if errors.As(err, &diagnostic) {
		return err
	}
	return &domain.OperationError{Cause: err, Reason: "FISCAL_PREPARATION_FAILED", Operation: operation, Message: message, Action: "El backend volverá a intentar la renovación. Si el SIAT sigue rechazándola, revise las credenciales y las observaciones de la operación."}
}

func catalogPreparationMaxAge(lead time.Duration) time.Duration {
	if lead > 0 {
		return catalogSyncMaxAge - 4*time.Hour
	}
	return catalogSyncMaxAge
}
func (s *FiscalReadinessService) SetCuisPolicy(lead, fallback time.Duration) {
	if lead > 0 {
		s.cuisLead = lead
	}
	if fallback > 0 {
		s.cuisFallback = fallback
	}
}

// ForgetFailures descarta las fallas recientes de preparación de la empresa:
// el SIN volvió a responder y la próxima venta debe reintentar enseguida.
func (s *FiscalReadinessService) ForgetFailures(companyID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.failures {
		if strings.HasPrefix(key, companyID+":") {
			delete(s.failures, key)
		}
	}
}

func (s *FiscalReadinessService) SetMetrics(m *MaintenanceMetrics) { s.metrics = m }

// Only critical catalogs can delay an online sale. Background upkeep also
// refreshes the other catalogs initialized by setup, excluding connectivity
// probes and the server clock which are not persistent catalog snapshots.
func preparationCatalogOperations(states map[string]*domain.CatalogSyncState, lead time.Duration) []string {
	out := append([]string(nil), emissionCatalogOperations...)
	if lead == 0 {
		return out
	}
	seen := map[string]bool{}
	for _, op := range out {
		seen[op] = true
	}
	for _, op := range ports.FiscalSyncOperations {
		name := string(op)
		if !seen[name] && states[name] != nil && op != ports.OpFechaHora && op != ports.OpVerificarComunicacion {
			out = append(out, name)
		}
	}
	return out
}
