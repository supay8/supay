package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type PostgresContingencyRecoveryRepository struct{ db *gorm.DB }

func NewPostgresContingencyRecoveryRepository(db *gorm.DB) *PostgresContingencyRecoveryRepository {
	return &PostgresContingencyRecoveryRepository{db: db}
}
func (r *PostgresContingencyRecoveryRepository) ListTargets(ctx context.Context, now time.Time, limit int) ([]ports.RecoveryTarget, error) {
	var rows []struct{ CompanyID, PointOfSaleID string }
	err := r.db.WithContext(ctx).Raw(`SELECT DISTINCT p.tenant_id AS company_id, p.id AS point_of_sale_id
 FROM points_of_sale p LEFT JOIN siat_recovery_tasks j ON j.tenant_id=p.tenant_id AND j.point_of_sale_id=p.id
 WHERE COALESCE(j.next_attempt_at, ?) <= ? AND (j.locked_until IS NULL OR j.locked_until <= ?)
 AND (EXISTS (SELECT 1 FROM contingency_events e WHERE e.tenant_id=p.tenant_id AND e.point_of_sale_id=p.id AND NOT e.is_synced)
 OR EXISTS (SELECT 1 FROM invoices i WHERE i.tenant_id=p.tenant_id AND i.point_of_sale_id=p.id AND (i.status='OFFLINE' OR (i.status='SENDING' AND i.cuf IS NOT NULL AND i.archivo<>'' AND i.updated_at < ?)))
 OR EXISTS (SELECT 1 FROM sent_packages b WHERE b.tenant_id=p.tenant_id AND b.point_of_sale_id=p.id AND b.type='PAQUETE' AND b.status IN ('SENDING','UNKNOWN','SENT','PENDING_VALIDATION')))
 ORDER BY company_id, point_of_sale_id LIMIT ?`, now, now, now, now.Add(-2*time.Minute), limit).Scan(&rows).Error
	result := make([]ports.RecoveryTarget, 0, len(rows))
	for _, row := range rows {
		result = append(result, ports.RecoveryTarget{CompanyID: row.CompanyID, PointOfSaleID: row.PointOfSaleID})
	}
	return result, repositoryError(err)
}
func (r *PostgresContingencyRecoveryRepository) Claim(ctx context.Context, t ports.RecoveryTarget, owner string, now time.Time, ttl time.Duration) (bool, int, error) {
	var row struct{ Attempts int }
	result := r.db.WithContext(ctx).Raw(`INSERT INTO siat_recovery_tasks(tenant_id,point_of_sale_id,owner,locked_until,next_attempt_at)
 VALUES(?,?,?,?,?) ON CONFLICT(tenant_id,point_of_sale_id) DO UPDATE SET owner=EXCLUDED.owner, locked_until=EXCLUDED.locked_until
 WHERE (? OR siat_recovery_tasks.next_attempt_at<=?) AND (siat_recovery_tasks.locked_until IS NULL OR siat_recovery_tasks.locked_until<=?) RETURNING attempts`, t.CompanyID, t.PointOfSaleID, owner, now.Add(ttl), now, strings.HasPrefix(owner, "manual:"), now, now).Scan(&row)
	return result.RowsAffected == 1, row.Attempts, repositoryError(result.Error)
}
func (r *PostgresContingencyRecoveryRepository) Finish(ctx context.Context, t ports.RecoveryTarget, owner string, next time.Time, message string) error {
	attempts := gorm.Expr("attempts + 1")
	if message == "" {
		attempts = gorm.Expr("0")
	}
	return repositoryError(r.db.WithContext(ctx).Table("siat_recovery_tasks").Where("tenant_id=? AND point_of_sale_id=? AND owner=?", t.CompanyID, t.PointOfSaleID, owner).Updates(map[string]any{"owner": nil, "locked_until": nil, "next_attempt_at": next, "last_error": message, "attempts": attempts}).Error)
}
func (r *PostgresContingencyRecoveryRepository) ListEvents(ctx context.Context, t ports.RecoveryTarget) ([]*domain.ContingencyEvent, error) {
	var rows []models.ContingencyEvent
	err := r.db.WithContext(ctx).Where("tenant_id=? AND point_of_sale_id=?", t.CompanyID, t.PointOfSaleID).
		Where("NOT is_synced OR EXISTS (SELECT 1 FROM invoices i WHERE i.contingency_event_id=contingency_events.id AND i.status='OFFLINE')").Order("start_date, id").Find(&rows).Error
	out := make([]*domain.ContingencyEvent, 0, len(rows))
	for i := range rows {
		out = append(out, contingencyToDomain(&rows[i]))
	}
	return out, repositoryError(err)
}
func (r *PostgresContingencyRecoveryRepository) ListSendingIDs(ctx context.Context, t ports.RecoveryTarget, before time.Time) ([]string, error) {
	var ids []string
	err := r.db.WithContext(ctx).Model(&models.Invoice{}).Where("tenant_id=? AND point_of_sale_id=? AND status='SENDING' AND cuf IS NOT NULL AND archivo<>'' AND updated_at < ?", t.CompanyID, t.PointOfSaleID, before).
		Where("NOT EXISTS (SELECT 1 FROM sent_package_invoices m JOIN sent_packages p ON p.id=m.sent_package_id WHERE m.invoice_id=invoices.id AND p.status<>'REJECTED')").Order("issue_date, id").Pluck("id", &ids).Error
	return ids, repositoryError(err)
}

// CloseEvent applies the worker's coverage policy before persisting a closure.
func (r *PostgresContingencyRecoveryRepository) CloseEvent(ctx context.Context, event *domain.ContingencyEvent, end time.Time) (bool, error) {
	return r.closeEvent(ctx, event, end, validateAutomaticEventClosure)
}

// CloseEventForRegistration leaves fiscal date validation to SIN. Concurrency
// and ownership checks still run inside the same transaction as the closure.
func (r *PostgresContingencyRecoveryRepository) CloseEventForRegistration(ctx context.Context, event *domain.ContingencyEvent, end time.Time) (bool, error) {
	return r.closeEvent(ctx, event, end, nil)
}

type eventClosureValidation func(*gorm.DB, *models.ContingencyEvent, time.Time, time.Time) error

func validateAutomaticEventClosure(tx *gorm.DB, event *models.ContingencyEvent, start, end time.Time) error {
	if !end.After(start) {
		return domain.NewConflictError("El fin del evento debe ser posterior a su inicio")
	}
	// The event lock serializes offline claims. Query invoice bounds under
	// that lock so the worker cannot close using stale invoice dates.
	window, err := (&PostgresContingencyEventRepository{db: tx}).GetInvoiceWindow(event.TenantId, event.ID)
	if err != nil {
		return err
	}
	return window.Validate(start, end)
}

func (r *PostgresContingencyRecoveryRepository) closeEvent(ctx context.Context, event *domain.ContingencyEvent, end time.Time, validate eventClosureValidation) (bool, error) {
	start := event.StartDate.Truncate(time.Millisecond)
	end = end.Truncate(time.Millisecond)
	closed := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var stored models.ContingencyEvent
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id=? AND point_of_sale_id=? AND end_date IS NULL AND NOT is_synced", event.ID, event.PointOfSaleID).
			First(&stored).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if validate != nil {
			if err := validate(tx, &stored, start, end); err != nil {
				return err
			}
		}

		// A separate statement sees claims committed while acquiring the lock;
		// placing this predicate in the locking SELECT would use an older snapshot.
		result := tx.Model(&models.ContingencyEvent{}).
			Where("tenant_id=? AND point_of_sale_id=? AND id=?", stored.TenantId, stored.PointOfSaleId, stored.ID).
			Where("NOT EXISTS (SELECT 1 FROM invoices i WHERE i.tenant_id=? AND i.point_of_sale_id=? AND i.status='SENDING')", stored.TenantId, stored.PointOfSaleId).
			Updates(map[string]any{"start_date": start, "end_date": end})
		closed = result.RowsAffected == 1
		return result.Error
	})
	if err == nil && closed {
		event.StartDate = start
		event.EndDate = &end
	}
	return closed, repositoryError(err)
}
func (r *PostgresContingencyRecoveryRepository) ArchiveNotRegistered(ctx context.Context, inv *domain.Invoice) error {
	return archiveOnlineAttempt(ctx, r.db, inv, "SIAT_NOT_REGISTERED", fmt.Sprintf("SIN returned 924 for CUF %s", derefString(inv.Cuf)))
}

// ArchiveUnsentAttempt archives a prepared online attempt whose request never
// reached SIN (connection could not be established), so it can be re-signed offline.
func (r *PostgresInvoiceRepository) ArchiveUnsentAttempt(ctx context.Context, inv *domain.Invoice) error {
	return archiveOnlineAttempt(ctx, r.db, inv, "SIAT_UNREACHABLE", fmt.Sprintf("connection to SIN could not be established for CUF %s", derefString(inv.Cuf)))
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func archiveOnlineAttempt(ctx context.Context, db *gorm.DB, inv *domain.Invoice, eventType, reason string) error {
	return repositoryError(db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current models.Invoice
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND id=? AND status='SENDING' AND cuf=?", inv.CompanyId, inv.ID, inv.Cuf).First(&current).Error; err != nil {
			return err
		}
		var file invoiceFileRow
		if err := tx.Where("tenant_id=? AND invoice_id=? AND kind='xml'", inv.CompanyId, inv.ID).First(&file).Error; err != nil {
			return err
		}
		// The object remains immutable in storage. Only its current download pointer is released.
		if err := tx.Exec(`INSERT INTO invoice_documents(invoice_id,document_type,version,storage_ref,mime_type,sha256,is_current)
   SELECT ?, 'ONLINE_ATTEMPT', COALESCE(MAX(version),0)+1, ?, 'application/xml', ?, false FROM invoice_documents WHERE invoice_id=? AND document_type='ONLINE_ATTEMPT'`, inv.ID, file.StorageKey, file.SHA256, inv.ID).Error; err != nil {
			return err
		}
		var previousPDF invoiceFileRow
		err := tx.Where("tenant_id=? AND invoice_id=? AND kind='pdf'", inv.CompanyId, inv.ID).First(&previousPDF).Error
		if err == nil {
			if err := tx.Exec(`INSERT INTO invoice_documents(invoice_id,document_type,version,storage_ref,mime_type,sha256,is_current)
    SELECT ?, 'ONLINE_PDF', COALESCE(MAX(version),0)+1, ?, 'application/pdf', ?, false FROM invoice_documents WHERE invoice_id=? AND document_type='ONLINE_PDF'`, inv.ID, previousPDF.StorageKey, previousPDF.SHA256, inv.ID).Error; err != nil {
				return err
			}
			if err := tx.Delete(&previousPDF).Error; err != nil {
				return err
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Delete(&file).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.InvoiceEvent{InvoiceId: inv.ID, TenantID: inv.CompanyId, Type: eventType, Message: fmt.Sprintf("%s; original XML archived at %s", reason, file.StorageKey)}).Error; err != nil {
			return err
		}
		return tx.Model(&current).Updates(map[string]any{"cuf": nil, "xml_hash": nil, "archivo": "", "hash_archivo": ""}).Error
	}))
}

var _ ports.ContingencyRecoveryRepository = (*PostgresContingencyRecoveryRepository)(nil)
var _ ports.UnsentAttemptArchiver = (*PostgresInvoiceRepository)(nil)

func (r *PostgresInvoiceRepository) ClaimContingencyEmission(ctx context.Context, inv *domain.Invoice, eventID string) (bool, error) {
	claimed := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var event models.ContingencyEvent
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tenant_id=? AND point_of_sale_id=? AND id=? AND end_date IS NULL AND NOT is_synced", inv.CompanyId, inv.PointOfSaleId, eventID).First(&event).Error; err != nil {
			return err
		}
		var err error
		claimed, err = transitionInvoiceStatus(tx, inv.CompanyId, inv.ID, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, map[string]any{"contingency_event_id": eventID, "cufd_id": inv.CufdId}, &domain.InvoiceEvent{Type: "STATUS_TRANSITION", Message: "Contingency emission claimed", Payload: []byte(`{"from_status":"PENDING","to_status":"SENDING","reason":"EMISSION_START","source":"OfflineEmission"}`)})
		return err
	})
	return claimed, repositoryError(err)
}
