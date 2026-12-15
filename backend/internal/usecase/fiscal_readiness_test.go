package usecase

import (
	"context"
	"errors"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"sync"
	"testing"
	"time"
)

type readinessFixture struct {
	mu              sync.Mutex
	now             time.Time
	pos             domain.PointOfSale
	cf              domain.Cufd
	states          map[string]domain.CatalogSyncState
	renewed, synced int
	fail            bool
	gate            chan struct{}
}
type readinessCompanies struct{}

func (readinessCompanies) GetByID(id string) (*domain.Company, error) {
	return &domain.Company{ID: id}, nil
}
func (f *readinessFixture) GetByID(string) (*domain.PointOfSale, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.pos
	return &p, nil
}
func (f *readinessFixture) GetActiveByPos(string) (*domain.Cufd, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.cf
	return &c, nil
}
func (f *readinessFixture) Create(*domain.Cufd) error { return nil }
func (f *readinessFixture) List(string, string) ([]*domain.CatalogSyncState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []*domain.CatalogSyncState{}
	for _, v := range f.states {
		c := v
		out = append(out, &c)
	}
	return out, nil
}
func (f *readinessFixture) Upsert(s domain.CatalogSyncState) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.states[s.Operation] = s
	return nil
}
func (f *readinessFixture) WithFiscalLock(ctx context.Context, _ string, fn func(context.Context) error) error {
	select {
	case f.gate <- struct{}{}:
		defer func() { <-f.gate }()
		return fn(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (f *readinessFixture) EnsureCuis(context.Context, *domain.Company, *domain.PointOfSale) error {
	return nil
}
func (f *readinessFixture) RefreshCuis(context.Context, *domain.Company, *domain.PointOfSale) (*ports.CuisResult, error) {
	return nil, nil
}
func (f *readinessFixture) EnsureCufd(ctx context.Context, c *domain.Company, p *domain.PointOfSale) (*domain.Cufd, error) {
	f.mu.Lock()
	valid := f.cf.ValidTo.After(f.now)
	f.mu.Unlock()
	if valid {
		return f.GetActiveByPos(p.ID)
	}
	_, cf, e := f.RefreshCufd(ctx, c, p)
	return cf, e
}
func (f *readinessFixture) RefreshCufd(context.Context, *domain.Company, *domain.PointOfSale) (*ports.CufdResult, *domain.Cufd, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renewed++
	f.cf.ValidFrom = f.now
	f.cf.ValidTo = f.now.Add(24 * time.Hour)
	cf := f.cf
	return &ports.CufdResult{}, &cf, nil
}
func (f *readinessFixture) Sincronizar(_ context.Context, c, p, op string) (*SincronizacionResultado, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.synced++
	if f.fail {
		s := f.states[op]
		s.Status = "FAILED"
		f.states[op] = s
		return nil, domain.NewConflictError("SIAT rechazó la actualización")
	}
	now := f.now
	f.states[op] = domain.CatalogSyncState{Operation: op, Status: "SUCCESS", SyncedAt: &now}
	return &SincronizacionResultado{Operations: []SincronizacionOpResult{{Operation: op, Status: "SUCCESS"}}}, nil
}
func newReadinessFixture() (*FiscalReadinessService, *readinessFixture) {
	now := time.Now()
	cuis := "CUIS"
	expiry := now.Add(100 * 24 * time.Hour)
	f := &readinessFixture{now: now, pos: domain.PointOfSale{ID: "pos", CompanyId: "company", IsActive: true, Cuis: &cuis, CuisExpiresAt: &expiry}, cf: domain.Cufd{ID: "cf", Active: true, ValidFrom: now.Add(-time.Hour), ValidTo: now.Add(-time.Minute)}, states: map[string]domain.CatalogSyncState{}, gate: make(chan struct{}, 1)}
	s := NewFiscalReadinessService(readinessCompanies{}, f, f, f, f, f, f, 4*time.Hour)
	s.now = func() time.Time { return f.now }
	return s, f
}
func TestAutomaticReadinessNextDayAndConcurrentFirstSales(t *testing.T) {
	s, f := newReadinessFixture()
	for day := 0; day < 2; day++ {
		var wg sync.WaitGroup
		for i := 0; i < 25; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if e := s.EnsureReady(context.Background(), "company", "pos"); e != nil {
					t.Error(e)
				}
			}()
		}
		wg.Wait()
		if f.renewed != day+1 || f.synced != 7*(day+1) {
			t.Fatalf("day %d duplicated/missing renewal: %d CUFD, %d catalogs", day, f.renewed, f.synced)
		}
		f.now = f.now.Add(25 * time.Hour)
	}
}
func TestAutomaticReadinessProactiveAndCachedDataSurviveRefreshFailure(t *testing.T) {
	s, f := newReadinessFixture()
	if e := s.EnsureReady(context.Background(), "company", "pos"); e != nil {
		t.Fatal(e)
	}
	f.now = f.now.Add(21 * time.Hour)
	f.fail = true
	if e := s.Maintain(context.Background(), "company", "pos"); e == nil {
		t.Fatal("missing rejected refresh")
	}
	if f.renewed != 2 {
		t.Fatal("CUFD was not renewed ahead of expiry")
	}
	calls := f.synced
	if e := s.EnsureReady(context.Background(), "company", "pos"); e != nil {
		t.Fatalf("blocked sale despite confirmed catalog snapshot still within 24h: %v", e)
	}
	if f.synced != calls {
		t.Fatal("retried provider although cached snapshot still valid")
	}
	f.now = f.now.Add(4 * time.Hour)
	if e := s.EnsureReady(context.Background(), "company", "pos"); e == nil {
		t.Fatal("accepted expired catalogs after failed update")
	}
}
func TestAutomaticReadinessFailureBackoffAndRecovery(t *testing.T) {
	s, f := newReadinessFixture()
	f.fail = true
	for i := 0; i < 10; i++ {
		if e := s.EnsureReady(context.Background(), "company", "pos"); e == nil {
			t.Fatal("missing failure")
		}
	}
	if f.synced != 1 {
		t.Fatal("provider hammered during backoff")
	}
	f.now = f.now.Add(31 * time.Second)
	f.fail = false
	if e := s.EnsureReady(context.Background(), "company", "pos"); e != nil {
		t.Fatal(e)
	}
	if f.synced != 8 {
		t.Fatalf("did not recover all catalogs: %d", f.synced)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e := s.EnsureReady(ctx, "company", "pos"); !errors.Is(e, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	if e := s.EnsureReady(context.Background(), "another-company", "pos"); e == nil {
		t.Fatal("crossed tenant boundary")
	}
}

func (f *readinessFixture) RefreshCatalog(ctx context.Context, companyID, posID, op string) error {
	_, err := f.Sincronizar(ctx, companyID, posID, op)
	return err
}

type readinessCall func(context.Context, string, string) error

func (f readinessCall) EnsureReady(ctx context.Context, c, p string) error { return f(ctx, c, p) }
func TestAutomaticReadinessDoesNotRefreshHistoricalContingencyCredentials(t *testing.T) {
	uc := newTestUsecase(newFakeInvoiceRepo(), &fakeCatalogRepo{}, nil)
	uc.syncStateRepo = nil
	uc.contingencyRepo = &fakeContingencyRepo{latest: &domain.ContingencyEvent{ID: "event", PointOfSaleID: "pos", StartDate: time.Now().Add(-time.Hour)}}
	calls := 0
	uc.SetFiscalReadiness(readinessCall(func(context.Context, string, string) error { calls++; return nil }))
	if e := uc.prepareFiscalReadiness(context.Background(), "company", "pos"); e != nil {
		t.Fatal(e)
	}
	if calls != 0 {
		t.Fatal("contacted SIAT to replace historical contingency credentials")
	}
	uc.contingencyRepo = nil
	if e := uc.prepareFiscalReadiness(context.Background(), "company", "pos"); e != nil || calls != 1 {
		t.Fatalf("normal sale skipped preparation: %v %d", e, calls)
	}
}
