package usecase

import (
	"context"
	"log/slog"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

// Freeze an open event while coordinating concurrent offline claims. This does
// not decide whether the interval is fiscally valid; the SIN handles that.
func (uc *SiatUsecase) closeEventForManualRegistration(ctx context.Context, pending *domain.ContingencyEvent, request *ports.FiscalEvent) error {
	if pending == nil || pending.EndDate != nil || uc.recoveryRepository == nil {
		return nil
	}
	// The database stores only intervals with end > start. An unrepresentable
	// interval must still reach SIN unchanged; do not close the local event
	// before its fiscal response or turn the storage constraint into a refusal.
	if !request.FechaHoraFinEvento.After(request.FechaHoraInicioEvento) {
		return nil
	}
	closing := *pending
	closing.StartDate = request.FechaHoraInicioEvento
	closeEvent := uc.recoveryRepository.CloseEvent
	if manual, ok := uc.recoveryRepository.(ports.ManualContingencyEventCloser); ok {
		closeEvent = manual.CloseEventForRegistration
	}
	closed, err := closeEvent(ctx, &closing, request.FechaHoraFinEvento)
	if err != nil {
		return err
	}
	if !closed {
		return domain.NewConflictError("hay emisiones en curso; espere antes de cerrar el evento")
	}
	pending.StartDate, pending.EndDate = closing.StartDate, closing.EndDate
	request.FechaHoraInicioEvento = closing.StartDate
	request.FechaHoraFinEvento = *closing.EndDate
	return nil
}

func findOrRegisterSignificantEvent(ctx context.Context, service ports.FiscalEvents, request ports.FiscalEvent) (ports.FiscalEventResult, error) {
	if lookup, ok := service.(ports.FiscalEventLookup); ok {
		previous, err := lookup.FindSignificantEvent(ctx, request)
		if err != nil {
			return ports.FiscalEventResult{}, err
		}
		if previous != nil {
			return *previous, nil
		}
	}
	return service.RegisterSignificantEvent(ctx, request)
}

func (uc *SiatUsecase) persistSignificantEventReceipt(registration significantEventContext, request ports.FiscalEvent, result ports.FiscalEventResult) {
	if uc.contingencyRepo == nil || !result.Transaccion || result.CodigoRecepcion == "" {
		return
	}
	event := registration.pending
	if event == nil {
		event = &domain.ContingencyEvent{PointOfSaleID: registration.pos.ID}
	}
	event.Reason = motivoEventoAReason(request.CodigoMotivoEvento)
	event.Description = &request.Descripcion
	event.StartDate = request.FechaHoraInicioEvento
	event.EndDate = &request.FechaHoraFinEvento
	event.SiatEventCode = &result.CodigoRecepcion
	event.IsSynced = true
	persist := uc.contingencyRepo.Create
	if registration.pending != nil {
		persist = uc.contingencyRepo.Update
	}
	if err := persist(event); err != nil {
		// Preserve a confirmed upstream response even if local persistence fails;
		// the receipt in this log is needed to reconcile the same event later.
		slog.Error("no se pudo persistir evento de contingencia", "siat_code", result.CodigoRecepcion, "pos_id", registration.pos.ID, "error", err)
	}
}

func motivoEventoAReason(motivo int) string {
	switch motivo {
	case 1:
		return "FALLA_CONEXION_INTERNET"
	case 2:
		return "FALLA_SERVIDOR_SIN"
	default:
		return "OTRO"
	}
}
