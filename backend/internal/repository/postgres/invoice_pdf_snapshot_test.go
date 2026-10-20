package postgres

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/pdf"
	"github.com/brandsrx/supay/internal/storage"
	"github.com/brandsrx/supay/internal/usecase"
)

func TestPendingPDFIsPersistedAndReplacedAfterConfirmation(t *testing.T) {
	db := newTestDB(t)
	_, inv, files, _ := seedUncertainRecovery(t, db, &recoveryFiscal{})
	service := pdf.NewService(db)
	service.SetFileWriter(files)
	ctx := context.Background()
	pending, err := service.GenerateInvoicePDFWithContext(ctx, inv.ID)
	if err != nil || !bytes.HasPrefix(pending, []byte("%PDF")) {
		t.Fatalf("PDF SENDING: %v", err)
	}
	fileRepo := NewPostgresInvoiceFileRepository(db)
	first, err := fileRepo.FindFile(ctx, inv.CompanyId, inv.ID, "pdf")
	if err != nil {
		t.Fatal(err)
	}
	key, _ := domain.InvoicePDFObjectKey(inv.CompanyId, inv.ID, *inv.Cuf, domain.InvoiceSending)
	if first.StorageKey != key {
		t.Fatalf("PDF no identifica el estado: %s", first.StorageKey)
	}
	// A cache hit must preserve exactly the same immutable PDF bytes.
	cached, err := service.GenerateInvoicePDFWithContext(ctx, inv.ID)
	if err != nil || !bytes.Equal(cached, pending) {
		t.Fatal("PDF pendiente no reutilizado", err)
	}
	accepted, err := NewPostgresInvoiceRepository(db).TransitionStatus(inv.CompanyId, inv.ID,
		domain.InvoiceSending, domain.InvoiceAccepted, domain.TransitionSIATReconciliation, nil, nil)
	if err != nil || !accepted {
		t.Fatal("aceptación", err)
	}
	final, err := service.GenerateInvoicePDFWithContext(ctx, inv.ID)
	if err != nil || bytes.Equal(final, pending) {
		t.Fatal("PDF aceptado conserva la versión pendiente", err)
	}
	current, err := fileRepo.FindFile(ctx, inv.CompanyId, inv.ID, "pdf")
	if err != nil || current.StorageKey == first.StorageKey {
		t.Fatal("referencia PDF no avanzó", err)
	}
	var versions int64
	if err := db.Table("invoice_documents").Where("invoice_id = ? AND document_type = 'PDF'", inv.ID).Count(&versions).Error; err != nil || versions != 2 {
		t.Fatal("versiones PDF no conservadas", versions, err)
	}
	// An old render cannot publish over the accepted representation.
	if err := fileRepo.StorePDFSnapshot(ctx, first, *inv.Cuf, domain.InvoiceSending); err == nil {
		t.Fatal("una generación pendiente reemplazó el PDF aceptado")
	}
	current, _ = fileRepo.FindFile(ctx, inv.CompanyId, inv.ID, "pdf")
	if current.StorageKey == first.StorageKey {
		t.Fatal("el PDF volvió al estado pendiente")
	}
	for _, transition := range []struct {
		from, to domain.InvoiceStatus
		reason   domain.InvoiceTransitionReason
	}{
		{domain.InvoiceAccepted, domain.InvoiceCancelled, domain.TransitionCancellation},
		{domain.InvoiceCancelled, domain.InvoiceAccepted, domain.TransitionCancellationRevert},
	} {
		fields := map[string]any{"motivo_anulacion": nil, "fecha_anulacion": nil}
		if transition.to == domain.InvoiceCancelled {
			fields["motivo_anulacion"], fields["fecha_anulacion"] = 1, time.Now()
		}
		if ok, err := NewPostgresInvoiceRepository(db).TransitionStatus(inv.CompanyId, inv.ID, transition.from, transition.to, transition.reason, fields, nil); err != nil || !ok {
			t.Fatalf("transición %s: %v", transition.to, err)
		}
		data, err := service.GenerateInvoicePDFWithContext(ctx, inv.ID)
		if err != nil {
			t.Fatalf("PDF %s: %v", transition.to, err)
		}
		if transition.to == domain.InvoiceAccepted && !bytes.Equal(data, final) {
			t.Fatal("la representación aceptada original fue alterada")
		}
	}
}

func TestPendingPDFRequiresPersistedXML(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	inv := nuevaFacturaPendiente(f)
	invoices := NewPostgresInvoiceRepository(db)
	if err := invoices.Create(inv); err != nil {
		t.Fatal(err)
	}
	if _, err := invoices.ClaimForEmission(inv.CompanyId, inv.ID); err != nil {
		t.Fatal(err)
	}
	files := usecase.NewInvoiceFileService(storage.NewMemoryObjectStorage(), NewPostgresInvoiceFileRepository(db), time.Minute)
	service := pdf.NewService(db)
	service.SetFileWriter(files)
	if _, err := service.GenerateInvoicePDFWithContext(context.Background(), inv.ID); err == nil {
		t.Fatal("se generó PDF antes de persistir el XML")
	}
}
