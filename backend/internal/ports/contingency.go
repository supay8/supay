package ports

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
	"time"
)

// ContingencyRecoveryRepository is reserved for the internal recovery worker.
// Leases and retry dates are durable and isolated by tenant and point of sale.
type RecoveryTarget struct{ CompanyID, PointOfSaleID string }
type ContingencyRecoveryRepository interface {
	ListTargets(context.Context, time.Time, int) ([]RecoveryTarget, error)
	Claim(context.Context, RecoveryTarget, string, time.Time, time.Duration) (bool, int, error)
	Finish(context.Context, RecoveryTarget, string, time.Time, string) error
	ListEvents(context.Context, RecoveryTarget) ([]*domain.ContingencyEvent, error)
	ListSendingIDs(context.Context, RecoveryTarget, time.Time) ([]string, error)
	CloseEvent(context.Context, *domain.ContingencyEvent, time.Time) (bool, error)
	// ArchiveNotRegistered preserves the original object in invoice_documents.
	// It only releases its current-file pointer after SIAT explicitly returns 924.
	ArchiveNotRegistered(context.Context, *domain.Invoice) error
}

// UnsentAttemptArchiver archives a prepared online attempt whose request never
// left this server (the connection to SIN could not be established). Only that
// proof allows the sale to be re-signed offline right away instead of waiting
// for SIN to confirm the original CUF was not registered.
type UnsentAttemptArchiver interface {
	ArchiveUnsentAttempt(context.Context, *domain.Invoice) error
}

// FiscalEventLookup reconciles a lost event-registration response before retrying.
type FiscalEventLookup interface {
	FindSignificantEvent(context.Context, FiscalEvent) (*FiscalEventResult, error)
}

// ActiveContingencyReader is implemented by the production event repository.
type ActiveContingencyReader interface {
	GetActiveByPointOfSale(context.Context, string) (*domain.ContingencyEvent, error)
}

// ContingencyInvoiceWindowReader reads the dates of all invoices linked to an event.
type ContingencyInvoiceWindowReader interface {
	GetInvoiceWindow(string, string) (*domain.ContingencyInvoiceWindow, error)
}

// ContingencyClaimStore serializes an offline claim with event closure.
type ContingencyClaimStore interface {
	ClaimContingencyEmission(context.Context, *domain.Invoice, string) (bool, error)
}

// ManualContingencyEventCloser freezes a caller-supplied interval without fiscal
// date checks. The shared lease and event row lock still serialize emissions.
type ManualContingencyEventCloser interface {
	CloseEventForRegistration(context.Context, *domain.ContingencyEvent, time.Time) (bool, error)
}
