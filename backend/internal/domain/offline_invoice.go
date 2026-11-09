package domain

import (
	"strings"
	"time"
)

// Keep the persisted description compatible with existing manual events. The
// application does not infer an outage reason from an explicit offline request.
const ManualOfflineDescription = "Contingencia declarada manualmente; pendiente de registro del motivo ante el SIAT"

func NewManualContingencyEvent(inv *Invoice) *ContingencyEvent {
	cufdID, description := inv.CufdId, ManualOfflineDescription
	return &ContingencyEvent{
		PointOfSaleID: inv.PointOfSaleId,
		CufdID:        &cufdID,
		Reason:        "OTRO",
		Description:   &description,
		StartDate:     inv.IssueDate.Truncate(time.Millisecond),
	}
}

func (e *ContingencyEvent) AwaitingManualRegistration() bool {
	return e != nil && !e.IsSynced && e.Reason == "OTRO" && e.Description != nil && *e.Description == ManualOfflineDescription
}

func (e *ContingencyEvent) ValidateOfflineInvoice(inv *Invoice) error {
	sameFiscalContext := e.PointOfSaleID == inv.PointOfSaleId && e.CufdID != nil && *e.CufdID == inv.CufdId
	if e.IsSynced || e.EndDate != nil || !sameFiscalContext || inv.IssueDate.Before(e.StartDate) {
		return NewConflictError("el evento pendiente no admite esta factura; registre o concilie ese evento primero")
	}
	return nil
}

// ValidateOfflinePreparation protects identity and ownership, not the fiscal
// validity of a caller's event-registration interval (which is decided by SIN).
func (inv *Invoice) ValidateOfflinePreparation() error {
	if inv.Status != InvoicePending || inv.Archivo != "" || (inv.Cuf != nil && strings.TrimSpace(*inv.Cuf) != "") {
		return NewConflictError("solo un borrador sin identidad fiscal puede prepararse offline")
	}
	if inv.Company.ID != inv.CompanyId || inv.PointOfSale.CompanyId != inv.CompanyId || inv.PointOfSale.ID != inv.PointOfSaleId {
		return NewNotFoundError("punto de venta no encontrado")
	}
	cufd := inv.CufdRecord
	if cufd.ID == "" || cufd.ID != inv.CufdId || inv.IssueDate.Before(cufd.ValidFrom) || inv.IssueDate.After(cufd.ValidTo) {
		return NewConflictError("el borrador no conserva un CUFD utilizable para su fecha")
	}
	return nil
}
