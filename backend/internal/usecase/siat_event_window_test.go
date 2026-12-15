package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type windowContingencies struct {
	*fakeContingencyRepo
	window *domain.ContingencyInvoiceWindow
	err    error
}

func (r *windowContingencies) GetInvoiceWindow(string, string) (*domain.ContingencyInvoiceWindow, error) {
	return r.window, r.err
}

func TestManualSignificantEventSendsDatesWithoutInvoiceCoverageChecks(t *testing.T) {
	for _, tc := range []struct{ name, start, end string }{
		{"stale end", "2026-11-08T16:30:00.000", "2026-11-08T16:35:00.000"},
		{"late start", "2026-11-08T16:45:00.000", "2026-11-08T16:50:00.000"},
		{"reversed interval", "2026-11-08T16:45:00.000", "2026-11-08T16:35:00.000"},
		{"equal instants", "2026-11-08T16:35:00.000", "2026-11-08T16:35:00.000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := testInvoice()
			last, _ := ParseFechaSiat("2026-11-08T16:40:13.889")
			pending := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: last}
			events := &windowContingencies{fakeContingencyRepo: &fakeContingencyRepo{latest: pending}, window: &domain.ContingencyInvoiceWindow{Count: 1, FirstIssueDate: &last, LastIssueDate: &last}, err: errors.New("invoice bounds must not be consulted for registration")}
			svc := &fakeEmissionService{eventResult: ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "123"}}
			closer := &manualEventCloserTest{}
			uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: events, siatService: svc, recoveryRepository: closer}
			_, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{FechaHoraInicioEvento: tc.start, FechaHoraFinEvento: tc.end})
			start, _ := ParseFechaSiat(tc.start)
			end, _ := ParseFechaSiat(tc.end)
			if err != nil || svc.eventCaptured == nil || !svc.eventCaptured.FechaHoraInicioEvento.Equal(start) || !svc.eventCaptured.FechaHoraFinEvento.Equal(end) || closer.called != end.After(start) || !pending.IsSynced {
				t.Fatalf("dates blocked/rewritten: err=%v request=%+v", err, svc.eventCaptured)
			}
		})
	}
}

type manualEventCloserTest struct {
	ports.ContingencyRecoveryRepository
	called bool
}

func (r *manualEventCloserTest) Claim(context.Context, ports.RecoveryTarget, string, time.Time, time.Duration) (bool, int, error) {
	return true, 0, nil
}
func (r *manualEventCloserTest) Finish(context.Context, ports.RecoveryTarget, string, time.Time, string) error {
	return nil
}
func (r *manualEventCloserTest) CloseEvent(context.Context, *domain.ContingencyEvent, time.Time) (bool, error) {
	return false, errors.New("manual registration used automatic date validation")
}
func (r *manualEventCloserTest) CloseEventForRegistration(ctx context.Context, e *domain.ContingencyEvent, end time.Time) (bool, error) {
	r.called = true
	e.EndDate = &end
	return true, nil
}

func TestEventContextReturnsInvoiceBoundsAndPropagatesReadFailures(t *testing.T) {
	inv := testInvoice()
	window := &domain.ContingencyInvoiceWindow{Count: 1, FirstIssueDate: &inv.IssueDate, LastIssueDate: &inv.IssueDate}
	events := &windowContingencies{fakeContingencyRepo: &fakeContingencyRepo{latest: &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: inv.IssueDate}}, window: window}
	svc := &fakeEmissionService{}
	uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: events, siatService: svc}
	got, err := uc.GetEventContext(inv.CompanyId, inv.PointOfSaleId)
	if err != nil || got.Invoices != window {
		t.Fatalf("context=%+v err=%v", got, err)
	}
	events.err = errors.New("invoice dates unavailable")
	if _, err := uc.GetEventContext(inv.CompanyId, inv.PointOfSaleId); !errors.Is(err, events.err) {
		t.Fatal(err)
	}
	if _, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{}); err != nil || svc.eventCaptured == nil {
		t.Fatalf("invoice bounds blocked registration: %v", err)
	}
}

func TestManualRetryUsesExplicitDatesForClosedUnconfirmedEvent(t *testing.T) {
	inv := testInvoice()
	start, _ := ParseFechaSiat("2026-10-18T20:21:20.467")
	end := start.Add(time.Hour)
	pending := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: start, EndDate: &end}
	svc := &fakeEmissionService{eventResult: ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "123"}}
	uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: &fakeContingencyRepo{latest: pending}, siatService: svc}
	_, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{FechaHoraInicioEvento: "2026-10-18T20:21:20.467", FechaHoraFinEvento: "2026-10-18T22:00:00.000"})
	want, _ := ParseFechaSiat("2026-10-18T22:00:00.000")
	if err != nil || svc.eventCaptured == nil || !svc.eventCaptured.FechaHoraFinEvento.Equal(want) || !pending.EndDate.Equal(want) {
		t.Fatalf("err=%v", err)
	}
}

func TestRecoveryDoesNotRegisterLegacyClosedEventMissingAnInvoice(t *testing.T) {
	inv := testInvoice()
	end := inv.IssueDate.Add(-time.Minute)
	event := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: inv.IssueDate.Add(-time.Hour), EndDate: &end}
	events := &windowContingencies{fakeContingencyRepo: &fakeContingencyRepo{latest: event}, window: &domain.ContingencyInvoiceWindow{Count: 1, FirstIssueDate: &inv.IssueDate, LastIssueDate: &inv.IssueDate}}
	svc := &fakeEmissionService{}
	runner := &ContingencyRecoveryService{siat: &SiatUsecase{contingencyRepo: events}}
	err := runner.registerEvent(context.Background(), svc, &inv.Company, &inv.PointOfSale, &inv.CufdRecord, event)
	if err == nil || !strings.Contains(err.Error(), "última factura") || svc.eventCaptured != nil || event.IsSynced {
		t.Fatalf("err=%v", err)
	}
}

// A server rejection for an unpersistable interval must remain the fiscal
// result, without changing the pending event or surfacing a database failure.
func TestRejectedUnrepresentableEventIntervalKeepsPendingEventUntouched(t *testing.T) {
	for _, endText := range []string{"2026-11-08T16:35:00.000", "2026-11-08T16:45:00.000"} {
		inv := testInvoice()
		originalStart := inv.IssueDate.Add(-time.Minute)
		pending := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: originalStart}
		events := &fakeContingencyRepo{latest: pending}
		upstream := &domain.SiatRejectionError{Operation: "registro", Messages: []domain.SiatRejectionMessage{{Code: 998, Message: "Rango de fechas inválido"}}}
		svc := &rejectingEventService{rejection: upstream}
		closer := &manualEventCloserTest{}
		uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: events, siatService: svc, recoveryRepository: closer}
		_, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{FechaHoraInicioEvento: "2026-11-08T16:45:00.000", FechaHoraFinEvento: endText})
		start, _ := ParseFechaSiat("2026-11-08T16:45:00.000")
		end, _ := ParseFechaSiat(endText)
		if !errors.Is(err, upstream) || svc.eventCaptured == nil || !svc.eventCaptured.FechaHoraInicioEvento.Equal(start) || !svc.eventCaptured.FechaHoraFinEvento.Equal(end) {
			t.Fatalf("SIN rejection lost or interval changed: err=%v request=%+v", err, svc.eventCaptured)
		}
		if closer.called || pending.IsSynced || pending.EndDate != nil || !pending.StartDate.Equal(originalStart) || events.updates != 0 || len(events.created) != 0 {
			t.Fatal("rejected interval changed the pending event")
		}
	}
}

type rejectingEventService struct {
	fakeEmissionService
	rejection error
}

func (s *rejectingEventService) RegisterSignificantEvent(ctx context.Context, event ports.FiscalEvent) (ports.FiscalEventResult, error) {
	s.eventCaptured = &event
	return ports.FiscalEventResult{}, s.rejection
}

type rejectingManualEventService struct {
	fakeEmissionService
	rejection error
}

func (s *rejectingManualEventService) RegisterSignificantEvent(_ context.Context, request ports.FiscalEvent) (ports.FiscalEventResult, error) {
	s.eventCaptured = &request
	return ports.FiscalEventResult{}, s.rejection
}

func TestInvertedManualIntervalReachesSINWithoutChangingStoredPendingEvent(t *testing.T) {
	inv := testInvoice()
	originalStart := inv.IssueDate
	pending := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: originalStart}
	events := &fakeContingencyRepo{latest: pending}
	closer := &manualEventCloserTest{}
	upstream := &domain.SiatRejectionError{Operation: "registro", Messages: []domain.SiatRejectionMessage{{Code: 981, Message: "Rango de fechas invalido"}}}
	svc := &rejectingManualEventService{rejection: upstream}
	uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: events, siatService: svc, recoveryRepository: closer}
	_, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{FechaHoraInicioEvento: "2026-11-08T16:45:00.000", FechaHoraFinEvento: "2026-11-08T16:35:00.000"})
	if !errors.Is(err, upstream) || svc.eventCaptured == nil || closer.called || pending.EndDate != nil || !pending.StartDate.Equal(originalStart) || pending.IsSynced || events.updates != 0 {
		t.Fatalf("date rejection was hidden or mutated the pending event: err=%v pending=%+v", err, pending)
	}
}
