package usecase

import (
	"errors"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type eventContextCufds struct {
	ports.CufdRepository
	current, historical *domain.Cufd
	err                 error
}

func (r eventContextCufds) GetActiveByPos(string) (*domain.Cufd, error) {
	if r.err != nil {
		return nil, r.err
	}
	if r.current == nil {
		return nil, domain.ErrNotFound
	}
	return r.current, nil
}
func (r eventContextCufds) GetByPosAndWindow(string, time.Time, time.Time) (*domain.Cufd, error) {
	return r.historical, nil
}

func TestEventContextKeepsHistoricalCufdAfterRotation(t *testing.T) {
	inv := testInvoice()
	historical := inv.CufdRecord
	historical.ID, historical.Cufd, historical.Active = "historical", "CUFD-OFFLINE", false
	current := historical
	current.ID, current.Cufd, current.Active = "current", "CUFD-CURRENT", true
	event := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, CufdID: &historical.ID, StartDate: inv.IssueDate}
	uc := &SiatUsecase{
		companyRepo:     &fakeCompanyRepo{company: inv.Company},
		pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale},
		cufdRepo:        eventContextCufds{current: &current, historical: &historical},
		contingencyRepo: &fakeContingencyRepo{latest: event},
	}
	got, err := uc.GetEventContext(inv.CompanyId, inv.PointOfSaleId)
	if err != nil {
		t.Fatal(err)
	}
	if got.CurrentCufd.Cufd != "CUFD-CURRENT" || got.EventCufd.Cufd != "CUFD-OFFLINE" || got.Event.ID != event.ID {
		t.Fatalf("context=%+v", got)
	}
	// No active credential is a displayable state, not a failed form load.
	uc.cufdRepo = eventContextCufds{historical: &historical}
	got, err = uc.GetEventContext(inv.CompanyId, inv.PointOfSaleId)
	if err != nil || got.CurrentCufd != nil || got.EventCufd.Cufd != "CUFD-OFFLINE" {
		t.Fatalf("context=%+v err=%v", got, err)
	}
	// Storage failures must not masquerade as missing credentials.
	wantErr := errors.New("database unavailable")
	uc.cufdRepo = eventContextCufds{err: wantErr}
	if _, err := uc.GetEventContext(inv.CompanyId, inv.PointOfSaleId); !errors.Is(err, wantErr) {
		t.Fatalf("err=%v", err)
	}
	// The POS must belong to the authenticated company before reading CUFDs.
	foreign := inv.PointOfSale
	foreign.CompanyId = "other-company"
	uc.pointOfSaleRepo = &fakePointOfSaleRepo{pos: foreign}
	if _, err := uc.GetEventContext(inv.CompanyId, inv.PointOfSaleId); err == nil {
		t.Fatal("foreign POS accepted")
	}
}
