package ports

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
)

type APIUsageRecorder interface {
	RecordAPIRequest(context.Context, *domain.APIRequest) error
}
type APIUsageRepository interface {
	APIUsageRecorder
	GetAPIUsage(context.Context, string, domain.APIUsageFilter) (*domain.APIUsageOverview, error)
	ListAPIRequests(context.Context, string, domain.APIUsageFilter) ([]domain.APIRequest, int64, error)
}
