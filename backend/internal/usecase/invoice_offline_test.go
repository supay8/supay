package usecase

import (
	"context"
	"errors"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/storage"
	"io"
	"strings"
	"testing"
	"time"
)

func TestCreateOfflineFlagPersistsReadableXMLWithoutOnlineEmission(t *testing.T) {
	uc, repo, _, _ := createTestUsecaseBuilder()
	svc := &fakeEmissionService{err: errors.New("no online invoice request allowed"), offlineResult: &ports.FiscalResult{Cuf: "CUF-MANUAL-OFFLINE", Xml: "<factura><Signature>firmada</Signature></factura>", Archivo: "compressed", XmlHash: "compressed-hash"}}
	uc.siatService = svc
	events := &fakeContingencyRepo{}
	uc.SetContingencyRepository(events)
	uc.SetFileService(NewInvoiceFileService(storage.NewMemoryObjectStorage(), &fakeInvoiceFileRepo{invoices: repo, rows: map[string]*domain.InvoiceFile{}}, time.Minute))
	input := minimalTestInvoice()
	input.Offline = true
	inv, err := uc.CreateSimplified(invoiceContext(), input)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Status != domain.InvoiceOffline || inv.EmissionType != "OFFLINE" || inv.Cuf == nil || inv.Xml == nil || inv.Archivo == "" || inv.ContingencyEventId == nil {
		t.Fatalf("incomplete offline invoice: %+v", inv)
	}
	if svc.emitCalls != 0 || svc.offlineCalls != 1 {
		t.Fatalf("online=%d offline=%d", svc.emitCalls, svc.offlineCalls)
	}
	xml, file, err := uc.fileService.ReadAll(invoiceContext(), inv.CompanyId, inv.ID, "xml")
	if err != nil || string(xml) != svc.offlineResult.Xml || file.SHA256 != *inv.XmlHash {
		t.Fatalf("XML not readable from persisted storage: file=%+v err=%v", file, err)
	}
	stored, _ := repo.GetByID(inv.CompanyId, inv.ID)
	if stored.Status != domain.InvoiceOffline || stored.ContingencyEventId == nil || *stored.ContingencyEventId != events.latest.ID || events.latest.IsSynced || events.latest.Reason == "FALLA_SERVIDOR_SIN" {
		t.Fatalf("incorrect persisted invoice/event: %+v %+v", stored, events.latest)
	}
	if !events.latest.AwaitingManualRegistration() {
		t.Fatal("the worker must wait for manual significant-event registration")
	}
	// The normal /emit route must not send the same already signed invoice again.
	if _, err := uc.Emit(invoiceContext(), inv.ID); err == nil || svc.emitCalls != 0 {
		t.Fatal("offline invoice was resent")
	}
}

func TestOfflineFlagSigningFailureReturnsExistingDraftAndNoOnlineFallback(t *testing.T) {
	uc, repo, _, _ := createTestUsecaseBuilder()
	svc := &fakeEmissionService{offlineErr: errors.New("signing unavailable")}
	uc.siatService = svc
	uc.SetContingencyRepository(&fakeContingencyRepo{})
	input := minimalTestInvoice()
	input.Offline = true
	inv, err := uc.CreateSimplified(invoiceContext(), input)
	if err == nil || !strings.Contains(err.Error(), "signing unavailable") || inv == nil || inv.ID == "" || len(repo.invoices) != 1 || svc.emitCalls != 0 {
		t.Fatalf("draft identity lost or fallback attempted: inv=%+v err=%v", inv, err)
	}
	if repo.invoices[inv.ID].Status != domain.InvoicePending {
		t.Fatal("unsigned draft must remain PENDING")
	}
}

func TestManualOfflineEventMarkerClearsAfterRegistration(t *testing.T) {
	description := domain.ManualOfflineDescription
	event := &domain.ContingencyEvent{Reason: "OTRO", Description: &description}
	if !event.AwaitingManualRegistration() {
		t.Fatal("manual event not detected")
	}
	event.IsSynced = true
	if event.AwaitingManualRegistration() {
		t.Fatal("registered event still blocked")
	}
	if (&domain.ContingencyEvent{Reason: "FALLA_SERVIDOR_SIN"}).AwaitingManualRegistration() {
		t.Fatal("automatic recovery was disabled")
	}
}

type blockedOfflineClaim struct{ ports.InvoiceRepository }

func (r *blockedOfflineClaim) ClaimContingencyEmission(context.Context, *domain.Invoice, string) (bool, error) {
	return false, nil
}

type failedOfflineTransition struct{ ports.InvoiceRepository }

func (r *failedOfflineTransition) TransitionStatus(tenant, id string, from, to domain.InvoiceStatus, reason domain.InvoiceTransitionReason, fields map[string]any, event *domain.InvoiceEvent) (bool, error) {
	if to == domain.InvoiceOffline {
		return false, errors.New("offline SQL write failed")
	}
	return r.InvoiceRepository.TransitionStatus(tenant, id, from, to, reason, fields, event)
}

type failedOfflineStorage struct{ ports.Storage }

func (s *failedOfflineStorage) Put(context.Context, string, io.Reader, domain.PutOptions) (domain.ObjectInfo, error) {
	return domain.ObjectInfo{}, errors.New("offline object write failed")
}

func TestManualOfflineCannotSignWhenClaimIsLost(t *testing.T) {
	uc, _ := newCountedOfflineCreation()
	svc := uc.siatService.(*fakeEmissionService)
	uc.invoiceRepo = &blockedOfflineClaim{InvoiceRepository: uc.invoiceRepo}
	input := minimalTestInvoice()
	input.Offline = true
	inv, err := uc.CreateSimplified(invoiceContext(), input)
	var conflict *EmissionInProgressError
	if inv == nil || !errors.As(err, &conflict) || svc.offlineCalls != 0 || svc.emitCalls != 0 {
		t.Fatalf("claim did not protect signing: invoice=%+v err=%v", inv, err)
	}
}

func TestManualOfflinePreservesIdentityAfterSignedPersistenceFailure(t *testing.T) {
	for _, failure := range []string{"object", "SQL"} {
		t.Run(failure, func(t *testing.T) {
			uc, counters := newCountedOfflineCreation()
			svc := uc.siatService.(*fakeEmissionService)
			if failure == "object" {
				uc.fileService.storage = &failedOfflineStorage{Storage: uc.fileService.storage}
			} else {
				uc.invoiceRepo = &failedOfflineTransition{InvoiceRepository: uc.invoiceRepo}
			}
			input := minimalTestInvoice()
			input.Offline = true
			inv, err := uc.EmitSimplified(invoiceContext(), input)
			if inv == nil || inv.ID == "" || err == nil || svc.emitCalls != 0 || svc.offlineCalls != 1 {
				t.Fatalf("lost identity or attempted online fallback: invoice=%+v err=%v", inv, err)
			}
			stored, loadErr := counters.invoice.InvoiceRepository.GetByID(inv.CompanyId, inv.ID)
			if loadErr != nil || stored.Status != domain.InvoiceSending {
				t.Fatalf("signed failure released the invoice for another emission: %+v %v", stored, loadErr)
			}
			if failure == "SQL" {
				data, _, readErr := uc.fileService.ReadAll(invoiceContext(), inv.CompanyId, inv.ID, "xml")
				if readErr != nil || string(data) != svc.offlineResult.Xml {
					t.Fatalf("signed bytes were lost: %v", readErr)
				}
			}
		})
	}
}

func TestOfflineHashDistinguishesCompressedArchiveAndStoredXML(t *testing.T) {
	uc, _ := newCountedOfflineCreation()
	input := minimalTestInvoice()
	input.Offline = true
	inv, err := uc.CreateSimplified(invoiceContext(), input)
	if err != nil {
		t.Fatal(err)
	}
	_, file, err := uc.fileService.ReadAll(invoiceContext(), inv.CompanyId, inv.ID, "xml")
	if err != nil || inv.XmlHash == nil || *inv.XmlHash != file.SHA256 || inv.HashArchivo != "compressed-hash" || inv.HashArchivo == *inv.XmlHash {
		t.Fatalf("hash semantics changed: inv=%+v file=%+v err=%v", inv, file, err)
	}
}
