package postgres

import (
	"log"
	"strconv"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PostgresPointOfSaleRepository struct {
	db *gorm.DB
}

func NewPostgresPointOfSaleRepository(db *gorm.DB) ports.PointOfSaleRepository {
	return &PostgresPointOfSaleRepository{db: db}
}

func (r *PostgresPointOfSaleRepository) Create(pos *domain.PointOfSale) error {
	// Serializa la creación por (empresa, sucursal) con un advisory lock de
	// PostgreSQL para que el cálculo de codigoPuntoVenta (MAX+1) y el insert
	// sean atómicos. El índice único compuesto es la red de seguridad final.
	return repositoryError(r.db.Transaction(func(tx *gorm.DB) error {
		lockKey := pos.CompanyId + "|" + strconv.Itoa(pos.CodigoSucursal)
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockKey).Error; err != nil {
			return err
		}

		var next int
		if err := tx.Model(&models.PointOfSale{}).
			Where(
				"tenant_id = ? AND codigo_sucursal = ?",
				pos.CompanyId,
				pos.CodigoSucursal,
			).
			Select("COALESCE(MAX(codigo_punto_venta), -1) + 1").
			Scan(&next).Error; err != nil {
			return err
		}

		pos.CodigoPuntoVenta = next

		dbModel := models.PointOfSale{
			ID:               uuid.NewString(),
			CompanyId:        pos.CompanyId,
			BranchId:         nullableString(pos.BranchId),
			Name:             pos.Name,
			CodigoSucursal:   pos.CodigoSucursal,
			CodigoPuntoVenta: pos.CodigoPuntoVenta,
			Description:      pos.Description,
			Cuis:             pos.Cuis,
			CuisCreatedAt:    pos.CuisCreatedAt,
			CuisExpiresAt:    pos.CuisExpiresAt,
			IsActive:         pos.IsActive,
			SiatCode:         pos.SiatCode,
			Status:           pos.Status,
			TipoPuntoVenta:   pos.TipoPuntoVenta,
			SiatTransaccion:  pos.SiatTransaccion,
			SiatRegisteredAt: pos.SiatRegisteredAt,
			SiatResponse:     pos.SiatResponse,
			SiatError:        pos.SiatError,
		}

		if err := tx.Create(&dbModel).Error; err != nil {
			if isUniqueViolation(err) {
				return domain.ErrPointOfSaleCodeConflict
			}
			return err
		}

		pos.ID = dbModel.ID
		pos.CreatedAt = dbModel.CreatedAt
		return nil
	}))
}

func (r *PostgresPointOfSaleRepository) GetByID(id string) (*domain.PointOfSale, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, repositoryError(domain.NewBadRequestError("point_of_sale_id debe ser un UUID válido"))
	}
	var dbModel models.PointOfSale
	log.Println("GetByID: id =", id)
	if err := r.db.Where("id = ? AND is_active = true", id).First(&dbModel).Error; err != nil {
		return nil, repositoryError(err)
	}
	return toDomainPointOfSale(&dbModel), nil
}

func (r *PostgresPointOfSaleRepository) List(companyID string) ([]*domain.PointOfSale, error) {
	if companyID == "" {
		return nil, repositoryError(domain.ErrMissingCompanyID)
	}
	var dbModels []models.PointOfSale
	if err := r.db.Where("tenant_id = ? AND is_active = true", companyID).Order("created_at ASC").Find(&dbModels).Error; err != nil {
		return nil, repositoryError(err)
	}

	pointsOfSale := make([]*domain.PointOfSale, 0, len(dbModels))
	for i := range dbModels {
		pointsOfSale = append(pointsOfSale, toDomainPointOfSale(&dbModels[i]))
	}
	return pointsOfSale, nil
}

func (r *PostgresPointOfSaleRepository) ListByBranch(branchID string) ([]*domain.PointOfSale, error) {
	var dbModels []models.PointOfSale
	if err := r.db.Where("branch_id = ? AND is_active = true", branchID).Order("created_at ASC").Find(&dbModels).Error; err != nil {
		return nil, repositoryError(err)
	}

	pointsOfSale := make([]*domain.PointOfSale, 0, len(dbModels))
	for i := range dbModels {
		pointsOfSale = append(pointsOfSale, toDomainPointOfSale(&dbModels[i]))
	}
	return pointsOfSale, nil
}

func (r *PostgresPointOfSaleRepository) Update(pos *domain.PointOfSale) error {
	var dbModel models.PointOfSale
	if err := r.db.Where("id = ?", pos.ID).First(&dbModel).Error; err != nil {
		return repositoryError(err)
	}

	dbModel.CompanyId = pos.CompanyId
	dbModel.BranchId = nullableString(pos.BranchId)
	dbModel.CodigoSucursal = pos.CodigoSucursal
	dbModel.CodigoPuntoVenta = pos.CodigoPuntoVenta
	dbModel.Description = pos.Description
	dbModel.Cuis = pos.Cuis
	dbModel.Name = pos.Name
	dbModel.CuisCreatedAt = pos.CuisCreatedAt
	dbModel.CuisExpiresAt = pos.CuisExpiresAt
	dbModel.IsActive = pos.IsActive
	dbModel.SiatCode = pos.SiatCode
	dbModel.Status = pos.Status
	dbModel.TipoPuntoVenta = pos.TipoPuntoVenta
	dbModel.SiatTransaccion = pos.SiatTransaccion
	dbModel.SiatRegisteredAt = pos.SiatRegisteredAt
	dbModel.SiatResponse = pos.SiatResponse
	dbModel.SiatError = pos.SiatError

	if err := r.db.Save(&dbModel).Error; err != nil {
		if isUniqueViolation(err) {
			return repositoryError(domain.ErrPointOfSaleCodeConflict)
		}
		return repositoryError(err)
	}
	return nil
}

func (r *PostgresPointOfSaleRepository) Delete(id string) error {
	return repositoryError(r.db.Model(&models.PointOfSale{}).Where("id = ? AND is_active = true", id).
		Update("is_active", false).Error)
}

func toDomainPointOfSale(dbModel *models.PointOfSale) *domain.PointOfSale {
	return &domain.PointOfSale{
		ID:               dbModel.ID,
		CompanyId:        dbModel.CompanyId,
		BranchId:         stringValue(dbModel.BranchId),
		CodigoSucursal:   dbModel.CodigoSucursal,
		CodigoPuntoVenta: dbModel.CodigoPuntoVenta,
		Name:             dbModel.Name,
		Description:      dbModel.Description,
		Cuis:             dbModel.Cuis,
		CuisCreatedAt:    dbModel.CuisCreatedAt,
		CuisExpiresAt:    dbModel.CuisExpiresAt,
		IsActive:         dbModel.IsActive,
		SiatCode:         dbModel.SiatCode,
		Status:           dbModel.Status,
		TipoPuntoVenta:   dbModel.TipoPuntoVenta,
		SiatTransaccion:  dbModel.SiatTransaccion,
		SiatRegisteredAt: dbModel.SiatRegisteredAt,
		SiatResponse:     dbModel.SiatResponse,
		SiatError:        dbModel.SiatError,
		CreatedAt:        dbModel.CreatedAt,
	}
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23505")
}

func isForeignKeyViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "23503")
}
