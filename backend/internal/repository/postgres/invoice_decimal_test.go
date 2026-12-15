package postgres

import (
	"testing"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/shopspring/decimal"
)

func TestToModelInvoiceRedondeaSegunEscalaFiscal(t *testing.T) {
	inv := &domain.Invoice{
		TipoCambio: 6.965555,
		Subtotal:   100.25 + 2*25.125,
		Discount:   0.005,
		Total:      0.1 + 0.2,
		Items: []domain.InvoiceItem{{
			Quantity:  1.234567,
			UnitPrice: 2.345678,
			Discount:  0.005,
			Subtotal:  2.899,
		}},
	}

	got := toModelInvoice(inv)
	checks := []struct {
		name string
		got  decimal.Decimal
		want string
	}{
		{"tipo de cambio", got.TipoCambio, "6.96556"},
		{"subtotal", got.Subtotal, "150.50"},
		{"descuento", got.Discount, "0.01"},
		{"total sin ruido binario", got.Total, "0.30"},
		{"cantidad", got.Items[0].Quantity, "1.23457"},
		{"precio unitario", got.Items[0].UnitPrice, "2.34568"},
		{"descuento de línea", got.Items[0].Discount, "0.01"},
		{"subtotal de línea", got.Items[0].Subtotal, "2.90"},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			if !check.got.Equal(decimal.RequireFromString(check.want)) {
				t.Fatalf("got %s, want %s", check.got, check.want)
			}
		})
	}
}

func TestCreatedInvoiceSnapshotKeepsStoredDecimalPrecision(t *testing.T) {
	inv := &domain.Invoice{TipoCambio: 1.234999, Subtotal: 1.005001, Discount: 0.005001, Total: 1.005001, Items: []domain.InvoiceItem{{Quantity: 1.234999, UnitPrice: 2.344999, Discount: 0.005001, Subtotal: 2.895001}}}
	stored := toModelInvoice(inv)
	applyCreatedInvoiceSnapshot(inv, &stored)
	if inv.TipoCambio != 1.235 || inv.Subtotal != 1.01 || inv.Discount != 0.01 || inv.Total != 1.01 || inv.Items[0].Quantity != 1.235 || inv.Items[0].UnitPrice != 2.345 || inv.Items[0].Discount != 0.01 || inv.Items[0].Subtotal != 2.90 {
		t.Fatalf("returned snapshot differs from stored fiscal precision: %+v item=%+v", inv, inv.Items[0])
	}
}

func TestCreatedInvoiceSnapshotMatchesPostgresRead(t *testing.T) {
	db := newTestDB(t)
	fixture := seedFixture(t, db)
	inv := nuevaFacturaPendiente(fixture)
	inv.TipoCambio = 1.234999
	inv.Subtotal = 1.005001
	inv.Total = 1.005001
	inv.Items[0].Quantity = 1.234999
	inv.Items[0].UnitPrice = 2.344999
	repo := NewPostgresInvoiceRepository(db)
	if err := repo.Create(inv); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.GetByID(fixture.companyID, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inv.TipoCambio != loaded.TipoCambio || inv.Subtotal != loaded.Subtotal || inv.Total != loaded.Total || inv.Items[0].Quantity != loaded.Items[0].Quantity || inv.Items[0].UnitPrice != loaded.Items[0].UnitPrice {
		t.Fatalf("immediate signing snapshot differs from reload: created=%+v loaded=%+v", inv, loaded)
	}
}
