package postgres

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/google/uuid"
)

func TestOperationAuditKeepsSentAndAcceptedMembership(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	ctx := context.Background()
	end := time.Now()
	code := "EVENT-AUDIT"
	event := &domain.ContingencyEvent{PointOfSaleID: f.posID, CufdID: &f.cufd.ID, Reason: "FALLA_SERVIDOR_SIN", StartDate: end.Add(-time.Hour), EndDate: &end, IsSynced: true, SiatEventCode: &code}
	if err := NewPostgresContingencyEventRepository(db).Create(event); err != nil {
		t.Fatal(err)
	}
	inv := nuevaFacturaPendiente(f)
	inv.Status = domain.InvoiceOffline
	inv.EmissionType = string(models.EmissionOffline)
	inv.ContingencyEventId = &event.ID
	inv.Modalidad = 2
	cuf := "CUF-AUDIT"
	inv.Cuf = &cuf
	if err := NewPostgresInvoiceRepository(db).Create(inv); err != nil {
		t.Fatal(err)
	}
	r := NewPostgresSentPackageRepository(db)
	pkg := &domain.SentPackage{CompanyId: f.companyID, PointOfSaleId: f.posID, Type: domain.PackageTypePaquete, ContingencyEventId: &event.ID,
		CantidadFacturas: 1, CodigoDocumentoSector: 1, CodigoTipoFactura: 1, CodigoEmision: 2, Modalidad: 2, CufdID: f.cufd.ID, Cufd: f.cufd.Cufd, Cuis: "DO-NOT-EXPOSE"}
	if err := r.ReserveBatch(pkg, []string{inv.ID}, domain.InvoiceOffline); err != nil {
		t.Fatal(err)
	}
	pkg.Status = domain.PackageStatusSent
	pkg.CodigoRecepcion = "AUDIT-RECEIPT"
	sent := domain.InvoiceSent
	if err := r.UpdateBatch(pkg, &sent); err != nil {
		t.Fatal(err)
	}
	for _, code := range []int{901, 904, 908} {
		var status *domain.InvoiceStatus
		if code == 908 {
			pkg.Status = domain.PackageStatusAccepted
			accepted := domain.InvoiceAccepted
			status = &accepted
		}
		pkg.ValidationCheck = &domain.BatchCheck{CheckedAt: time.Now(), SiatCode: code, Transaccion: code != 904, Messages: json.RawMessage(`[{"codigo":123,"descripcion":"respuesta de prueba"}]`)}
		if code == 908 {
			validMessages := pkg.ValidationCheck.Messages
			pkg.ValidationCheck.Messages = json.RawMessage(`{`)
			if err := r.UpdateBatch(pkg, status); err == nil {
				t.Fatal("invalid audit response should roll back the fiscal update")
			}
			stored, err := r.GetBatchAudit(ctx, f.companyID, pkg.ID)
			if err != nil || stored.Batch.Status != domain.PackageStatusSent || len(stored.Checks) != 2 || stored.Invoices[0].Status != domain.InvoiceSent {
				t.Fatalf("audit and fiscal status were not atomic: detail=%+v err=%v", stored, err)
			}
			pkg.ValidationCheck.Messages = validMessages
		}
		if err := r.UpdateBatch(pkg, status); err != nil {
			t.Fatal(err)
		}
		detail, err := r.GetBatchAudit(ctx, f.companyID, pkg.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(detail.Invoices) != 1 || detail.Invoices[0].ID != inv.ID || detail.Batch.LastSiatCode == nil || *detail.Batch.LastSiatCode != code {
			t.Fatalf("detail=%+v", detail)
		}
		if code != 908 && detail.Invoices[0].Status != domain.InvoiceSent {
			t.Fatal("pending/observed was treated as accepted")
		}
	}
	detail, err := r.GetBatchAudit(ctx, f.companyID, pkg.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Checks) != 3 || detail.Checks[0].SiatCode != 908 || detail.Batch.Status != domain.PackageStatusAccepted {
		t.Fatalf("detail=%+v", detail)
	}
	rows, total, err := r.ListBatchAudit(ctx, f.companyID, domain.OperationAuditFilter{Status: "ACCEPTED", EventID: event.ID, Limit: 20})
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("rows=%v total=%d err=%v", rows, total, err)
	}
	e, err := r.GetContingencyAudit(ctx, f.companyID, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if e.Event.AcceptedCount != 1 || e.Event.SentCount != 0 || e.Event.BatchCount != 1 || len(e.Invoices) != 1 {
		t.Fatalf("event=%+v", e)
	}
	events, total, err := r.ListContingencyAudit(ctx, f.companyID, domain.OperationAuditFilter{Status: "REGISTERED", Limit: 20})
	if err != nil || total != 1 || len(events) != 1 {
		t.Fatalf("events=%v total=%d err=%v", events, total, err)
	}
	other := uuid.NewString()
	if _, err := r.GetBatchAudit(ctx, other, pkg.ID); err == nil {
		t.Fatal("batch leaked across tenants")
	}
	if _, err := r.GetContingencyAudit(ctx, other, event.ID); err == nil {
		t.Fatal("event leaked across tenants")
	}
	_, total, err = r.ListBatchAudit(ctx, other, domain.OperationAuditFilter{Limit: 20})
	if err != nil || total != 0 {
		t.Fatalf("tenant isolation: total=%d err=%v", total, err)
	}
	if err := db.Exec("DELETE FROM sent_package_checks WHERE sent_package_id=?", pkg.ID).Error; err == nil {
		t.Fatal("audit history is mutable")
	}
}
