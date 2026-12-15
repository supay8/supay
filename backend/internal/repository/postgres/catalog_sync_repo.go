package postgres

import (
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PostgresCatalogSyncStateRepository struct{ db *gorm.DB }

func NewPostgresCatalogSyncStateRepository(db *gorm.DB) ports.CatalogSyncStateRepository {
	return &PostgresCatalogSyncStateRepository{db: db}
}

// Upsert inserta o actualiza el estado de sincronización de una operación en
// una sola sentencia (ON CONFLICT sobre la unicidad company+pos+operación).
func (r *PostgresCatalogSyncStateRepository) Upsert(state domain.CatalogSyncState) error {
	row := models.CatalogSyncState{ID: uuid.NewString(), CompanyId: state.CompanyID, PointOfSaleId: state.PointOfSaleID, Operation: state.Operation, Status: state.Status, RowsSaved: state.RowsSaved, SyncedAt: state.SyncedAt, Error: state.Error}
	updates := clause.AssignmentColumns([]string{"status", "rows_saved", "synced_at", "error", "updated_at"})
	if state.Status == "FAILED" {
		updates = clause.Assignments(map[string]any{"status": state.Status, "rows_saved": state.RowsSaved, "error": state.Error, "updated_at": gorm.Expr("NOW()"), "synced_at": gorm.Expr("CASE WHEN catalog_sync_states.status IN ('SUCCESS', 'FAILED') THEN catalog_sync_states.synced_at ELSE NULL END")})
	}
	return repositoryError(r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "tenant_id"},
			{Name: "point_of_sale_id"},
			{Name: "operation"},
		},
		DoUpdates: updates,
	}).Create(&row).Error)
}

func (r *PostgresCatalogSyncStateRepository) List(companyID, pointOfSaleID string) ([]*domain.CatalogSyncState, error) {
	var rows []models.CatalogSyncState
	if err := r.db.Where("tenant_id = ? AND point_of_sale_id = ?", companyID, pointOfSaleID).Order("operation ASC").Find(&rows).Error; err != nil {
		return nil, repositoryError(err)
	}
	out := make([]*domain.CatalogSyncState, 0, len(rows))
	for i := range rows {
		out = append(out, &domain.CatalogSyncState{CompanyID: rows[i].CompanyId, PointOfSaleID: rows[i].PointOfSaleId, Operation: rows[i].Operation, Status: rows[i].Status, RowsSaved: rows[i].RowsSaved, SyncedAt: rows[i].SyncedAt, Error: rows[i].Error})
	}
	return out, nil
}
