package usecase

import (
	"context"
	"errors"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

// An offline request orchestrates domain checks, a local signature and durable
// state transitions. It never dispatches the invoice to SIN.
func (uc *InvoiceUsecase) prepareDeclaredOffline(ctx context.Context, created *domain.Invoice) (*domain.Invoice, error) {
	if uc.contingencyRepo == nil {
		return nil, domain.NewConflictError("repositorio de contingencias no configurado")
	}
	// Work on a snapshot: unsuccessful signing must not change the returned draft.
	inv := *created
	if err := inv.ValidateOfflinePreparation(); err != nil {
		return nil, err
	}
	if err := uc.validateEmissionPayload(&inv); err != nil {
		return nil, err
	}
	req, err := uc.buildOfflineSolicitudFactura(&inv)
	if err != nil {
		return nil, err
	}
	svc, err := uc.resolveEmissionService(ctx, inv.CompanyId)
	if err != nil {
		return nil, err
	}
	if _, ok := svc.(ports.OfflineFiscalService); !ok {
		return nil, domain.NewConflictError("el adaptador no permite firmar offline")
	}
	event, err := uc.declaredOfflineEvent(&inv)
	if err != nil {
		return nil, err
	}
	inv.ContingencyEventId, inv.EmissionType = &event.ID, "OFFLINE"
	if err := uc.claimOfflineDraft(ctx, &inv, event.ID); err != nil {
		return nil, err
	}
	prepared, err := uc.prepareOfflineForEvent(ctx, &inv, svc, *req, event)
	if err != nil {
		return nil, errors.Join(err, uc.releaseUnsignedOfflineDraft(ctx, &inv))
	}
	return prepared, nil
}

func (uc *InvoiceUsecase) declaredOfflineEvent(inv *domain.Invoice) (*domain.ContingencyEvent, error) {
	event, err := uc.contingencyRepo.GetLatestByPointOfSale(inv.PointOfSaleId)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if event != nil && !event.IsSynced {
		return event, event.ValidateOfflineInvoice(inv)
	}
	event = domain.NewManualContingencyEvent(inv)
	if err := uc.contingencyRepo.Create(event); err != nil {
		return nil, err
	}
	// Production may reuse an event created by another request under its lock.
	return event, event.ValidateOfflineInvoice(inv)
}

func (uc *InvoiceUsecase) claimOfflineDraft(ctx context.Context, inv *domain.Invoice, eventID string) error {
	var claimed bool
	var err error
	if store, ok := uc.invoiceRepo.(ports.ContingencyClaimStore); ok {
		claimed, err = store.ClaimContingencyEmission(ctx, inv, eventID)
	} else {
		claimed, err = uc.invoiceRepo.TransitionStatus(inv.CompanyId, inv.ID, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart,
			map[string]any{"contingency_event_id": eventID, "cufd_id": inv.CufdId}, invoiceTransitionEvent(inv, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, map[string]any{"source": "ManualOffline"}))
	}
	if err != nil {
		return err
	}
	if !claimed {
		return &EmissionInProgressError{}
	}
	return nil
}

func (uc *InvoiceUsecase) releaseUnsignedOfflineDraft(ctx context.Context, inv *domain.Invoice) error {
	// Once a signed identity exists, storage/SQL failures require reconciliation.
	if inv.Cuf != nil && *inv.Cuf != "" {
		return nil
	}
	_, err := uc.invoiceRepo.TransitionStatus(inv.CompanyId, inv.ID, domain.InvoiceSending, domain.InvoicePending, domain.TransitionTransportFailure, nil,
		invoiceTransitionEvent(inv, domain.InvoiceSending, domain.InvoicePending, domain.TransitionTransportFailure, map[string]any{"source": "ManualOffline"}))
	return err
}
