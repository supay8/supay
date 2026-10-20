package usecase

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log/slog"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

type EventoSignificativoInput struct {
	CodigoMotivoEvento    int    `json:"codigoMotivoEvento"`
	Descripcion           string `json:"descripcion"`
	CufdEvento            string `json:"cufdEvento"`
	FechaHoraInicioEvento string `json:"fechaHoraInicioEvento"`
	FechaHoraFinEvento    string `json:"fechaHoraFinEvento"`
}

type EventoSignificativoResultado struct {
	Company     *domain.Company          `json:"company"`
	PointOfSale *domain.PointOfSale      `json:"pos"`
	Response    *ports.FiscalEventResult `json:"response"`
}

// RegistrarEventoSignificativo registra una contingencia ante el SIAT
// (registroEventoSignificativo). El CUFD vigente se usa como cufdEvento salvo
// que el input lo sobrescriba (p.ej. el CUFD vencido durante la contingencia).
func (uc *SiatUsecase) RegistrarEventoSignificativo(ctx context.Context, companyID, posID string, body EventoSignificativoInput) (*EventoSignificativoResultado, error) {
	if uc.recoveryRepository == nil {
		return uc.registerSignificantEvent(ctx, companyID, posID, body)
	}
	target := ports.RecoveryTarget{CompanyID: companyID, PointOfSaleID: posID}
	owner := "manual:" + uuid.NewString()
	claimed, _, err := uc.recoveryRepository.Claim(ctx, target, owner, time.Now(), 2*time.Minute)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.NewConflictError("la recuperación de este punto de venta está en curso; espere el próximo intento")
	}
	result, err := uc.registerSignificantEvent(ctx, companyID, posID, body)
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	message := ""
	if err != nil {
		message = err.Error()
	}
	finishErr := uc.recoveryRepository.Finish(finishCtx, target, owner, time.Now().Add(30*time.Second), message)
	return result, errors.Join(err, finishErr)
}
func (uc *SiatUsecase) registerSignificantEvent(ctx context.Context, companyID, posID string, body EventoSignificativoInput) (*EventoSignificativoResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	company, pointOfSale, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}
	if pointOfSale.Cuis == nil || *pointOfSale.Cuis == "" {
		return nil, domain.NewConflictError("El punto de venta no tiene CUIS activo")
	}
	cufd, err := uc.cufdRepo.GetActiveByPos(pointOfSale.ID)
	if err != nil {
		return nil, domain.NewConflictError("El punto de venta no tiene CUFD vigente")
	}

	var pendingLocalEvent *domain.ContingencyEvent
	if uc.contingencyRepo != nil {
		latest, latestErr := uc.contingencyRepo.GetLatestByPointOfSale(pointOfSale.ID)
		if latestErr != nil && !errors.Is(latestErr, domain.ErrNotFound) {
			return nil, latestErr
		}
		if latest != nil && !latest.IsSynced {
			pendingLocalEvent = latest
		}
	}

	codigoMotivo := body.CodigoMotivoEvento
	if codigoMotivo <= 0 {
		codigoMotivo = fiscal.MotivoCorteInternet
		if pendingLocalEvent != nil && pendingLocalEvent.Reason == "FALLA_SERVIDOR_SIN" {
			codigoMotivo = 2
		}
	}
	descripcion := strings.TrimSpace(body.Descripcion)
	if descripcion == "" {
		descripcion = "Corte del servicio de internet"
		if codigoMotivo == 2 {
			descripcion = "Inaccesibilidad al servicio web del SIN"
		}
	}
	cufdEvento := strings.TrimSpace(body.CufdEvento)
	if cufdEvento == "" {
		cufdEvento = cufd.Cufd
		if pendingLocalEvent != nil && pendingLocalEvent.CufdID != nil {
			historical, err := historicalContingencyCufd(uc.cufdRepo, pendingLocalEvent)
			if err != nil {
				return nil, err
			}
			cufdEvento = historical.Cufd
		}
	}

	var inicio, fin time.Time
	var errInicio, errFin error
	inicioStr := strings.TrimSpace(body.FechaHoraInicioEvento)
	finStr := strings.TrimSpace(body.FechaHoraFinEvento)
	ambasVacias := inicioStr == "" && finStr == ""
	algunaVacia := inicioStr == "" || finStr == ""
	if ambasVacias && pendingLocalEvent != nil {
		// Completa el evento abierto automáticamente cuando falló POST /emit.
		// El inicio debe abarcar las facturas offline ya vinculadas al evento.
		inicio = pendingLocalEvent.StartDate
		fin = time.Now().In(fiscal.LaPaz)
		if pendingLocalEvent.EndDate != nil {
			fin = *pendingLocalEvent.EndDate
		}
		if !fin.After(inicio) {
			fin = inicio.Add(time.Second)
		}
	} else if ambasVacias {
		// Caso holgada intencional: cliente no envió fechas -> generar now-10m → now+1h50m
		errInicio = fmt.Errorf("vacía")
		errFin = fmt.Errorf("vacía")
	} else if algunaVacia {
		// Si solo una viene, es error del cliente, no generar holgada silenciosa
		if inicioStr == "" {
			return nil, domain.NewBadRequestError("fechaHoraInicioEvento es obligatoria si se envía fechaHoraFinEvento")
		}
		return nil, domain.NewBadRequestError("fechaHoraFinEvento es obligatoria si se envía fechaHoraInicioEvento")
	} else {
		inicio, errInicio = ParseFechaSiat(inicioStr)
		if errInicio != nil {
			return nil, domain.NewBadRequestError("fechaHoraInicioEvento inválida (use YYYY-MM-DDTHH:mm:ss.SSS)")
		}
		fin, errFin = ParseFechaSiat(finStr)
		if errFin != nil {
			return nil, domain.NewBadRequestError("fechaHoraFinEvento inválida (use YYYY-MM-DDTHH:mm:ss.SSS)")
		}
		if !fin.After(inicio) {
			return nil, domain.NewBadRequestError("fechaHoraFinEvento debe ser posterior a fechaHoraInicioEvento")
		}
	}

	// Solo aplicar ventana holgada si AMBAS estaban vacías (caso anterior)
	if fiscal.DebeUsarVentanaHolgada(inicio, fin, errInicio, errFin) {
		prevInicio, prevFin := inicio, fin
		inicio, fin = fiscal.VentanaContingenciaHolgada(time.Now())
		// Clamp a vigencia CUFD para no exceder límite SIAT
		if !cufd.ValidTo.IsZero() && fin.After(cufd.ValidTo) {
			fin = cufd.ValidTo
			// Mantener duración 2h si es posible recortando inicio
			candidateInicio := fin.Add(-2 * time.Hour)
			if !cufd.ValidFrom.IsZero() && candidateInicio.Before(cufd.ValidFrom) {
				candidateInicio = cufd.ValidFrom
			}
			inicio = candidateInicio
		}
		if !cufd.ValidFrom.IsZero() && inicio.Before(cufd.ValidFrom) {
			inicio = cufd.ValidFrom
		}
		slog.Warn("contingencia: ventana holgada aplicada para evitar error 1040",
			"prev_inicio", prevInicio, "prev_fin", prevFin,
			"nuevo_inicio", inicio.In(fiscal.LaPaz).Format(time.RFC3339),
			"nuevo_fin", fin.In(fiscal.LaPaz).Format(time.RFC3339),
			"duracion", fin.Sub(inicio).String(),
		)
	}

	if pendingLocalEvent != nil {
		if pendingLocalEvent.EndDate != nil &&
			(!inicio.Truncate(time.Millisecond).Equal(pendingLocalEvent.StartDate.Truncate(time.Millisecond)) ||
				!fin.Truncate(time.Millisecond).Equal(pendingLocalEvent.EndDate.Truncate(time.Millisecond))) {
			return nil, domain.NewConflictError("El evento ya fue cerrado para su registro. Conserve su intervalo original para verificar si el SIAT ya lo recibió")
		}
		if reader, ok := uc.contingencyRepo.(ports.ContingencyInvoiceWindowReader); ok {
			window, err := reader.GetInvoiceWindow(companyID, pendingLocalEvent.ID)
			if err != nil {
				return nil, err
			}
			if err := window.Validate(inicio, fin); err != nil {
				return nil, err
			}
		}
	}

	req := ports.FiscalEvent{
		CodigoAmbiente:        company.Ambiente.CodigoAmbiente(),
		CodigoSistema:         "",
		Nit:                   company.Nit,
		CodigoSucursal:        pointOfSale.CodigoSucursal,
		CodigoPuntoVenta:      resolveCodigoPuntoVenta(pointOfSale),
		Cuis:                  *pointOfSale.Cuis,
		Cufd:                  cufd.Cufd,
		CufdEvento:            cufdEvento,
		CodigoMotivoEvento:    codigoMotivo,
		Descripcion:           descripcion,
		FechaHoraInicioEvento: inicio,
		FechaHoraFinEvento:    fin,
	}
	svc, err := uc.resolveService(ctx, company.ID)
	if err != nil {
		return nil, err
	}
	if pendingLocalEvent != nil && pendingLocalEvent.EndDate == nil && uc.recoveryRepository != nil {
		closingEvent := *pendingLocalEvent
		closingEvent.StartDate = inicio
		closed, err := uc.recoveryRepository.CloseEvent(ctx, &closingEvent, fin)
		if err != nil {
			return nil, err
		}
		if !closed {
			return nil, domain.NewConflictError("hay emisiones en curso; espere antes de cerrar el evento")
		}
		pendingLocalEvent.StartDate = closingEvent.StartDate
		pendingLocalEvent.EndDate = closingEvent.EndDate
		inicio = closingEvent.StartDate
		fin = *closingEvent.EndDate
		req.FechaHoraInicioEvento = inicio
		req.FechaHoraFinEvento = fin
	}
	var result ports.FiscalEventResult
	if lookup, ok := svc.(ports.FiscalEventLookup); ok {
		previous, err := lookup.FindSignificantEvent(ctx, req)
		if err != nil {
			return nil, err
		}
		if previous != nil {
			result = *previous
		} else {
			result, err = svc.RegisterSignificantEvent(ctx, req)
		}
	} else {
		result, err = svc.RegisterSignificantEvent(ctx, req)
	}
	if err != nil {
		return nil, err
	}

	// Se persiste el codigoRecepcion en el mismo evento local que agrupa las
	// facturas offline. Si no habia uno abierto, se crea el evento normalmente.
	if uc.contingencyRepo != nil && result.Transaccion && result.CodigoRecepcion != "" {
		ev := pendingLocalEvent
		if ev == nil {
			ev = &domain.ContingencyEvent{PointOfSaleID: pointOfSale.ID}
		}
		ev.Reason = motivoEventoAReason(codigoMotivo)
		ev.Description = &descripcion
		ev.StartDate = inicio
		ev.EndDate = &fin
		ev.SiatEventCode = &result.CodigoRecepcion
		ev.IsSynced = true
		persist := uc.contingencyRepo.Create
		if pendingLocalEvent != nil {
			persist = uc.contingencyRepo.Update
		}
		if err := persist(ev); err != nil {
			// El evento SIAT ya se registró exitosamente; la persistencia local es
			// complementaria. Un error aquí implica que la resolución automática de
			// codigoEvento no funcionará para envíos posteriores de paquetes.
			slog.Error("no se pudo persistir evento de contingencia",
				"siat_code", result.CodigoRecepcion, "pos_id", pointOfSale.ID, "error", err)
		}
	}

	return &EventoSignificativoResultado{Company: company, PointOfSale: pointOfSale, Response: &result}, nil
}

// motivoEventoAReason traduce el codigoMotivoEvento del catálogo del SIAT a la
// razón de contingencia local (razón definida por el dominio).
func motivoEventoAReason(motivo int) string {
	if motivo == 2 {
		return "FALLA_SERVIDOR_SIN"
	}
	if motivo == fiscal.MotivoCorteInternet {
		return "FALLA_CONEXION_INTERNET"
	}
	return "OTRO"
}
