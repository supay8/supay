package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"log/slog"
	"strings"
	"time"
)

// ContingencyRecoveryService resumes durable progress after restarts. One
// bounded lease per tenant/POS prevents replicas from duplicating recovery.
type ContingencyRecoveryService struct {
	repo        ports.ContingencyRecoveryRepository
	invoices    *InvoiceUsecase
	siat        *SiatUsecase
	credentials ports.CredentialMaintainer
	readiness   interface{ ForgetFailures(string) }
	now         func() time.Time
}

// SetReadiness permite limpiar las fallas de preparación cuando el SIN vuelve.
func (s *ContingencyRecoveryService) SetReadiness(r interface{ ForgetFailures(string) }) {
	s.readiness = r
}

func NewContingencyRecoveryService(repo ports.ContingencyRecoveryRepository, invoices *InvoiceUsecase, siat *SiatUsecase, credentials ports.CredentialMaintainer) *ContingencyRecoveryService {
	siat.recoveryRepository = repo
	return &ContingencyRecoveryService{repo: repo, invoices: invoices, siat: siat, credentials: credentials, now: time.Now}
}
func (s *ContingencyRecoveryService) RunOnce(ctx context.Context) error {
	targets, err := s.repo.ListTargets(ctx, s.now(), 100)
	if err != nil {
		return err
	}
	var result error
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return errors.Join(result, err)
		}
		owner := uuid.NewString()
		claimed, attempts, err := s.repo.Claim(ctx, target, owner, s.now(), 2*time.Minute)
		if err != nil {
			result = errors.Join(result, err)
			continue
		}
		if !claimed {
			continue
		}
		jobCtx, cancel := context.WithTimeout(ctx, time.Minute)
		err = s.recoverPointOfSale(jobCtx, target)
		cancel()
		delay := 30 * time.Second
		message := ""
		if err == nil {
			// El SIN confirmó comunicación y aceptó la regularización: las
			// ventas nuevas de la empresa vuelven a intentar en línea.
			s.invoices.siatHealth.Succeed(target.CompanyID)
			if s.readiness != nil {
				s.readiness.ForgetFailures(target.CompanyID)
			}
		}
		if err != nil {
			message = err.Error()
			delay = recoveryBackoff(attempts)
			result = errors.Join(result, fmt.Errorf("contingencia %s/%s: %w", target.CompanyID, target.PointOfSaleID, err))
		}
		finishCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		finishErr := s.repo.Finish(finishCtx, target, owner, s.now().Add(delay), message)
		finishCancel()
		result = errors.Join(result, finishErr)
	}
	return result
}
func recoveryBackoff(attempt int) time.Duration {
	delay := 30 * time.Second
	for i := 0; i < attempt && delay < 10*time.Minute; i++ {
		delay *= 2
	}
	if delay > 10*time.Minute {
		delay = 10 * time.Minute
	}
	return delay
}
func (s *ContingencyRecoveryService) recoverPointOfSale(ctx context.Context, target ports.RecoveryTarget) error {
	company, pos, err := s.siat.LoadCompanyAndPointOfSale(target.CompanyID, target.PointOfSaleID)
	if err != nil {
		return err
	}
	svc, err := s.siat.resolveService(ctx, target.CompanyID)
	if err != nil {
		return err
	}
	// A synchronization probe alone can succeed while the invoicing service is
	// unavailable. A fresh CUFD and real verification/registration must also pass.
	probe, err := svc.Synchronize(ctx, ports.FiscalSyncRequest{CodigoAmbiente: company.Ambiente.CodigoAmbiente(), Nit: company.Nit}, ports.OpVerificarComunicacion)
	if err != nil {
		return err
	}
	if !probe.Transaccion {
		return errors.New("la comunicación con el SIN no fue confirmada")
	}
	if err := s.credentials.EnsureCuis(ctx, company, pos); err != nil {
		return err
	}
	events, err := s.repo.ListEvents(ctx, target)
	if err != nil {
		return err
	}
	current, err := s.credentials.EnsureCufd(ctx, company, pos)
	if err != nil {
		return err
	}
	for _, e := range events {
		if !e.AwaitingManualRegistration() && !e.IsSynced && (e.CufdID == nil || current.ID == *e.CufdID) {
			_, current, err = s.credentials.RefreshCufd(ctx, company, pos)
			if err != nil {
				return err
			}
			break
		}
	}
	ids, err := s.repo.ListSendingIDs(ctx, target, s.now().Add(-2*time.Minute))
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.reconcileSending(ctx, target, id, current); err != nil {
			return err
		}
	}
	// Reconcile already submitted packages before applying the deadline to new
	// submissions. A lost receipt can be confirmed even after that deadline.
	if err := s.validatePackages(ctx, target, svc, company, pos, current); err != nil {
		return err
	}
	events, err = s.repo.ListEvents(ctx, target)
	if err != nil {
		return err
	}
	for _, e := range events {
		// An explicit offline declaration is not evidence of a SIN outage.
		// Wait for the user's actual reason instead of inventing reason 2.
		if e.AwaitingManualRegistration() {
			continue
		}
		if !e.IsSynced {
			if e.EndDate == nil {
				if err := s.probeOfflineEvent(ctx, target, current, e); err != nil {
					return err
				}
				end := s.now()
				if !end.After(e.StartDate) {
					return fmt.Errorf("el evento %s todavía no tiene un intervalo cerrado", e.ID)
				}
				closed, err := s.repo.CloseEvent(ctx, e, end)
				if err != nil {
					return err
				}
				if !closed {
					return errors.New("hay emisiones en curso; el evento se cerrará en el próximo intento")
				}
			}
			if s.now().After(e.EndDate.Add(48 * time.Hour)) {
				return fmt.Errorf("evento %s superó el plazo de regularización; requiere atención", e.ID)
			}
			if err := s.registerEvent(ctx, svc, company, pos, current, e); err != nil {
				return err
			}
		}
		if e.EndDate == nil {
			return fmt.Errorf("evento %s sin fecha de cierre", e.ID)
		}
		if s.now().After(e.EndDate.Add(48 * time.Hour)) {
			return fmt.Errorf("evento %s superó las 48 horas de regularización; requiere atención", e.ID)
		}
		if _, err := s.siat.sendInvoiceBatchesForEvent(ctx, target.CompanyID, target.PointOfSaleID, nil, domain.PackageTypePaquete, e); err != nil {
			return err
		}
	}
	return s.validatePackages(ctx, target, svc, company, pos, current)
}
func (s *ContingencyRecoveryService) reconcileSending(ctx context.Context, target ports.RecoveryTarget, id string, current *domain.Cufd) error {
	loaded, err := s.invoices.invoiceRepo.GetByID(target.CompanyID, id)
	if err != nil {
		return err
	}
	snapshot := *loaded
	inv := &snapshot
	if inv.Status != domain.InvoiceSending {
		return nil
	}
	if inv.Cuf == nil || inv.Archivo == "" {
		return nil
	}
	// Verify with a current envelope without changing the signed document's CUFD.
	queryInv := *inv
	queryInv.CufdRecord = *current
	req, err := s.invoices.buildSolicitudDocumento(&queryInv)
	if err != nil {
		return err
	}
	req.Cufd = current.Cufd
	svc, err := s.invoices.resolveEmissionService(ctx, target.CompanyID)
	if err != nil {
		return err
	}
	result, err := svc.VerifyStatus(ctx, *req)
	if err != nil {
		return err
	}
	if !siatInvoiceNotRegistered(result) {
		if state, ok := siatEstadoToDomain(result.CodigoEstado); ok && state != domain.InvoiceCancelled && (state != domain.InvoiceRejected || result.CodigoEstado == 902) {
			if !result.Transaccion && state != domain.InvoiceRejected {
				return fmt.Errorf("verificación inconclusa del CUF %s", *inv.Cuf)
			}
			inv.Status = state
			inv.SiatReceptionCode = &result.CodigoRecepcion
			msg, _ := marshalMensajes(result.Mensajes)
			inv.SiatMensajes = &msg
			if err := s.invoices.persistResultadoConReintentos(inv, ports.FiscalResult{Transaccion: result.Transaccion, CodigoEstado: result.CodigoEstado, CodigoRecepcion: result.CodigoRecepcion}, domain.TransitionSIATReconciliation); err != nil {
				return err
			}
			if state == domain.InvoiceAccepted || state == domain.InvoiceObserved {
				return s.invoices.finishFiscalArtifacts(ctx, inv.ID)
			}
			return nil
		}
		// Generic errors and unknown statuses never authorize a replacement CUF.
		return fmt.Errorf("CUF %s pendiente de conciliación: estado %d", *inv.Cuf, result.CodigoEstado)
	}
	e, err := s.invoices.openConnectivityContingency(inv)
	if err != nil {
		return err
	}
	inv.ContingencyEventId = &e.ID
	// Restore the fiscal request frozen before the original network dispatch.
	document, err := fiscalDocumentFromPrepared(inv)
	if err != nil {
		return err
	}
	historical, err := historicalContingencyCufd(s.invoices.cufdRepo, e)
	if err != nil {
		return err
	}
	if !contingencyCufdUsable(historical, e, inv.IssueDate) {
		return errors.New("la factura pendiente está fuera de la vigencia de contingencia; requiere revisión")
	}
	// The uncertain attempt may have used a CUFD rotated concurrently with the
	// outage. Its replacement must use the event's CUFD, not that newer CUFD.
	document.Cufd, document.CodigoControl = historical.Cufd, historical.ControlCode
	if historical.Direccion != "" {
		document.Direccion = historical.Direccion
	}
	inv.CufdId, inv.CufdRecord = historical.ID, *historical
	if err := s.repo.ArchiveNotRegistered(ctx, inv); err != nil {
		return err
	}
	inv.Cuf, inv.Xml, inv.XmlHash = nil, nil, nil
	inv.Archivo, inv.HashArchivo = "", ""
	_, err = s.invoices.processOfflineContingency(ctx, inv, svc, document)
	return err
}
func siatInvoiceNotRegistered(r ports.FiscalDocumentResult) bool {
	if r.CodigoEstado == 924 || r.CodigoEstado == 946 {
		return true
	}
	// Some SOAP endpoints put 924 in mensajesList and leave codigoEstado empty.
	if r.CodigoEstado != 0 {
		return false
	}
	for _, m := range r.Mensajes {
		if m.Codigo == 924 || m.Codigo == 946 {
			return true
		}
	}
	return false
}
func (s *ContingencyRecoveryService) registerEvent(ctx context.Context, svc ports.FiscalOperations, company *domain.Company, pos *domain.PointOfSale, current *domain.Cufd, e *domain.ContingencyEvent) error {
	if e.EndDate == nil {
		return domain.NewConflictError("Cierre el evento antes de registrarlo en el SIAT")
	}
	if reader, ok := s.siat.contingencyRepo.(ports.ContingencyInvoiceWindowReader); ok {
		window, err := reader.GetInvoiceWindow(company.ID, e.ID)
		if err != nil {
			return err
		}
		if err := window.Validate(e.StartDate, *e.EndDate); err != nil {
			return err
		}
	}
	if e.CufdID == nil {
		return fmt.Errorf("evento %s sin CUFD histórico; requiere revisión", e.ID)
	}
	historical, err := historicalContingencyCufd(s.siat.cufdRepo, e)
	if err != nil {
		return err
	}
	if current.ID == historical.ID {
		_, refreshed, err := s.credentials.RefreshCufd(ctx, company, pos)
		if err != nil {
			return err
		}
		*current = *refreshed
	}
	reason := 2
	if e.Reason == "FALLA_CONEXION_INTERNET" {
		reason = 1
	}
	description := "Inaccesibilidad al servicio web del SIN"
	if e.Description != nil {
		description = *e.Description
	}
	req := ports.FiscalEvent{CodigoAmbiente: company.Ambiente.CodigoAmbiente(), Nit: company.Nit, CodigoSucursal: pos.CodigoSucursal, CodigoPuntoVenta: resolveCodigoPuntoVenta(pos), Cuis: *pos.Cuis, Cufd: current.Cufd, CufdEvento: historical.Cufd, CodigoMotivoEvento: reason, Descripcion: description, FechaHoraInicioEvento: e.StartDate, FechaHoraFinEvento: *e.EndDate}
	lookup, ok := svc.(ports.FiscalEventLookup)
	if !ok {
		return errors.New("el adaptador debe permitir consultar eventos para recuperar registros sin duplicarlos")
	}
	existing, err := lookup.FindSignificantEvent(ctx, req)
	if err != nil {
		return err
	}
	var result ports.FiscalEventResult
	if existing != nil {
		result = *existing
	} else {
		result, err = svc.RegisterSignificantEvent(ctx, req)
		if err != nil {
			return err
		}
	}
	if !result.Transaccion || strings.TrimSpace(result.CodigoRecepcion) == "" {
		return fmt.Errorf("registro del evento %s no confirmado", e.ID)
	}
	e.SiatEventCode = &result.CodigoRecepcion
	e.IsSynced = true
	return s.siat.contingencyRepo.Update(e)
}
func (s *ContingencyRecoveryService) validatePackages(ctx context.Context, t ports.RecoveryTarget, svc ports.FiscalOperations, company *domain.Company, pos *domain.PointOfSale, current *domain.Cufd) error {
	batches, err := s.siat.sentPackageRepo.ListByPointOfSale(t.PointOfSaleID)
	if err != nil {
		return err
	}
	for _, pkg := range batches {
		if pkg.CompanyId != t.CompanyID || pkg.Type != domain.PackageTypePaquete || pkg.Status == domain.PackageStatusAccepted || pkg.Status == domain.PackageStatusRejected {
			continue
		}
		if pkg.CodigoRecepcion == "" {
			// Never resend a package with a lost receipt. Reconcile every original CUF.
			allAccepted := true
			for _, id := range pkg.InvoiceIDs {
				inv, err := s.invoices.invoiceRepo.GetByID(t.CompanyID, id)
				if err != nil {
					return err
				}
				if inv.Cuf == nil {
					return fmt.Errorf("factura %s del lote sin CUF", id)
				}
				req := ports.FiscalDocumentQuery{CodigoAmbiente: company.Ambiente.CodigoAmbiente(), Nit: company.Nit, Modalidad: pkg.Modalidad, Cuf: *inv.Cuf, CodigoSucursal: pos.CodigoSucursal, CodigoPuntoVenta: resolveCodigoPuntoVenta(pos), Cuis: *pos.Cuis, Cufd: current.Cufd, CodigoDocumentoSector: pkg.CodigoDocumentoSector, CodigoTipoFactura: pkg.CodigoTipoFactura, Layout: pkg.Layout}
				verifier, err := s.invoices.resolveEmissionService(ctx, t.CompanyID)
				if err != nil {
					return err
				}
				response, err := verifier.VerifyStatus(ctx, req)
				if err != nil {
					return err
				}
				if !response.Transaccion || response.CodigoEstado != 908 {
					allAccepted = false
					break
				}
			}
			if !allAccepted || len(pkg.InvoiceIDs) == 0 {
				return fmt.Errorf("lote %s sin recepción confirmada; se conserva su reserva para conciliar", pkg.ID)
			}
			pkg.Status = domain.PackageStatusAccepted
			now := s.now()
			pkg.ValidatedAt = &now
			accepted := domain.InvoiceAccepted
			repo, err := s.siat.batchRepository()
			if err != nil {
				return err
			}
			if err := repo.UpdateBatch(pkg, &accepted); err != nil {
				return err
			}
			if s.siat.emailDispatcher != nil {
				if err := s.siat.emailDispatcher.DispatchOnce(ctx); err != nil {
					slog.Warn("emails pendientes tras conciliación del lote", "batch_id", pkg.ID, "error", err)
				}
			}
		} else {
			if _, err := s.siat.ValidarPaquete(ctx, t.CompanyID, t.PointOfSaleID, PaqueteValidacionInput{BatchID: pkg.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}
func (uc *InvoiceUsecase) finishFiscalArtifacts(ctx context.Context, id string) error {
	if uc.pdfService != nil {
		if strict, ok := uc.pdfService.(ports.StrictPdfGenerator); ok {
			if err := strict.GenerateAndPersistStrict(ctx, id); err != nil {
				return err
			}
		} else {
			uc.pdfService.GenerateAndPersist(ctx, id)
		}
	}
	if uc.emailDispatcher != nil {
		if err := uc.emailDispatcher.DispatchOnce(ctx); err != nil {
			slog.Warn("email pendiente tras conciliación SIAT", "invoice_id", id, "error", err)
		}
	}
	return nil
}

// SIN allows the CUFD used at entry to remain usable for an outage, with a
// bounded 72-hour validity. It must have been valid when that event started.
func contingencyCufdUsable(c *domain.Cufd, e *domain.ContingencyEvent, at time.Time) bool {
	if c == nil || e == nil || e.CufdID == nil || c.ID != *e.CufdID || c.Cufd == "" || c.ControlCode == "" || at.Before(e.StartDate) {
		return false
	}
	if e.StartDate.Before(c.ValidFrom) || e.StartDate.After(c.ValidTo) {
		return false
	}
	until := c.ValidTo
	if e.Reason == "FALLA_SERVIDOR_SIN" && c.ValidFrom.Add(72*time.Hour).After(until) {
		until = c.ValidFrom.Add(72 * time.Hour)
	}
	return !at.After(until)
}

func fiscalDocumentFromPrepared(inv *domain.Invoice) (ports.FiscalDocument, error) {
	var document ports.FiscalDocument
	if len(inv.FiscalRequest) == 0 {
		return document, errors.New("la emisión incierta no conserva su solicitud fiscal; requiere conciliación asistida")
	}
	if err := json.Unmarshal(inv.FiscalRequest, &document); err != nil {
		return document, err
	}
	if document.NumeroFactura != int64(inv.InvoiceNumber) || document.Cufd != inv.CufdRecord.Cufd || document.Nit != inv.Company.Nit {
		return document, errors.New("la solicitud fiscal original no coincide con la factura")
	}
	return document, nil
}

func historicalContingencyCufd(repo ports.CufdRepository, e *domain.ContingencyEvent) (*domain.Cufd, error) {
	if repo == nil || e.CufdID == nil {
		return nil, errors.New("contingencia sin CUFD histórico")
	}
	c, err := repo.GetByPosAndWindow(e.PointOfSaleID, e.StartDate, e.StartDate)
	if err != nil {
		return nil, err
	}
	if c == nil || c.ID != *e.CufdID {
		return nil, errors.New("el CUFD histórico no coincide con el evento")
	}
	return c, nil
}

func (s *ContingencyRecoveryService) probeOfflineEvent(ctx context.Context, t ports.RecoveryTarget, current *domain.Cufd, e *domain.ContingencyEvent) error {
	repo, err := s.siat.batchRepository()
	if err != nil {
		return err
	}
	invoices, err := repo.ListPendingBatchInvoices(t.CompanyID, t.PointOfSaleID, domain.InvoiceOffline, &e.ID)
	if err != nil || len(invoices) == 0 {
		return err
	}
	inv, err := s.invoices.invoiceRepo.GetByID(t.CompanyID, invoices[0].ID)
	if err != nil {
		return err
	}
	probe := *inv
	probe.CufdRecord = *current
	req, err := s.invoices.buildSolicitudDocumento(&probe)
	if err != nil {
		return err
	}
	req.Cufd = current.Cufd
	svc, err := s.invoices.resolveEmissionService(ctx, t.CompanyID)
	if err != nil {
		return err
	}
	result, err := svc.VerifyStatus(ctx, *req)
	if err != nil {
		return err
	}
	if siatInvoiceNotRegistered(result) {
		return nil
	}
	if _, known := siatEstadoToDomain(result.CodigoEstado); known && result.Transaccion {
		return nil
	}
	return fmt.Errorf("el servicio de facturación sigue sin confirmar disponibilidad: %d", result.CodigoEstado)
}
