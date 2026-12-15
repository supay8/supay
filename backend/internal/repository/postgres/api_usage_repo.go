package postgres

import (
	"context"
	"database/sql"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"gorm.io/gorm"
	"time"
)

type PostgresAPIUsageRepository struct{ db *gorm.DB }

func NewPostgresAPIUsageRepository(db *gorm.DB) *PostgresAPIUsageRepository {
	return &PostgresAPIUsageRepository{db: db}
}
func (r *PostgresAPIUsageRepository) RecordAPIRequest(ctx context.Context, request *domain.APIRequest) error {
	return repositoryError(r.db.WithContext(ctx).Create(request).Error)
}
func usageQuery(db *gorm.DB, company string, f domain.APIUsageFilter) *gorm.DB {
	q := db.Where("r.tenant_id=? AND r.requested_at>=? AND r.requested_at<?", company, f.From, f.To)
	if f.APIKeyID != "" {
		q = q.Where("r.api_key_id=?", f.APIKeyID)
	}
	return q
}
func (r *PostgresAPIUsageRepository) GetAPIUsage(ctx context.Context, company string, f domain.APIUsageFilter) (*domain.APIUsageOverview, error) {
	out := &domain.APIUsageOverview{From: f.From, To: f.To, Series: []domain.APIUsageBucket{}, Keys: []domain.APIKeyUsage{}, Endpoints: []domain.APIEndpointUsage{}, InvoiceStatuses: []domain.InvoiceStatusCount{}}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var since struct{ At *time.Time }
		if err := tx.Table("api_requests").Select("min(requested_at) AS at").Where("tenant_id=?", company).Scan(&since).Error; err != nil {
			return err
		}
		out.RecordedSince = since.At
		q := func() *gorm.DB { return usageQuery(tx.Table("api_requests r"), company, f) }
		if err := q().Select(`count(*) requests, count(*) FILTER(WHERE status BETWEEN 200 AND 399) successes,
 count(*) FILTER(WHERE status BETWEEN 400 AND 499) client_errors, count(*) FILTER(WHERE status>=500) server_errors,
 percentile_cont(0.5) WITHIN GROUP(ORDER BY duration_ms) p50_ms, percentile_cont(0.95) WITHIN GROUP(ORDER BY duration_ms) p95_ms,
 coalesce(sum(response_bytes),0) response_bytes`).Scan(&out.Totals).Error; err != nil {
			return err
		}
		bucket := "day"
		if f.Range == "24h" {
			bucket = "hour"
		}
		// Truncate in Bolivia, then return an absolute timestamp for the UI.
		group := "date_trunc('" + bucket + "', r.requested_at AT TIME ZONE 'America/La_Paz') AT TIME ZONE 'America/La_Paz'"
		if err := q().Select(group + ` AS at, count(*) requests, count(*) FILTER(WHERE status>=400) errors,
 count(*) FILTER(WHERE status BETWEEN 200 AND 399) successes,
 count(*) FILTER(WHERE status BETWEEN 400 AND 499) client_errors,
 count(*) FILTER(WHERE status>=500) server_errors,
 percentile_cont(0.5) WITHIN GROUP(ORDER BY duration_ms) p50_ms,
 percentile_cont(0.95) WITHIN GROUP(ORDER BY duration_ms) p95_ms`).Group(group).Order("at").Scan(&out.Series).Error; err != nil {
			return err
		}
		if err := q().Select(`method,route,count(*) requests,count(*) FILTER(WHERE status>=400) errors,
 percentile_cont(0.95) WITHIN GROUP(ORDER BY duration_ms) p95_ms`).Group("method,route").Order("requests DESC,method,route").Limit(10).Scan(&out.Endpoints).Error; err != nil {
			return err
		}
		// One grouped query replaces per-status invoice-list/count requests.
		if err := tx.Table("invoices").Select("status, count(*) AS count").Where("tenant_id = ?", company).Group("status").Order("status").Scan(&out.InvoiceStatuses).Error; err != nil {
			return err
		}
		keys := tx.Table("api_keys k").Select(`k.id,k.name,k.key_prefix prefix,k.is_active active,count(r.id) requests,
 count(r.id) FILTER(WHERE r.status>=400) errors,max(r.requested_at) last_used_at`).
			Joins("LEFT JOIN api_requests r ON r.tenant_id=k.tenant_id AND r.api_key_id=k.id AND r.requested_at>=? AND r.requested_at<?", f.From, f.To).
			Where("k.tenant_id=?", company)
		if f.APIKeyID != "" {
			keys = keys.Where("k.id=?", f.APIKeyID)
		}
		return keys.Group("k.id,k.name,k.key_prefix,k.is_active").Order("requests DESC,k.name,k.id").Scan(&out.Keys).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, repositoryError(err)
}
func (r *PostgresAPIUsageRepository) ListAPIRequests(ctx context.Context, company string, f domain.APIUsageFilter) ([]domain.APIRequest, int64, error) {
	q := usageQuery(r.db.WithContext(ctx).Table("api_requests r"), company, f)
	if f.Status != "" {
		base := int(f.Status[0]-'0') * 100
		q = q.Where("r.status>=? AND r.status<?", base, base+100)
	}
	if f.Method != "" {
		q = q.Where("r.method=?", f.Method)
	}
	if f.Query != "" {
		q = q.Where("r.request_id ILIKE ? OR r.route ILIKE ? OR r.resource_id::text=?", "%"+f.Query+"%", "%"+f.Query+"%", f.Query)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, repositoryError(err)
	}
	items := []domain.APIRequest{}
	err := q.Select("r.*,k.name key_name,k.key_prefix").Joins("JOIN api_keys k ON k.tenant_id=r.tenant_id AND k.id=r.api_key_id").Order("r.requested_at DESC,r.id DESC").Limit(f.Limit).Offset(f.Offset).Scan(&items).Error
	return items, total, repositoryError(err)
}

var _ ports.APIUsageRepository = (*PostgresAPIUsageRepository)(nil)
