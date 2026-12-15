package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

var siatHTTPUnavailable = regexp.MustCompile(`(?i)(?:http(?: status)?(?: code)?|status(?: code)?)\s*[:=]?\s*(?:500|502|503|504)\b`)

func isSIATConnectivityError(err error) bool {
	var preparation *emissionPreparationError
	if err == nil || errors.Is(err, context.Canceled) || errors.As(err, &preparation) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var networkErr net.Error
	if errors.As(err, &networkErr) {
		return true
	}
	// Algunos clientes SOAP pierden el tipo concreto al envolver el error de
	// transporte. Se limita el fallback a mensajes inequívocos de conectividad.
	message := strings.ToLower(err.Error())
	if siatHTTPUnavailable.MatchString(message) {
		return true
	}
	for _, marker := range []string{
		"connection refused", "connection reset", "network is unreachable",
		"no such host", "i/o timeout", "tls handshake timeout", "java.lang.nullpointerexception", "service unavailable",
	} {
		if strings.Contains(message, marker) {
			return true
		}
	}
	return false
}

// isSIATOutage reconoce una falla del SIN (red, timeout o código de
// indisponibilidad) frente a un rechazo fiscal real, que nunca abre contingencia.
func isSIATOutage(err error) bool {
	if isSIATConnectivityError(err) {
		return true
	}
	var rejection *domain.SiatRejectionError
	if errors.As(err, &rejection) {
		messages := make([]ports.FiscalMessage, 0, len(rejection.Messages))
		for _, m := range rejection.Messages {
			messages = append(messages, ports.FiscalMessage{Codigo: m.Code, Descripcion: m.Message})
		}
		return isSIATUnavailableResponse(0, messages)
	}
	return false
}

// requestNeverSent prueba que la solicitud no salió de este servidor: la
// conexión con el SIN no llegó a establecerse (DNS, conexión rechazada, red
// inalcanzable). Un timeout o un corte a mitad de la respuesta NO lo prueban.
func requestNeverSent(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) && opErr.Op == "dial"
}

func (uc *InvoiceUsecase) processOfflineContingency(
	ctx context.Context,
	inv *domain.Invoice,
	svc ports.FiscalSingle,
	req ports.FiscalDocument,
) (*domain.Invoice, error) {
	return uc.prepareOfflineForEvent(ctx, inv, svc, req, nil)
}

func (uc *InvoiceUsecase) prepareOfflineForEvent(ctx context.Context, inv *domain.Invoice, svc ports.FiscalSingle, req ports.FiscalDocument, declared *domain.ContingencyEvent) (*domain.Invoice, error) {
	preparer, ok := svc.(ports.OfflineFiscalService)
	if !ok {
		return nil, errors.New("el adaptador SIAT no soporta generación offline")
	}
	if uc.contingencyRepo == nil {
		return nil, errors.New("repositorio de contingencias no configurado")
	}

	if inv.Archivo != "" {
		return nil, errors.New("la preparación online requiere verificar su CUF antes de generar otra identidad fiscal")
	}

	// El contexto HTTP puede haber vencido precisamente por el timeout del
	// SIAT. La construccion, firma y persistencia offline son operaciones locales.
	offlineCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	result, err := preparer.PrepareOffline(offlineCtx, req)
	if err != nil {
		return nil, fmt.Errorf("generar factura offline: %w", err)
	}

	event := declared
	if event == nil {
		event, err = uc.openConnectivityContingency(inv)
		if err != nil {
			return nil, fmt.Errorf("registrar contingencia local: %w", err)
		}
	}

	if strings.TrimSpace(result.Cuf) != "" {
		inv.Cuf = &result.Cuf
	}
	if result.Xml != "" {
		inv.Xml = &result.Xml
	}
	if result.XmlHash != "" {
		inv.XmlHash = &result.XmlHash
	}
	inv.Archivo = result.Archivo
	inv.HashArchivo = result.XmlHash
	inv.ContingencyEventId = &event.ID
	inv.EmissionType = "OFFLINE"
	inv.Status = domain.InvoiceOffline
	if err := uc.persistSignedXML(offlineCtx, inv); err != nil {
		slog.Error("offline signed XML object persistence failed; invoice remains SENDING for retry", "invoice_id", inv.ID, "error", err)
		return nil, fmt.Errorf("persistir XML offline firmado: %w", err)
	}

	fields := map[string]any{
		"cuf": inv.Cuf, "xml_hash": inv.XmlHash,
		"archivo": inv.Archivo, "hash_archivo": inv.HashArchivo,
		"cufd_id": inv.CufdId, "contingency_event_id": event.ID,
		"emission_type": inv.EmissionType,
	}
	trigger := "SIAT_CONNECTIVITY_FAILURE"
	if declared != nil {
		trigger = "MANUAL_OFFLINE"
	}
	transitionEvent := invoiceTransitionEvent(inv, domain.InvoiceSending, domain.InvoiceOffline, domain.TransitionContingency, map[string]any{
		"source": "Emit", "contingency_event_id": event.ID, "trigger": trigger,
	})
	claimed, err := uc.invoiceRepo.TransitionStatus(
		inv.CompanyId, inv.ID, domain.InvoiceSending, domain.InvoiceOffline,
		domain.TransitionContingency, fields, transitionEvent,
	)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.NewConflictError("la factura cambió de estado mientras se activaba la contingencia")
	}
	if uc.pdfService != nil {
		if strict, ok := uc.pdfService.(ports.StrictPdfGenerator); ok {
			if err := strict.GenerateAndPersistStrict(offlineCtx, inv.ID); err != nil {
				return nil, err
			}
		} else {
			uc.pdfService.GenerateAndPersist(offlineCtx, inv.ID)
		}
	}
	return inv, nil
}

// offlineAfterUnsentAttempt re-firma offline una venta cuyo intento online
// nunca llegó al SIN. El intento queda archivado (no se borra) y el cliente
// recibe desde ya el CUF definitivo de contingencia.
func (uc *InvoiceUsecase) offlineAfterUnsentAttempt(ctx context.Context, inv *domain.Invoice, svc ports.FiscalSingle, req ports.FiscalDocument) (*domain.Invoice, bool, error) {
	archiver, ok := uc.invoiceRepo.(ports.UnsentAttemptArchiver)
	if !ok || uc.contingencyRepo == nil {
		return nil, false, errors.New("contingencia para intentos no enviados no configurada")
	}
	localCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := archiver.ArchiveUnsentAttempt(localCtx, inv); err != nil {
		return nil, false, fmt.Errorf("archivar intento online no enviado: %w", err)
	}
	inv.Cuf, inv.Xml, inv.XmlHash = nil, nil, nil
	inv.Archivo, inv.HashArchivo = "", ""
	req.XML, req.Cuf, req.Archivo, req.HashArchivo = "", "", "", ""
	out, err := uc.processOfflineContingency(ctx, inv, svc, req)
	return out, true, err
}

// useLocalContingencyCredentials prepara una venta en contingencia sin tocar
// el SIN: exige el CUIS y el CUFD que el punto de venta ya tiene vigentes.
func (uc *InvoiceUsecase) useLocalContingencyCredentials(inv *domain.Invoice) error {
	pos := inv.PointOfSale
	now := time.Now()
	if pos.Cuis == nil || strings.TrimSpace(*pos.Cuis) == "" || (pos.CuisExpiresAt != nil && !pos.CuisExpiresAt.After(now)) {
		return domain.NewConflictError("el SIN no está disponible y el punto de venta no conserva un CUIS vigente para contingencia")
	}
	if uc.cufdRepo == nil {
		return errors.New("repositorio de CUFD no configurado")
	}
	cufd, err := uc.cufdRepo.GetActiveByPos(inv.PointOfSaleId)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	at := inv.IssueDate
	if at.IsZero() {
		at = now
	}
	if cufd == nil || cufd.ID == "" || cufd.Cufd == "" || cufd.ControlCode == "" || !cufdMatchesCuis(cufd, &pos) || at.Before(cufd.ValidFrom) || !at.Before(cufd.ValidTo) {
		return domain.NewConflictError("el SIN no está disponible y el punto de venta no tiene un CUFD vigente para contingencia")
	}
	inv.CufdId, inv.CufdRecord = cufd.ID, *cufd
	return nil
}

func (uc *InvoiceUsecase) openConnectivityContingency(inv *domain.Invoice) (*domain.ContingencyEvent, error) {
	latest, err := uc.contingencyRepo.GetLatestByPointOfSale(inv.PointOfSaleId)
	if err == nil && latest != nil && !latest.IsSynced && latest.EndDate == nil {
		return latest, nil
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	description := "Caída de red detectada durante la emisión; pendiente de registro ante el SIAT"
	start := inv.IssueDate
	if start.IsZero() {
		start = time.Now().In(fiscal.LaPaz)
	}
	event := &domain.ContingencyEvent{
		PointOfSaleID: inv.PointOfSaleId,
		Reason:        "FALLA_SERVIDOR_SIN",
		CufdID:        &inv.CufdId,
		Description:   &description,
		StartDate:     start,
		IsSynced:      false,
	}
	if err := uc.contingencyRepo.Create(event); err != nil {
		return nil, err
	}
	return event, nil
}

func (uc *InvoiceUsecase) activeContingency(ctx context.Context, posID string) (*domain.ContingencyEvent, error) {
	if uc.contingencyRepo == nil {
		return nil, nil
	}
	var e *domain.ContingencyEvent
	var err error
	if reader, ok := uc.contingencyRepo.(ports.ActiveContingencyReader); ok {
		e, err = reader.GetActiveByPointOfSale(ctx, posID)
	} else {
		e, err = uc.contingencyRepo.GetLatestByPointOfSale(posID)
	}
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if e == nil || e.IsSynced || e.EndDate != nil {
		return nil, nil
	}
	return e, nil
}

func (uc *InvoiceUsecase) preserveUncertainEmission(ctx context.Context, inv *domain.Invoice, cause error) (*domain.Invoice, error) {
	localCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if isSIATConnectivityError(cause) && uc.contingencyRepo != nil {
		e, err := uc.openConnectivityContingency(inv)
		if err != nil {
			return nil, err
		}
		inv.ContingencyEventId = &e.ID
	}
	msg, _ := marshalMensajes([]ports.FiscalMessage{{Codigo: 0, Descripcion: "Respuesta del SIAT no confirmada. Se verificará automáticamente el CUF original; no vuelva a emitir esta venta."}})
	inv.SiatMensajes = &msg
	inv.Status = domain.InvoiceSending
	store, ok := uc.invoiceRepo.(ports.EmissionPreparationStore)
	if !ok {
		return nil, errors.New("persistencia de emisión incierta no configurada")
	}
	if err := store.StorePreparedEmission(localCtx, inv); err != nil {
		return nil, err
	}
	// The signed XML already exists. Its graphical representation is available
	// even while SIAT confirmation is pending, without sending acceptance email.
	if uc.pdfService != nil {
		if strict, ok := uc.pdfService.(ports.StrictPdfGenerator); ok {
			if err := strict.GenerateAndPersistStrict(localCtx, inv.ID); err != nil {
				return inv, fmt.Errorf("persistir PDF pendiente de confirmación: %w", err)
			}
		} else {
			uc.pdfService.GenerateAndPersist(localCtx, inv.ID)
		}
	}
	return inv, nil
}

func isSIATUnavailableCode(code int) bool {
	switch code {
	case 967, 991, 992, 995, 999:
		return true
	default:
		return false
	}
}

// SIAT también devuelve fallas de infraestructura como respuestas SOAP válidas
// con código -1. No son observaciones fiscales de la factura.
func isSIATUnavailableResponse(code int, mensajes []ports.FiscalMessage) bool {
	if isSIATUnavailableCode(code) {
		return true
	}
	for _, m := range mensajes {
		if isSIATUnavailableCode(m.Codigo) || isSIATConnectivityError(errors.New(m.Descripcion)) {
			return true
		}
		// Solo se inspeccionan mensajes recibidos del SIAT: una falla de la
		// base de datos local nunca debe activar contingencia fiscal.
		message := strings.ToLower(m.Descripcion)
		for _, marker := range []string{
			"could not acquire a connection from datasource",
			"cannot create poolableconnectionfactory",
			"unable to acquire jdbc connection",
		} {
			if strings.Contains(message, marker) {
				return true
			}
		}
	}
	return false
}
