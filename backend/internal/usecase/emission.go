package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

// EmissionRejectedError indica que el SIAT respondió y rechazó la factura
// (Transaccion=false). La factura queda persistida como REJECTED.
type EmissionRejectedError struct {
	CodigoEstado    int
	CodigoRecepcion string
	Mensajes        []ports.FiscalMessage
}

// EmissionInProgressError maps concurrent emission attempts to HTTP 409.
type EmissionInProgressError struct{}

func (e *EmissionInProgressError) Error() string { return "la factura ya está en proceso de emisión" }

func (e *EmissionRejectedError) Error() string {
	var parts []string
	for _, m := range e.Mensajes {
		parts = append(parts, fmt.Sprintf("[%d] %s", m.Codigo, m.Descripcion))
	}
	if len(parts) == 0 {
		return "la factura fue rechazada por el SIAT"
	}
	return "la factura fue rechazada por el SIAT: " + strings.Join(parts, "; ")
}

func (e *EmissionInProgressError) Unwrap() error { return domain.NewConflictError(e.Error()) }

// Emit runs the complete emission inside the request. A normal POS sale must
// receive the SIAT result (or its offline contingency document) immediately;
// it must not wait for an internal retry queue.
func (uc *InvoiceUsecase) Emit(ctx context.Context, id string) (*domain.Invoice, error) {
	tenantID, ok := fiscal.CompanyIDFromContext(ctx)
	if !ok {
		return nil, domain.ErrMissingCompanyID
	}
	return uc.ProcessEmission(ctx, tenantID, id)
}

// ProcessEmission emite al SIAT una factura en estado PENDING usando el SDK go-siat.
// El flujo cubre los prerrequisitos (CUIS/CUFD vigentes, sucursal/PV, cliente e
// ítems mapeados a catálogos SIN), la construcción con builders del SDK, la
// firma digital automática (modalidad electrónica) y la persistencia del
// resultado (CUF, XML, hash, código de recepción y estado).
func (uc *InvoiceUsecase) ProcessEmission(ctx context.Context, tenantID, id string) (*domain.Invoice, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, domain.ErrMissingCompanyID
	}
	inv, err := uc.invoiceRepo.GetByID(tenantID, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewNotFoundError("factura no encontrada")
		}
		return nil, err
	}
	snapshot := *inv
	inv = &snapshot
	if inv.CodigoDocumentoSector == 30 {
		return nil, domain.NewBadRequestError("el sector 30 requiere emisión masiva; use /v1/siat/bulk/{posId}")
	}
	if inv.Status != domain.InvoicePending {
		if inv.Status == domain.InvoiceSending {
			return nil, &EmissionInProgressError{}
		}
		return nil, domain.NewConflictError("solo se pueden emitir facturas en estado PENDING")
	}

	// La factura permanece PENDING mientras obtiene credenciales para no ocupar
	// SENDING con un documento que todavia no tiene CUIS/CUFD utilizable.
	if err := uc.validateEmissionPayload(inv); err != nil {
		return nil, err
	}
	active, err := uc.activeContingency(ctx, inv.PointOfSaleId)
	if err != nil {
		return nil, err
	}
	// fresh: no existe un intento online previo cuyo CUF pudiera estar en el SIN.
	fresh := inv.Archivo == ""
	// degraded: el SIN está caído o lento para esta empresa. La venta no lo
	// espera: sale en contingencia con las credenciales locales vigentes.
	degraded := false
	if active == nil && fresh && uc.contingencyRepo != nil {
		if down, reason := uc.siatHealth.Degraded(tenantID); down {
			if err := uc.useLocalContingencyCredentials(inv); err == nil {
				degraded = true
				slog.Info("emisión: SIN degradado, venta directa a contingencia", "invoice_id", inv.ID, "reason", reason)
			} else {
				slog.Warn("emisión: SIN degradado sin credenciales locales; se intenta el SIN", "invoice_id", inv.ID, "error", err)
			}
		}
	}
	if active != nil && fresh {
		if inv.PointOfSale.Cuis == nil || (inv.PointOfSale.CuisExpiresAt != nil && !inv.PointOfSale.CuisExpiresAt.After(time.Now())) {
			return nil, domain.NewConflictError("el punto de venta no conserva un CUIS utilizable para contingencia")
		}
		if active.CufdID == nil {
			return nil, domain.NewConflictError("la contingencia no conserva su CUFD original")
		}
		cufd, err := historicalContingencyCufd(uc.cufdRepo, active)
		if err != nil {
			return nil, err
		}
		if !contingencyCufdUsable(cufd, active, inv.IssueDate) {
			return nil, domain.NewConflictError("el CUFD de contingencia está fuera del periodo autorizado; requiere atención")
		}
		inv.CufdId, inv.CufdRecord = cufd.ID, *cufd
		inv.ContingencyEventId = &active.ID
		inv.EmissionType = "OFFLINE"
	} else if fresh && !degraded {
		// La preparación (CUIS/CUFD/catálogos) puede necesitar al SIN. Está
		// acotada por el mismo presupuesto que la emisión: si el SIN no
		// contesta, la venta sigue en contingencia en vez de fallar.
		if err := uc.prepareOnlineEmission(ctx, tenantID, inv); err != nil {
			if !isSIATOutage(err) || uc.contingencyRepo == nil {
				return nil, err
			}
			if localErr := uc.useLocalContingencyCredentials(inv); localErr != nil {
				slog.Error("emisión: SIN no disponible y sin credenciales locales para contingencia", "invoice_id", inv.ID, "siat_error", err, "local_error", localErr)
				return nil, fmt.Errorf("%w: %v", ErrSiatNoDisponible, localErr)
			}
			uc.siatHealth.Fail(tenantID, "preparación fiscal: "+err.Error())
			slog.Warn("emisión: SIN no disponible durante la preparación; venta en contingencia", "invoice_id", inv.ID, "error", err)
			degraded = true
		}
	}
	offline := fresh && (active != nil || degraded)
	// Claim atómico PENDING->SENDING: evita emisiones duplicadas concurrentes.
	var claimed bool
	if active != nil && fresh {
		if store, ok := uc.invoiceRepo.(ports.ContingencyClaimStore); ok {
			claimed, err = store.ClaimContingencyEmission(ctx, inv, active.ID)
		} else {
			event := invoiceTransitionEvent(inv, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, map[string]any{"source": "OfflineEmission"})
			claimed, err = uc.invoiceRepo.TransitionStatus(tenantID, id, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, map[string]any{"contingency_event_id": active.ID, "cufd_id": inv.CufdId}, event)
		}
	} else {
		claimed, err = uc.invoiceRepo.ClaimForEmission(tenantID, id)
	}
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, &EmissionInProgressError{}
	}

	// Los errores que no son de conectividad revierten a PENDING. Un timeout o
	// una caida de red se resuelve mediante la contingencia oficial mas abajo.
	rollback := func() {
		event := invoiceTransitionEvent(inv, domain.InvoiceSending, domain.InvoicePending, domain.TransitionTransportFailure, map[string]any{"source": "Emit"})
		if _, err := uc.invoiceRepo.TransitionStatus(tenantID, inv.ID, domain.InvoiceSending, domain.InvoicePending, domain.TransitionTransportFailure, nil, event); err != nil {
			slog.Error("emisión: no se pudo revertir la factura a PENDING",
				"invoice_id", inv.ID, "error", err)
		}
		inv.Status = domain.InvoicePending
	}

	var req *ports.FiscalDocument
	if offline {
		// Existing fiscal context only; the offline builder cannot renew credentials.
		req, err = uc.buildOfflineSolicitudFactura(inv)
	} else {
		buildCtx, cancel := uc.withEmissionTimeout(ctx)
		req, err = uc.buildSolicitudFactura(buildCtx, inv)
		cancel()
		if err != nil && fresh && isSIATOutage(err) && uc.contingencyRepo != nil && uc.useLocalContingencyCredentials(inv) == nil {
			uc.siatHealth.Fail(tenantID, "credenciales: "+err.Error())
			offline = true
			req, err = uc.buildOfflineSolicitudFactura(inv)
		}
	}
	if err != nil {
		rollback()
		return nil, err
	}
	svc, err := uc.resolveEmissionService(ctx, inv.CompanyId)
	if err != nil {
		rollback()
		return nil, err
	}
	if offline {
		out, err := uc.processOfflineContingency(ctx, inv, svc, *req)
		if err != nil {
			rollback()
		}
		return out, err
	}
	dispatchCtx, cancelDispatch := uc.withEmissionTimeout(ctx)
	done := uc.siatHealth.Begin(tenantID)
	result, err := uc.dispatchInvoiceEmission(dispatchCtx, inv, svc, *req)
	done()
	cancelDispatch()
	if err != nil {
		if isSIATOutage(err) {
			uc.siatHealth.Fail(tenantID, "emisión: "+err.Error())
		}
		var dispatched *emissionDispatchError
		if errors.As(err, &dispatched) {
			if fresh && requestNeverSent(err) {
				out, archived, contingencyErr := uc.offlineAfterUnsentAttempt(ctx, inv, svc, *req)
				if contingencyErr == nil {
					return out, nil
				}
				slog.Error("emisión: no se pudo pasar a contingencia un intento no enviado",
					"invoice_id", inv.ID, "siat_error", err, "contingency_error", contingencyErr)
				if archived {
					rollback()
					return nil, fmt.Errorf("activar contingencia: %w", contingencyErr)
				}
			}
			return uc.preserveUncertainEmission(ctx, inv, err)
		}
		if isSIATConnectivityError(err) {
			out, contingencyErr := uc.processOfflineContingency(ctx, inv, svc, *req)
			if contingencyErr == nil {
				return out, nil
			}
			slog.Error("emisión: no se pudo activar contingencia offline",
				"invoice_id", inv.ID, "siat_error", err, "contingency_error", contingencyErr)
		}
		rollback()
		return nil, fmt.Errorf("error de emisión: %w", err)
	}
	if isSIATUnavailableResponse(result.CodigoEstado, result.Mensajes) {
		uc.siatHealth.Fail(tenantID, fmt.Sprintf("SIN no disponible: código %d", result.CodigoEstado))
	} else {
		uc.siatHealth.Succeed(tenantID)
	}
	if !result.Transaccion {
		unavailable := isSIATUnavailableResponse(result.CodigoEstado, result.Mensajes)
		duplicate := result.CodigoEstado == 952 || result.CodigoEstado == 1000
		for _, m := range result.Mensajes {
			duplicate = duplicate || m.Codigo == 952 || m.Codigo == 1000
		}
		if unavailable {
			if inv.Archivo != "" {
				return uc.preserveUncertainEmission(ctx, inv, errors.New("HTTP 503: SIAT no disponible"))
			}
			out, contingencyErr := uc.processOfflineContingency(ctx, inv, svc, *req)
			if contingencyErr == nil {
				return out, nil
			}
			rollback()
			return nil, fmt.Errorf("%w: activar contingencia: %v", ErrSiatNoDisponible, contingencyErr)
		}
		if inv.Archivo != "" && duplicate {
			return uc.preserveUncertainEmission(ctx, inv, errors.New("respuesta SIAT pendiente de conciliación"))
		}
	}
	applyEmissionArtifacts(inv, result)
	if result.CodigoRecepcion != "" {
		inv.SiatReceptionCode = &result.CodigoRecepcion
	}
	if msgs, err := marshalMensajes(result.Mensajes); err == nil {
		inv.SiatMensajes = &msgs
	}
	if err := uc.persistSignedXML(ctx, inv); err != nil {
		slog.Error("signed XML object persistence failed; invoice remains SENDING for retry", "invoice_id", inv.ID, "error", err)
		return nil, fmt.Errorf("signed XML persistence: %w", err)
	}
	status, transitionReason := emissionOutcome(result)
	inv.Status = status

	if err := uc.persistResultadoConReintentos(inv, result, transitionReason); err != nil {
		return nil, err
	}
	if !result.Transaccion {
		logSIATRejection(inv.CodigoDocumentoSector, result.CodigoEstado, result.Mensajes)
		return nil, &EmissionRejectedError{
			CodigoEstado:    result.CodigoEstado,
			CodigoRecepcion: result.CodigoRecepcion,
			Mensajes:        result.Mensajes,
		}
	}

	// El PDF forma parte del resultado sincrono que consume el POS.
	if uc.pdfService != nil && result.Transaccion {
		if strict, ok := uc.pdfService.(ports.StrictPdfGenerator); ok {
			if err := strict.GenerateAndPersistStrict(ctx, inv.ID); err != nil {
				slog.Error("PDF persistence failed after SIAT acceptance; reconcile", "invoice_id", inv.ID, "error", err)
				return nil, err
			}
		} else {
			uc.pdfService.GenerateAndPersist(ctx, inv.ID)
		}
	}
	if uc.emailDispatcher != nil {
		if err := uc.emailDispatcher.DispatchOnce(ctx); err != nil {
			slog.Warn("email de factura quedó pendiente de republicación", "invoice_id", inv.ID, "error", err)
		}
	}

	return inv, nil
}

var _ ports.InvoiceEmitter = (*InvoiceUsecase)(nil)
var _ ports.InvoiceEmissionProcessor = (*InvoiceUsecase)(nil)

// prepareOnlineEmission deja CUIS, CUFD y catálogos listos para emitir en
// línea, dentro del presupuesto de espera de la emisión.
func (uc *InvoiceUsecase) prepareOnlineEmission(ctx context.Context, tenantID string, inv *domain.Invoice) error {
	prepCtx, cancel := uc.withEmissionTimeout(ctx)
	defer cancel()
	done := uc.siatHealth.Begin(tenantID)
	defer done()
	if uc.fiscalReadiness != nil {
		if err := uc.fiscalReadiness.EnsureReady(prepCtx, tenantID, inv.PointOfSaleId); err != nil {
			return err
		}
	}
	return uc.prepareCredentialsForEmission(prepCtx, inv)
}

func (uc *InvoiceUsecase) withEmissionTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if uc.emissionTimeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, uc.emissionTimeout)
}
