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

func TestManualEventClosureDoesNotValidateLinkedInvoiceDates(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	issue := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	event := &domain.ContingencyEvent{PointOfSaleID: f.posID, CufdID: &f.cufd.ID, Reason: "OTRO", StartDate: issue.Add(-time.Minute)}
	events := NewPostgresContingencyEventRepository(db)
	if err := events.Create(event); err != nil {
		t.Fatal(err)
	}
	inv := nuevaFacturaPendiente(f)
	inv.IssueDate = issue
	inv.Status = domain.InvoiceOffline
	inv.EmissionType = "OFFLINE"
	inv.ContingencyEventId = &event.ID
	if err := NewPostgresInvoiceRepository(db).Create(inv); err != nil {
		t.Fatal(err)
	}
	// The user's end precedes the invoice. Manual registration still freezes
	// that exact interval for SIN; the automatic closure test above stays strict.
	end := issue.Add(-30 * time.Second)
	if closed, err := NewPostgresContingencyRecoveryRepository(db).CloseEventForRegistration(context.Background(), event, end); err != nil || !closed {
		t.Fatalf("closed=%v err=%v", closed, err)
	}
	stored, err := events.GetLatestByPointOfSale(f.posID)
	if err != nil || stored.EndDate == nil || !stored.EndDate.Equal(end) || !stored.StartDate.Equal(issue.Add(-time.Minute)) {
		t.Fatalf("manual interval rewritten: %+v err=%v", stored, err)
	}
}

func TestAutomaticEventClosureRejectsInvalidOrderBeforeReadingInvoices(t *testing.T) {
	start := time.Now()
	for _, end := range []time.Time{start, start.Add(-time.Second)} {
		// A nil transaction is deliberate: invalid ordering must stop before
		// any invoice query, independently of the database adapter.
		if err := validateAutomaticEventClosure(nil, nil, start, end); err == nil {
			t.Fatal("automatic closure accepted an invalid interval")
		}
	}
}

func TestManualEventClosurePreservesPOSAndConcurrentEmissionGuards(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	start := time.Now().Add(-time.Minute).Truncate(time.Millisecond)
	end := start.Add(time.Second)
	event := &domain.ContingencyEvent{PointOfSaleID: f.posID, CufdID: &f.cufd.ID, Reason: "OTRO", StartDate: start}
	events := NewPostgresContingencyEventRepository(db)
	if err := events.Create(event); err != nil {
		t.Fatal(err)
	}
	recovery := NewPostgresContingencyRecoveryRepository(db)
	foreignPOS := *event
	foreignPOS.PointOfSaleID = uuid.NewString()
	if closed, err := recovery.CloseEventForRegistration(context.Background(), &foreignPOS, end); err != nil || closed {
		t.Fatalf("event was closed through a different POS: closed=%v err=%v", closed, err)
	}

	inv := nuevaFacturaPendiente(f)
	inv.Status = domain.InvoiceSending
	inv.IssueDate = start.Add(30 * time.Second)
	inv.ContingencyEventId = &event.ID
	if err := NewPostgresInvoiceRepository(db).Create(inv); err != nil {
		t.Fatal(err)
	}
	if closed, err := recovery.CloseEventForRegistration(context.Background(), event, end); err != nil || closed {
		t.Fatalf("manual closure ignored an emission in progress: closed=%v err=%v", closed, err)
	}
	stored, err := events.GetLatestByPointOfSale(f.posID)
	if err != nil || stored.EndDate != nil || event.EndDate != nil {
		t.Fatalf("blocked closure changed the event: %+v err=%v", stored, err)
	}

	if err := db.Exec("UPDATE invoices SET status='OFFLINE' WHERE tenant_id=? AND id=?", f.companyID, inv.ID).Error; err != nil {
		t.Fatal(err)
	}
	// The interval has valid ordering for persistence but excludes the linked
	// invoice. SIN validates that fiscal mismatch during manual registration.
	if closed, err := recovery.CloseEventForRegistration(context.Background(), event, end); err != nil || !closed {
		t.Fatalf("manual date policy changed: closed=%v err=%v", closed, err)
	}
}
