package postgres

import (
	"context"
	"errors"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *PostgresCompanyRepository) ListWorkspaces(ctx context.Context, id string) ([]*domain.Company, error) {
	current, err := r.GetByID(id)
	if err != nil {
		return nil, err
	}
	var rows []models.Company
	if err := r.db.WithContext(ctx).Where("COALESCE(workspace_parent_id, id) = ? AND is_active = true", current.WorkspaceAccountID).Order("sandbox DESC").Find(&rows).Error; err != nil {
		return nil, repositoryError(err)
	}
	result := make([]*domain.Company, 0, len(rows))
	for i := range rows {
		c, err := r.withTenantConfig(&rows[i])
		if err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, nil
}

func (r *PostgresCompanyRepository) EnsureWorkspace(ctx context.Context, id string, candidate *domain.Company) (*domain.Company, error) {
	var result *domain.Company
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := &PostgresCompanyRepository{db: tx}
		current, err := repo.GetByID(id)
		if err != nil {
			return err
		}
		var root models.Company
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_active = true", current.WorkspaceAccountID).First(&root).Error; err != nil {
			return err
		}
		var existing models.Company
		err = tx.Where("COALESCE(workspace_parent_id, id) = ? AND sandbox = ?", root.ID, candidate.Sandbox).First(&existing).Error
		if err == nil {
			if !existing.IsActive {
				return domain.NewConflictError("el espacio está desactivado")
			}
			result, err = repo.withTenantConfig(&existing)
			return err
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		candidate.WorkspaceAccountID = root.ID
		candidate.AuthOrganizationID = ""
		if err := createCompany(tx, candidate); err != nil {
			return err
		}
		result = candidate
		return nil
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrCompanyNitConflict
		}
		return nil, repositoryError(err)
	}
	return result, nil
}
