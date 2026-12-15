package postgres

import (
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PostgresAuthRepository struct {
	db *gorm.DB
}

func NewPostgresAuthRepository(db *gorm.DB) *PostgresAuthRepository {
	return &PostgresAuthRepository{db: db}
}

func (r *PostgresAuthRepository) CreateUser(user *domain.User) error {
	model := models.User{
		ID:           uuid.NewString(),
		Email:        strings.ToLower(strings.TrimSpace(user.Email)),
		Name:         strings.TrimSpace(user.Name),
		PasswordHash: user.PasswordHash,
		IsActive:     true,
	}
	if err := r.db.Create(&model).Error; err != nil {
		if isUniqueViolation(err) {
			return repositoryError(domain.ErrUserEmailConflict)
		}
		return repositoryError(err)
	}
	*user = *toDomainUser(&model)
	return nil
}

func (r *PostgresAuthRepository) GetUserByEmail(email string) (*domain.User, error) {
	var user models.User
	if err := r.db.Where("lower(email) = ?", strings.ToLower(strings.TrimSpace(email))).First(&user).Error; err != nil {
		return nil, repositoryError(err)
	}
	return toDomainUser(&user), nil
}

func (r *PostgresAuthRepository) GetUserByID(id string) (*domain.User, error) {
	var user models.User
	if err := r.db.Where("id = ?", id).First(&user).Error; err != nil {
		return nil, repositoryError(err)
	}
	return toDomainUser(&user), nil
}

func (r *PostgresAuthRepository) HasCompanyAccess(userID, companyID string) (bool, error) {
	var count int64
	err := r.db.Table("tenant_memberships").Where("provider = 'jwt' AND user_id = ? AND tenant_id = ?", userID, companyID).Count(&count).Error
	return count > 0, repositoryError(err)
}

func (r *PostgresAuthRepository) ListCompanies(userID string) ([]domain.UserCompany, error) {
	var rows []struct {
		TenantID string
		Role     string
	}
	if err := r.db.Table("tenant_memberships").Where("provider = 'jwt' AND user_id = ?", userID).Order("tenant_id").Find(&rows).Error; err != nil {
		return nil, repositoryError(err)
	}
	result := make([]domain.UserCompany, 0, len(rows))
	repo := &PostgresCompanyRepository{db: r.db}
	for _, row := range rows {
		company, err := repo.GetByID(row.TenantID)
		if err != nil {
			return nil, err
		}
		result = append(result, domain.UserCompany{Company: company, Role: row.Role})
	}
	return result, nil
}

func (r *PostgresAuthRepository) CreateCompanyForUser(userID string, company *domain.Company) error {
	return repositoryError(r.db.Transaction(func(tx *gorm.DB) error {
		if err := createCompany(tx, company); err != nil {
			if isUniqueViolation(err) {
				return domain.ErrCompanyNitConflict
			}
			return err
		}
		membership := models.UserTenant{
			UserID:   userID,
			TenantID: company.ID,
			Role:     domain.CompanyRoleOwner,
		}
		return tx.Create(&membership).Error
	}))
}

func toDomainUser(user *models.User) *domain.User {
	return &domain.User{
		ID:           user.ID,
		Email:        user.Email,
		Name:         user.Name,
		PasswordHash: user.PasswordHash,
		IsActive:     user.IsActive,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
	}
}
