package usecase

import (
	"context"
	"errors"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"testing"
	"time"
)

func TestActiveContingencyEmitsWithoutCallingSIAT(t *testing.T) {
	base := newFakeInvoiceRepo()
	inv := testInvoice()
	_ = base.Create(inv)
	event := &domain.ContingencyEvent{ID: "event-1", PointOfSaleID: inv.PointOfSaleId, Reason: "FALLA_SERVIDOR_SIN", CufdID: &inv.CufdId, StartDate: inv.IssueDate.Add(-time.Minute)}
	svc := &fakeEmissionService{err: errors.New("SIN must never be called"), offlineResult: &ports.FiscalResult{Cuf: "CUF-OFFLINE", Xml: "<offline/>", Archivo: "offline", XmlHash: "hash"}}
	uc := newTestUsecase(base, &fakeCatalogRepo{}, svc)
	uc.SetContingencyRepository(&fakeContingencyRepo{latest: event})
	uc.cufdRepo = &fakeCufdRepo{vigente: &inv.CufdRecord}
	// A failing credential provider proves that offline emission cannot depend on
	// asking SIN to renew credentials while the event is open.
	uc.credentials = &fakeCredentialProvider{cuisErr: context.DeadlineExceeded, cufdErr: context.DeadlineExceeded}
	got, err := uc.Emit(invoiceContext(), inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.InvoiceOffline || svc.emitCalls != 0 || svc.offlineCalls != 1 {
		t.Fatalf("status=%s emit=%d offline=%d", got.Status, svc.emitCalls, svc.offlineCalls)
	}
}
func TestContingencyCufdBoundedValidity(t *testing.T) {
	start := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	id := "cufd"
	c := &domain.Cufd{ID: id, Cufd: "CODE", ControlCode: "CONTROL", ValidFrom: start, ValidTo: start.Add(24 * time.Hour)}
	e := &domain.ContingencyEvent{CufdID: &id, Reason: "FALLA_SERVIDOR_SIN", StartDate: start.Add(time.Hour)}
	if !contingencyCufdUsable(c, e, start.Add(48*time.Hour)) {
		t.Fatal("outage CUFD extension rejected")
	}
	if contingencyCufdUsable(c, e, start.Add(73*time.Hour)) {
		t.Fatal("expired outage CUFD accepted")
	}
	e.StartDate = start.Add(25 * time.Hour)
	if contingencyCufdUsable(c, e, start.Add(48*time.Hour)) {
		t.Fatal("CUFD already expired before outage accepted")
	}
}
func TestReconciliationOnlyExplicitAbsenceAllowsReplacement(t *testing.T) {
	for _, code := range []int{0, 901, 902, 904, 908, 914, 995} {
		if siatInvoiceNotRegistered(ports.FiscalDocumentResult{CodigoEstado: code}) {
			t.Fatalf("code %d authorized replacement", code)
		}
	}
	for _, code := range []int{924, 946} {
		if !siatInvoiceNotRegistered(ports.FiscalDocumentResult{CodigoEstado: code}) {
			t.Fatalf("absence %d not recognized", code)
		}
	}
}
func TestSIATHTTPFailuresRecognizedWithoutMisclassifyingValidation(t *testing.T) {
	for _, message := range []string{"HTTP 500", "unexpected HTTP status code: 503", "status code 502", "HTTP 504 Gateway Timeout"} {
		if !isSIATConnectivityError(errors.New(message)) {
			t.Fatal(message)
		}
	}
	if isSIATConnectivityError(errors.New("invoice total 500 is invalid")) {
		t.Fatal("business validation treated as outage")
	}
}
func TestRecoveryBackoffIsBounded(t *testing.T) {
	if recoveryBackoff(0) != 30*time.Second || recoveryBackoff(1) != time.Minute || recoveryBackoff(100) != 10*time.Minute {
		t.Fatal("invalid recovery schedule")
	}
}

func TestDispatchDistinguishesOutageAndFiscalRejection(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    int
		status  domain.InvoiceStatus
		wantErr bool
	}{
		{"service unavailable", 995, domain.InvoiceSending, false},
		{"duplicate CUF needs verification", 1000, domain.InvoiceSending, false},
		{"fiscal rejection", 902, domain.InvoiceRejected, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newFakeInvoiceRepo()
			inv := testInvoice()
			_ = base.Create(inv)
			prepared := preparedFixture(t)
			svc := &pipelineService{prepare: func(context.Context, ports.FiscalDocument) (ports.FiscalResult, error) { return prepared, nil }, dispatch: func(context.Context, ports.FiscalDocument, ports.FiscalResult) (ports.FiscalResult, error) {
				result := prepared
				result.CodigoEstado = tc.code
				return result, nil
			}}
			uc := newTestUsecase(base, &fakeCatalogRepo{}, svc)
			uc.SetContingencyRepository(&fakeContingencyRepo{})
			uc.invoiceRepo = &preparationRepo{fakeInvoiceRepo: base, store: func(context.Context, *domain.Invoice) error { return nil }}
			_, err := uc.Emit(invoiceContext(), inv.ID)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v", err)
			}
			got, _ := base.GetByID(inv.CompanyId, inv.ID)
			if got.Status != tc.status || svc.offlineCalls != 0 {
				t.Fatalf("status=%s offline=%d", got.Status, svc.offlineCalls)
			}
		})
	}
}
