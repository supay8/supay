package postgres

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
)

func TestContingencyClosureRejectsDatesOutsideAllLinkedInvoices(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	first := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	last := first.Add(45*time.Minute + 754*time.Microsecond)
	event := &domain.ContingencyEvent{PointOfSaleID: f.posID, CufdID: &f.cufd.ID, Reason: "FALLA_SERVIDOR_SIN", StartDate: first.Add(-time.Minute)}
	events := NewPostgresContingencyEventRepository(db)
	if err := events.Create(event); err != nil {
		t.Fatal(err)
	}
	for i, issue := range []time.Time{first, last} {
		inv := nuevaFacturaPendiente(f)
		inv.IssueDate, inv.InvoiceNumber = issue, i+1
		inv.Status, inv.EmissionType, inv.ContingencyEventId = domain.InvoiceOffline, "OFFLINE", &event.ID
		if err := NewPostgresInvoiceRepository(db).Create(inv); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if err := db.Exec("UPDATE invoices SET status='ACCEPTED' WHERE id=?", inv.ID).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	reader := events.(ports.ContingencyInvoiceWindowReader)
	window, err := reader.GetInvoiceWindow(f.companyID, event.ID)
	if err != nil || window.Count != 2 || !window.FirstIssueDate.Equal(first) {
		t.Fatalf("window=%+v err=%v", window, err)
	}
	foreign, err := reader.GetInvoiceWindow(uuid.NewString(), event.ID)
	if err != nil || foreign.Count != 0 || foreign.FirstIssueDate != nil {
		t.Fatalf("tenant leak: %+v %v", foreign, err)
	}
	recovery := NewPostgresContingencyRecoveryRepository(db)
	if closed, err := recovery.CloseEvent(context.Background(), event, last.Add(-time.Minute)); closed || err == nil || !strings.Contains(err.Error(), "última factura") {
		t.Fatalf("closed=%v err=%v", closed, err)
	}
	stored, _ := events.GetLatestByPointOfSale(f.posID)
	if stored.EndDate != nil || event.EndDate != nil {
		t.Fatal("failed closure changed the event")
	}
	lateStart := *event
	lateStart.StartDate = first.Add(time.Minute)
	if closed, err := recovery.CloseEvent(context.Background(), &lateStart, last); closed || err == nil || !strings.Contains(err.Error(), "primera factura") {
		t.Fatalf("closed=%v err=%v", closed, err)
	}
	// The XML and SIAT use milliseconds; a DB timestamp with extra microseconds
	// in the same millisecond belongs to the interval.
	if closed, err := recovery.CloseEvent(context.Background(), event, last.Truncate(time.Millisecond)); err != nil || !closed {
		t.Fatalf("closed=%v err=%v", closed, err)
	}
}
