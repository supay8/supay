package ports

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
)

// OperationAuditRepository reads persisted history within an authenticated tenant.
type OperationAuditRepository interface {
	ListBatchAudit(context.Context, string, domain.OperationAuditFilter) ([]domain.BatchAudit, int64, error)
	GetBatchAudit(context.Context, string, string) (*domain.BatchAuditDetail, error)
	ListContingencyAudit(context.Context, string, domain.OperationAuditFilter) ([]domain.ContingencyAudit, int64, error)
	GetContingencyAudit(context.Context, string, string) (*domain.ContingencyAuditDetail, error)
}
