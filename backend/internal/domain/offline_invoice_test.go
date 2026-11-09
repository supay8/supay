package domain

import (
	"errors"
	"testing"
	"time"
)

func TestOfflinePreparationProtectsFiscalIdentityAndOwnership(t *testing.T) {
	now := time.Now()
	valid := Invoice{CompanyId: "company", PointOfSaleId: "pos", CufdId: "cufd", IssueDate: now, Status: InvoicePending,
		Company: Company{ID: "company"}, PointOfSale: PointOfSale{ID: "pos", CompanyId: "company"}, CufdRecord: Cufd{ID: "cufd", ValidFrom: now.Add(-time.Hour), ValidTo: now.Add(time.Hour)}}
	if err := valid.ValidateOfflinePreparation(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*Invoice)
	}{
		{"signed", func(i *Invoice) { cuf := "already-signed"; i.Cuf = &cuf }},
		{"already sending", func(i *Invoice) { i.Status = InvoiceSending }},
		{"another company", func(i *Invoice) { i.PointOfSale.CompanyId = "other" }},
		{"different credential", func(i *Invoice) { i.CufdRecord.ID = "other" }},
		{"outside original credential", func(i *Invoice) { i.IssueDate = i.CufdRecord.ValidTo.Add(time.Second) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := valid
			tc.change(&changed)
			if err := changed.ValidateOfflinePreparation(); err == nil {
				t.Fatal("invalid offline preparation accepted")
			}
		})
	}
}

func TestManualEventFactoryPreservesLegacyMarkerAndCopiedCUFD(t *testing.T) {
	inv := Invoice{PointOfSaleId: "pos", CufdId: "original", IssueDate: time.Now()}
	event := NewManualContingencyEvent(&inv)
	inv.CufdId = "changed"
	if *event.CufdID != "original" || !event.AwaitingManualRegistration() {
		t.Fatalf("factory aliases mutable source or loses manual state: %+v", event)
	}
	legacy := "Contingencia declarada manualmente; pendiente de registro del motivo ante el SIAT"
	if !(&ContingencyEvent{Reason: "OTRO", Description: &legacy}).AwaitingManualRegistration() {
		t.Fatal("existing persisted manual events are no longer recognized")
	}
	inv.CufdId = "original"
	if err := event.ValidateOfflineInvoice(&inv); err != nil {
		t.Fatal(err)
	}
	inv.PointOfSaleId = "another-pos"
	var conflict *ConflictError
	if err := event.ValidateOfflineInvoice(&inv); !errors.As(err, &conflict) {
		t.Fatalf("cross-POS event allowed: %v", err)
	}
}
