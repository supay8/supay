package usecase

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

type significantEventContext struct {
	company *domain.Company
	pos     *domain.PointOfSale
	current *domain.Cufd
	pending *domain.ContingencyEvent
}

func (uc *SiatUsecase) loadSignificantEventContext(companyID, posID string) (significantEventContext, error) {
	company, pos, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return significantEventContext{}, err
	}
	if pos.Cuis == nil || *pos.Cuis == "" {
		return significantEventContext{}, domain.NewConflictError("El punto de venta no tiene CUIS activo")
	}
	current, err := uc.cufdRepo.GetActiveByPos(pos.ID)
	if err != nil {
		return significantEventContext{}, domain.NewConflictError("El punto de venta no tiene CUFD vigente")
	}
	registration := significantEventContext{company: company, pos: pos, current: current}
	if uc.contingencyRepo == nil {
		return registration, nil
	}
	latest, err := uc.contingencyRepo.GetLatestByPointOfSale(pos.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return significantEventContext{}, err
	}
	if latest != nil && !latest.IsSynced {
		registration.pending = latest
	}
	return registration, nil
}

func (uc *SiatUsecase) buildSignificantEventRequest(body EventoSignificativoInput, registration significantEventContext, now time.Time) (ports.FiscalEvent, error) {
	code := significantEventReason(body.CodigoMotivoEvento, registration.pending)
	description := strings.TrimSpace(body.Descripcion)
	if description == "" {
		description = "Corte del servicio de internet"
		if code == 2 {
			description = "Inaccesibilidad al servicio web del SIN"
		}
	}
	historicalCUFD, err := uc.significantEventCUFD(body.CufdEvento, registration)
	if err != nil {
		return ports.FiscalEvent{}, err
	}
	start, end, err := resolveSignificantEventDates(body, registration.pending, registration.current, now)
	if err != nil {
		return ports.FiscalEvent{}, err
	}
	return ports.FiscalEvent{
		CodigoAmbiente:        registration.company.Ambiente.CodigoAmbiente(),
		Nit:                   registration.company.Nit,
		CodigoSucursal:        registration.pos.CodigoSucursal,
		CodigoPuntoVenta:      resolveCodigoPuntoVenta(registration.pos),
		Cuis:                  *registration.pos.Cuis,
		Cufd:                  registration.current.Cufd,
		CufdEvento:            historicalCUFD,
		CodigoMotivoEvento:    code,
		Descripcion:           description,
		FechaHoraInicioEvento: start,
		FechaHoraFinEvento:    end,
	}, nil
}

func significantEventReason(requested int, pending *domain.ContingencyEvent) int {
	if requested > 0 {
		return requested
	}
	if pending != nil && pending.Reason == "FALLA_SERVIDOR_SIN" {
		return 2
	}
	return fiscal.MotivoCorteInternet
}

func (uc *SiatUsecase) significantEventCUFD(requested string, registration significantEventContext) (string, error) {
	if value := strings.TrimSpace(requested); value != "" {
		return value, nil
	}
	if registration.pending == nil || registration.pending.CufdID == nil {
		return registration.current.Cufd, nil
	}
	historical, err := historicalContingencyCufd(uc.cufdRepo, registration.pending)
	if err != nil {
		return "", err
	}
	return historical.Cufd, nil
}

// Explicit intervals are parsed, never corrected or compared with invoice dates.
// Only an omitted interval receives the existing automatic defaults.
func resolveSignificantEventDates(body EventoSignificativoInput, pending *domain.ContingencyEvent, current *domain.Cufd, now time.Time) (time.Time, time.Time, error) {
	startText := strings.TrimSpace(body.FechaHoraInicioEvento)
	endText := strings.TrimSpace(body.FechaHoraFinEvento)
	if startText == "" && endText == "" {
		start, end := defaultSignificantEventDates(pending, current, now)
		return start, end, nil
	}
	if startText == "" {
		return time.Time{}, time.Time{}, domain.NewBadRequestError("fechaHoraInicioEvento es obligatoria si se envía fechaHoraFinEvento")
	}
	if endText == "" {
		return time.Time{}, time.Time{}, domain.NewBadRequestError("fechaHoraFinEvento es obligatoria si se envía fechaHoraInicioEvento")
	}
	start, err := ParseFechaSiat(startText)
	if err != nil {
		return time.Time{}, time.Time{}, domain.NewBadRequestError("fechaHoraInicioEvento inválida (use YYYY-MM-DDTHH:mm:ss.SSS)")
	}
	end, err := ParseFechaSiat(endText)
	if err != nil {
		return time.Time{}, time.Time{}, domain.NewBadRequestError("fechaHoraFinEvento inválida (use YYYY-MM-DDTHH:mm:ss.SSS)")
	}
	return start, end, nil
}

func defaultSignificantEventDates(pending *domain.ContingencyEvent, current *domain.Cufd, now time.Time) (time.Time, time.Time) {
	var start, end time.Time
	if pending != nil {
		start, end = pending.StartDate, now.In(fiscal.LaPaz)
		if pending.EndDate != nil {
			end = *pending.EndDate
		}
		if !end.After(start) {
			end = start.Add(time.Second)
		}
		if !fiscal.DebeUsarVentanaHolgada(start, end, nil, nil) {
			return start, end
		}
	}
	return legacySignificantEventWindow(current, now, start, end)
}

// Preserve the legacy no-dates default without applying it to explicit inputs.
func legacySignificantEventWindow(current *domain.Cufd, now, previousStart, previousEnd time.Time) (time.Time, time.Time) {
	start, end := fiscal.VentanaContingenciaHolgada(now)
	if !current.ValidTo.IsZero() && end.After(current.ValidTo) {
		end = current.ValidTo
		start = end.Add(-2 * time.Hour)
	}
	if !current.ValidFrom.IsZero() && start.Before(current.ValidFrom) {
		start = current.ValidFrom
	}
	slog.Warn("contingencia: ventana holgada aplicada para evitar error 1040",
		"prev_inicio", previousStart, "prev_fin", previousEnd,
		"nuevo_inicio", start.In(fiscal.LaPaz).Format(time.RFC3339),
		"nuevo_fin", end.In(fiscal.LaPaz).Format(time.RFC3339),
		"duracion", end.Sub(start).String(),
	)
	return start, end
}
