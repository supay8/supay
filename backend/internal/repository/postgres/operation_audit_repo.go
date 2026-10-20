package postgres

import (
	"context"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"gorm.io/gorm"
)

var _ ports.OperationAuditRepository = (*PostgresSentPackageRepository)(nil)

func recordBatchCheck(tx *gorm.DB, pkg *domain.SentPackage) error {
	c := pkg.ValidationCheck
	if c == nil {
		return nil
	}
	return tx.Exec(`INSERT INTO sent_package_checks (tenant_id,sent_package_id,checked_at,siat_code,transaccion,messages)
 VALUES (?,?,?,?,?,?::jsonb)`, pkg.CompanyId, pkg.ID, c.CheckedAt, c.SiatCode, c.Transaccion, string(c.Messages)).Error
}

func (r *PostgresSentPackageRepository) batchAuditQuery(ctx context.Context, tenant string) *gorm.DB {
	return r.db.WithContext(ctx).Table("sent_packages p").
		Joins("JOIN points_of_sale pos ON pos.id=p.point_of_sale_id AND pos.tenant_id=p.tenant_id").
		Joins(`LEFT JOIN LATERAL (SELECT siat_code, checked_at FROM sent_package_checks c
 WHERE c.tenant_id=p.tenant_id AND c.sent_package_id=p.id ORDER BY checked_at DESC,id DESC LIMIT 1) last_check ON true`).
		Where("p.tenant_id=? AND p.type IN ('PAQUETE','MASIVA')", tenant)
}

const batchAuditColumns = `p.id,p.point_of_sale_id,pos.description AS pos_description,pos.codigo_sucursal,pos.codigo_punto_venta,
 p.type,p.status,p.codigo_recepcion AS reception_code,p.contingency_event_id AS event_id,p.codigo_evento AS event_code,
 p.cantidad_facturas AS invoice_count,p.codigo_documento_sector AS sector,p.cufd,p.hash_archivo AS hash,p.sent_at,
 coalesce(last_check.checked_at,p.validated_at) AS last_check_at,last_check.siat_code AS last_siat_code,p.mensajes AS messages`

func (r *PostgresSentPackageRepository) ListBatchAudit(ctx context.Context, tenant string, f domain.OperationAuditFilter) ([]domain.BatchAudit, int64, error) {
	if tenant == "" {
		return nil, 0, domain.ErrMissingCompanyID
	}
	q := r.batchAuditQuery(ctx, tenant)
	if f.PointOfSaleID != "" {
		q = q.Where("p.point_of_sale_id=?", f.PointOfSaleID)
	}
	if f.EventID != "" {
		q = q.Where("p.contingency_event_id=?", f.EventID)
	}
	if f.Type != "" {
		q = q.Where("p.type=?", f.Type)
	}
	if f.Status == "WAITING" {
		q = q.Where("p.status IN ('SENT','PENDING_VALIDATION') AND coalesce(last_check.siat_code,0) <> 904")
	} else if f.Status == "OBSERVED" {
		q = q.Where("last_check.siat_code=904 AND p.status <> 'ACCEPTED'")
	} else if f.Status != "" {
		q = q.Where("p.status=?", f.Status)
	}
	if f.Query != "" {
		like := "%" + f.Query + "%"
		q = q.Where("(p.id::text ILIKE ? OR p.codigo_recepcion ILIKE ? OR pos.description ILIKE ?)", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, repositoryError(err)
	}
	rows := []domain.BatchAudit{}
	err := q.Select(batchAuditColumns).Order("p.created_at DESC,p.id").Limit(f.Limit).Offset(f.Offset).Scan(&rows).Error
	return rows, total, repositoryError(err)
}

const auditInvoiceColumns = `i.id,i.invoice_number,i.status,i.cuf,i.customer_name,i.issue_date,i.total`

func (r *PostgresSentPackageRepository) GetBatchAudit(ctx context.Context, tenant, id string) (*domain.BatchAuditDetail, error) {
	if tenant == "" {
		return nil, domain.ErrMissingCompanyID
	}
	detail := &domain.BatchAuditDetail{Invoices: []domain.AuditInvoice{}, Checks: []domain.BatchCheck{}}
	if err := r.batchAuditQuery(ctx, tenant).Select(batchAuditColumns).Where("p.id=?", id).Take(&detail.Batch).Error; err != nil {
		return nil, repositoryError(err)
	}
	if err := r.db.WithContext(ctx).Table("sent_package_invoices m").
		Joins("JOIN invoices i ON i.id=m.invoice_id AND i.tenant_id=m.tenant_id").
		Where("m.tenant_id=? AND m.sent_package_id=?", tenant, id).
		Select(auditInvoiceColumns + ",m.position").Order("m.position").Scan(&detail.Invoices).Error; err != nil {
		return nil, repositoryError(err)
	}
	if err := r.db.WithContext(ctx).Table("sent_package_checks").
		Where("tenant_id=? AND sent_package_id=?", tenant, id).Order("checked_at DESC,id DESC").Scan(&detail.Checks).Error; err != nil {
		return nil, repositoryError(err)
	}
	return detail, nil
}

func (r *PostgresSentPackageRepository) contingencyAuditQuery(ctx context.Context, tenant string) *gorm.DB {
	counts := r.db.Table("invoices").Select(`tenant_id,contingency_event_id,count(*) AS invoice_count,
 count(*) FILTER (WHERE status='OFFLINE') AS offline_count,count(*) FILTER (WHERE status='SENDING') AS sending_count,
 count(*) FILTER (WHERE status='SENT') AS sent_count,count(*) FILTER (WHERE status='ACCEPTED') AS accepted_count,
 count(*) FILTER (WHERE status='OBSERVED') AS observed_count,count(*) FILTER (WHERE status='REJECTED') AS rejected_count`).
		Where("tenant_id=?", tenant).Group("tenant_id,contingency_event_id")
	return r.db.WithContext(ctx).Table("contingency_events e").
		Joins("JOIN points_of_sale pos ON pos.id=e.point_of_sale_id AND pos.tenant_id=e.tenant_id").
		Joins("LEFT JOIN cufd_history c ON c.id=e.cufd_id AND c.tenant_id=e.tenant_id").
		Joins("LEFT JOIN (?) counts ON counts.contingency_event_id=e.id AND counts.tenant_id=e.tenant_id", counts).
		Joins("LEFT JOIN siat_recovery_tasks task ON task.tenant_id=e.tenant_id AND task.point_of_sale_id=e.point_of_sale_id").
		Where("e.tenant_id=?", tenant)
}

const contingencyAuditColumns = `e.id,e.point_of_sale_id,pos.description AS pos_description,pos.codigo_sucursal,pos.codigo_punto_venta,
 e.reason,e.description,e.start_date,e.end_date,e.is_synced,e.siat_event_code,c.cufd,
 coalesce(counts.invoice_count,0) AS invoice_count,coalesce(counts.offline_count,0) AS offline_count,
 coalesce(counts.sending_count,0) AS sending_count,coalesce(counts.sent_count,0) AS sent_count,
 coalesce(counts.accepted_count,0) AS accepted_count,coalesce(counts.observed_count,0) AS observed_count,
 coalesce(counts.rejected_count,0) AS rejected_count,
 (SELECT count(*) FROM sent_packages p WHERE p.tenant_id=e.tenant_id AND p.contingency_event_id=e.id) AS batch_count,
 nullif(task.last_error,'') AS last_error,task.next_attempt_at`

func (r *PostgresSentPackageRepository) ListContingencyAudit(ctx context.Context, tenant string, f domain.OperationAuditFilter) ([]domain.ContingencyAudit, int64, error) {
	if tenant == "" {
		return nil, 0, domain.ErrMissingCompanyID
	}
	q := r.contingencyAuditQuery(ctx, tenant)
	if f.PointOfSaleID != "" {
		q = q.Where("e.point_of_sale_id=?", f.PointOfSaleID)
	}
	if f.Query != "" {
		like := "%" + strings.TrimSpace(f.Query) + "%"
		q = q.Where("(e.id::text ILIKE ? OR e.siat_event_code ILIKE ? OR pos.description ILIKE ? OR e.description ILIKE ?)", like, like, like, like)
	}
	if f.Status == "REGISTERED" {
		q = q.Where("e.is_synced")
	} else if f.Status == "PENDING" {
		q = q.Where("NOT e.is_synced")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, repositoryError(err)
	}
	rows := []domain.ContingencyAudit{}
	err := q.Select(contingencyAuditColumns).Order("e.start_date DESC,e.id").Limit(f.Limit).Offset(f.Offset).Scan(&rows).Error
	return rows, total, repositoryError(err)
}

func (r *PostgresSentPackageRepository) GetContingencyAudit(ctx context.Context, tenant, id string) (*domain.ContingencyAuditDetail, error) {
	if tenant == "" {
		return nil, domain.ErrMissingCompanyID
	}
	detail := &domain.ContingencyAuditDetail{Invoices: []domain.AuditInvoice{}}
	if err := r.contingencyAuditQuery(ctx, tenant).Select(contingencyAuditColumns).Where("e.id=?", id).Take(&detail.Event).Error; err != nil {
		return nil, repositoryError(err)
	}
	if err := r.db.WithContext(ctx).Table("invoices i").Where("i.tenant_id=? AND i.contingency_event_id=?", tenant, id).
		Select(auditInvoiceColumns + ",0 AS position").Order("i.invoice_number,i.id").Scan(&detail.Invoices).Error; err != nil {
		return nil, repositoryError(err)
	}
	return detail, nil
}
