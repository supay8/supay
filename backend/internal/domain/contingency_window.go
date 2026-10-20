package domain

import (
	"fmt"
	"time"

	"github.com/brandsrx/supay/internal/domain/fiscal"
)

// ContingencyInvoiceWindow includes every linked invoice, including those
// already sent or accepted. SIAT timestamps have millisecond precision.
type ContingencyInvoiceWindow struct {
	Count          int64      `json:"count"`
	FirstIssueDate *time.Time `json:"firstIssueDate"`
	LastIssueDate  *time.Time `json:"lastIssueDate"`
}

func (w *ContingencyInvoiceWindow) Validate(start, end time.Time) error {
	if w == nil || w.Count == 0 {
		return nil
	}
	format := func(t time.Time) string { return t.In(fiscal.LaPaz).Format("02/01/2006 15:04:05.000") }
	if w.FirstIssueDate != nil && w.FirstIssueDate.Truncate(time.Millisecond).Before(start.Truncate(time.Millisecond)) {
		return NewConflictError(fmt.Sprintf("El inicio del evento (%s) deja fuera la primera factura vinculada (%s, hora Bolivia). El intervalo debe cubrir todas sus facturas antes de registrarlo en el SIAT", format(start), format(*w.FirstIssueDate)))
	}
	if w.LastIssueDate != nil && w.LastIssueDate.Truncate(time.Millisecond).After(end.Truncate(time.Millisecond)) {
		return NewConflictError(fmt.Sprintf("El fin del evento (%s) deja fuera la última factura vinculada (%s, hora Bolivia). El intervalo debe cubrir todas sus facturas antes de registrarlo en el SIAT", format(end), format(*w.LastIssueDate)))
	}
	return nil
}
