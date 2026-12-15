package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

func TestSignificantEventDateResolutionPreservesExplicitIntervals(t *testing.T) {
	current := &domain.Cufd{ValidFrom: time.Now(), ValidTo: time.Now().Add(time.Hour)}
	for _, dates := range [][2]string{
		{"2020-01-01T00:00:00.123", "2020-01-01T00:00:00.122"},
		{"2020-01-01T00:00:00.123", "2020-01-01T00:00:00.123"},
	} {
		start, end, err := resolveSignificantEventDates(EventoSignificativoInput{FechaHoraInicioEvento: " " + dates[0] + " ", FechaHoraFinEvento: dates[1]}, nil, current, time.Now())
		if err != nil || start.In(fiscal.LaPaz).Format("2006-01-02T15:04:05.000") != dates[0] || end.In(fiscal.LaPaz).Format("2006-01-02T15:04:05.000") != dates[1] {
			t.Fatalf("explicit dates changed: start=%s end=%s err=%v", start, end, err)
		}
	}
}

func TestSignificantEventDateResolutionRequiresBothParseableValues(t *testing.T) {
	for _, tc := range []struct{ start, end, field string }{
		{"", "2026-11-08T16:00:00.000", "fechaHoraInicioEvento"},
		{"2026-11-08T16:00:00.000", "", "fechaHoraFinEvento"},
		{"invalid", "2026-11-08T16:00:00.000", "fechaHoraInicioEvento"},
		{"2026-11-08T16:00:00.000", "invalid", "fechaHoraFinEvento"},
	} {
		_, _, err := resolveSignificantEventDates(EventoSignificativoInput{FechaHoraInicioEvento: tc.start, FechaHoraFinEvento: tc.end}, nil, nil, time.Now())
		var badRequest *domain.BadRequestError
		if !errors.As(err, &badRequest) || !strings.Contains(err.Error(), tc.field) {
			t.Fatalf("date syntax error lost: %v", err)
		}
	}
}

func TestOmittedEventDatesUsePendingWindowOrLegacyDefault(t *testing.T) {
	now := time.Date(2026, 11, 8, 16, 0, 0, 0, fiscal.LaPaz)
	current := &domain.Cufd{ValidFrom: now.Add(-time.Hour), ValidTo: now.Add(time.Hour)}
	pending := &domain.ContingencyEvent{StartDate: now.Add(-time.Minute)}
	start, end, err := resolveSignificantEventDates(EventoSignificativoInput{}, pending, current, now)
	if err != nil || !start.Equal(pending.StartDate) || !end.Equal(now) {
		t.Fatalf("open event default changed: %v %v %v", start, end, err)
	}
	closedEnd := now.Add(-30 * time.Second)
	pending.EndDate = &closedEnd
	start, end, err = resolveSignificantEventDates(EventoSignificativoInput{}, pending, current, now)
	if err != nil || !start.Equal(pending.StartDate) || !end.Equal(closedEnd) {
		t.Fatalf("closed event default changed: %v %v %v", start, end, err)
	}
	start, end, err = resolveSignificantEventDates(EventoSignificativoInput{}, nil, current, now)
	if err != nil || !start.Equal(current.ValidFrom) || !end.Equal(current.ValidTo) {
		t.Fatalf("legacy no-date clamp changed: %v %v %v", start, end, err)
	}
}

func TestSignificantEventRequestDefaultsUseExplicitReasonAndCUFD(t *testing.T) {
	inv := testInvoice()
	registration := significantEventContext{company: &inv.Company, pos: &inv.PointOfSale, current: &inv.CufdRecord,
		pending: &domain.ContingencyEvent{Reason: "FALLA_SERVIDOR_SIN", CufdID: strPtr("historical")}}
	uc := &SiatUsecase{}
	request, err := uc.buildSignificantEventRequest(EventoSignificativoInput{CodigoMotivoEvento: 5, Descripcion: " Prueba software ", CufdEvento: " CUFD¡== ", FechaHoraInicioEvento: "2026-11-08T16:00:00.000", FechaHoraFinEvento: "2026-11-08T16:00:01.000"}, registration, time.Now())
	if err != nil || request.CodigoMotivoEvento != 5 || request.Descripcion != "Prueba software" || request.CufdEvento != "CUFD¡==" || request.Cufd != registration.current.Cufd {
		t.Fatalf("explicit request identity changed: request=%+v err=%v", request, err)
	}
	if significantEventReason(0, registration.pending) != 2 || significantEventReason(0, nil) != 1 {
		t.Fatal("omitted reason defaults changed")
	}
}

type eventRegistrationProbe struct {
	previous               *ports.FiscalEventResult
	lookupErr, registerErr error
	lookups, registrations int
}

func (s *eventRegistrationProbe) FindSignificantEvent(context.Context, ports.FiscalEvent) (*ports.FiscalEventResult, error) {
	s.lookups++
	return s.previous, s.lookupErr
}
func (s *eventRegistrationProbe) RegisterSignificantEvent(context.Context, ports.FiscalEvent) (ports.FiscalEventResult, error) {
	s.registrations++
	return ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "new"}, s.registerErr
}

func TestSignificantEventReconciliationDoesNotDuplicateOrHideUpstreamErrors(t *testing.T) {
	t.Run("known receipt avoids registration", func(t *testing.T) {
		probe := &eventRegistrationProbe{previous: &ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "known"}}
		result, err := findOrRegisterSignificantEvent(context.Background(), probe, ports.FiscalEvent{})
		if err != nil || result.CodigoRecepcion != "known" || probe.registrations != 0 || probe.lookups != 1 {
			t.Fatalf("result=%+v err=%v registrations=%d", result, err, probe.registrations)
		}
	})
	t.Run("lookup error stops registration", func(t *testing.T) {
		upstream := errors.New("lookup unavailable")
		probe := &eventRegistrationProbe{lookupErr: upstream}
		_, err := findOrRegisterSignificantEvent(context.Background(), probe, ports.FiscalEvent{})
		if err != upstream || probe.registrations != 0 {
			t.Fatalf("lookup error changed or caused registration: %v", err)
		}
	})
	t.Run("SIN rejection remains typed", func(t *testing.T) {
		upstream := &domain.SiatRejectionError{Operation: "registro", Messages: []domain.SiatRejectionMessage{{Code: 981, Message: "Rango invalido"}}}
		probe := &eventRegistrationProbe{registerErr: upstream}
		_, err := findOrRegisterSignificantEvent(context.Background(), probe, ports.FiscalEvent{})
		if err != upstream || probe.registrations != 1 {
			t.Fatalf("SIN rejection changed: %v", err)
		}
	})
}
