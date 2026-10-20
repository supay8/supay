package postgres

import (
	"context"
	"errors"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"gorm.io/gorm"
)

type PostgresContingencyEventRepository struct {
	db *gorm.DB
}

func NewPostgresContingencyEventRepository(db *gorm.DB) ports.ContingencyEventRepository {
	return &PostgresContingencyEventRepository{db: db}
}

func (r *PostgresContingencyEventRepository) Create(e *domain.ContingencyEvent) error {
	return repositoryError(r.db.Transaction(func(tx *gorm.DB) error {
		if e.EndDate == nil && !e.IsSynced {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "contingency:"+e.PointOfSaleID).Error; err != nil {
				return err
			}
			var existing models.ContingencyEvent
			err := tx.Where("point_of_sale_id=? AND end_date IS NULL AND NOT is_synced", e.PointOfSaleID).Order("start_date").First(&existing).Error
			if err == nil {
				*e = *contingencyToDomain(&existing)
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		return (&PostgresContingencyEventRepository{db: tx}).create(e)
	}))
}
func (r *PostgresContingencyEventRepository) create(e *domain.ContingencyEvent) error {
	var tenantID string
	if err := r.db.Model(&models.PointOfSale{}).
		Select("tenant_id").Where("id = ?", e.PointOfSaleID).Scan(&tenantID).Error; err != nil {
		return repositoryError(err)
	}
	if tenantID == "" {
		return repositoryError(gorm.ErrRecordNotFound)
	}
	m := models.ContingencyEvent{
		TenantId:      tenantID,
		CufdId:        e.CufdID,
		PointOfSaleId: e.PointOfSaleID,
		Reason:        models.ContingencyReason(e.Reason),
		Description:   e.Description,
		StartDate:     e.StartDate,
		EndDate:       e.EndDate,
		SiatEventCode: e.SiatEventCode,
		IsSynced:      e.IsSynced,
	}
	if err := r.db.Create(&m).Error; err != nil {
		return repositoryError(err)
	}
	e.ID = m.ID
	e.CreatedAt = m.CreatedAt
	return nil
}

func (r *PostgresContingencyEventRepository) Update(e *domain.ContingencyEvent) error {
	if e == nil || e.ID == "" {
		return repositoryError(gorm.ErrRecordNotFound)
	}
	result := r.db.Model(&models.ContingencyEvent{}).
		Where("id = ? AND point_of_sale_id = ?", e.ID, e.PointOfSaleID).
		Updates(map[string]any{
			"reason":          models.ContingencyReason(e.Reason),
			"cufd_id":         e.CufdID,
			"description":     e.Description,
			"start_date":      e.StartDate,
			"end_date":        e.EndDate,
			"siat_event_code": e.SiatEventCode,
			"is_synced":       e.IsSynced,
		})
	if result.Error != nil {
		return repositoryError(result.Error)
	}
	if result.RowsAffected != 1 {
		return repositoryError(gorm.ErrRecordNotFound)
	}
	return nil
}

// GetLatestByPointOfSale devuelve el evento significativo más reciente (por
// fecha de inicio) para el punto de venta, incluyendo uno local aún no
// sincronizado que esté agrupando facturas offline.
func (r *PostgresContingencyEventRepository) GetLatestByPointOfSale(pointOfSaleID string) (*domain.ContingencyEvent, error) {
	var m models.ContingencyEvent
	if err := r.db.Where("point_of_sale_id = ?", pointOfSaleID).
		Order("start_date DESC, created_at DESC").First(&m).Error; err != nil {
		return nil, repositoryError(err)
	}
	return contingencyToDomain(&m), nil
}

func contingencyToDomain(m *models.ContingencyEvent) *domain.ContingencyEvent {
	return &domain.ContingencyEvent{
		CufdID:        m.CufdId,
		ID:            m.ID,
		PointOfSaleID: m.PointOfSaleId,
		Reason:        string(m.Reason),
		Description:   m.Description,
		StartDate:     m.StartDate,
		EndDate:       m.EndDate,
		SiatEventCode: m.SiatEventCode,
		IsSynced:      m.IsSynced,
		CreatedAt:     m.CreatedAt,
	}
}

func (r *PostgresContingencyEventRepository) GetBySiatCode(siatCode string) (*domain.ContingencyEvent, error) {
	var m models.ContingencyEvent
	if err := r.db.Where("siat_event_code = ?", siatCode).First(&m).Error; err != nil {
		return nil, repositoryError(err)
	}
	return contingencyToDomain(&m), nil
}

// GetActiveByPointOfSale ignores completed and closing events.
func (r *PostgresContingencyEventRepository) GetActiveByPointOfSale(ctx context.Context, posID string) (*domain.ContingencyEvent, error) {
	var m models.ContingencyEvent
	err := r.db.WithContext(ctx).Where("point_of_sale_id=? AND NOT is_synced AND end_date IS NULL", posID).Order("start_date DESC").First(&m).Error
	if err != nil {
		return nil, repositoryError(err)
	}
	return contingencyToDomain(&m), nil
}

func (r *PostgresContingencyEventRepository) GetInvoiceWindow(companyID, eventID string) (*domain.ContingencyInvoiceWindow, error) {
	var window domain.ContingencyInvoiceWindow
	err := r.db.Model(&models.Invoice{}).
		Select("count(*) AS count, min(issue_date) AS first_issue_date, max(issue_date) AS last_issue_date").
		Where("tenant_id=? AND contingency_event_id=?", companyID, eventID).Scan(&window).Error
	return &window, repositoryError(err)
}

var _ ports.ContingencyInvoiceWindowReader = (*PostgresContingencyEventRepository)(nil)
