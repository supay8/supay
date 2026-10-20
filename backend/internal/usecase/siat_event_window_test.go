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

func TestSignificantEventMustCoverEveryInvoiceBeforeSIATRegistration(t *testing.T) {
	for _, tc := range []struct{ name, start, end, want string }{
		{"stale end", "2026-10-18T20:21:20.467", "2026-10-19T20:22:32.342", "última factura"},
		{"late start", "2026-10-18T20:40:00.000", "2026-10-19T20:40:00.000", "primera factura"},
		{"same signed millisecond", "2026-10-18T20:37:18.135", "2026-10-19T20:38:25.223", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inv := testInvoice()
			first, _ := time.Parse(time.RFC3339Nano, "2026-10-19T00:37:18.135059Z")
			last, _ := time.Parse(time.RFC3339Nano, "2026-10-20T00:38:25.223754Z")
			start, _ := ParseFechaSiat("2026-10-18T20:21:20.467")
			pending := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: start}
			events := &windowContingencies{fakeContingencyRepo: &fakeContingencyRepo{latest: pending}, window: &domain.ContingencyInvoiceWindow{Count: 2, FirstIssueDate: &first, LastIssueDate: &last}}
			svc := &fakeEmissionService{eventResult: ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "123"}}
			uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: events, siatService: svc}
			_, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{FechaHoraInicioEvento: tc.start, FechaHoraFinEvento: tc.end})
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Bolivia") {
					t.Fatalf("err=%v", err)
				}
				if svc.eventCaptured != nil || pending.EndDate != nil || pending.IsSynced || events.updates != 0 {
					t.Fatal("invalid interval reached SIAT or changed the event")
				}
				return
			}
			if err != nil || svc.eventCaptured == nil || !pending.IsSynced {
				t.Fatalf("valid interval rejected: %v", err)
			}
		})
	}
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
	if _, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{}); !errors.Is(err, events.err) || svc.eventCaptured != nil {
		t.Fatalf("err=%v", err)
	}
}

func TestClosedUnconfirmedEventKeepsOriginalInterval(t *testing.T) {
	inv := testInvoice()
	start, _ := ParseFechaSiat("2026-10-18T20:21:20.467")
	end := start.Add(time.Hour)
	pending := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, StartDate: start, EndDate: &end}
	svc := &fakeEmissionService{}
	uc := &SiatUsecase{companyRepo: &fakeCompanyRepo{company: inv.Company}, pointOfSaleRepo: &fakePointOfSaleRepo{pos: inv.PointOfSale}, cufdRepo: &fakeCufdRepo{vigente: &inv.CufdRecord}, contingencyRepo: &fakeContingencyRepo{latest: pending}, siatService: svc}
	_, err := uc.RegistrarEventoSignificativo(context.Background(), inv.CompanyId, inv.PointOfSaleId, EventoSignificativoInput{FechaHoraInicioEvento: "2026-10-18T20:21:20.467", FechaHoraFinEvento: "2026-10-18T22:00:00.000"})
	if err == nil || !strings.Contains(err.Error(), "intervalo original") || svc.eventCaptured != nil || !pending.EndDate.Equal(end) {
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
