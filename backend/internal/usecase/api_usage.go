package usecase

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"strings"
	"time"
)

type APIUsageService struct{ repo ports.APIUsageRepository }

func NewAPIUsageService(repo ports.APIUsageRepository) *APIUsageService {
	return &APIUsageService{repo: repo}
}

func NormalizeAPIUsageFilter(f domain.APIUsageFilter, now time.Time) (domain.APIUsageFilter, error) {
	if f.Range == "" {
		if !f.CustomRange {
			f.Range = "24h"
		}
	}
	if f.CustomRange {
		if f.From.IsZero() || f.To.IsZero() {
			return f, domain.NewBadRequestError("from y to son obligatorios para un rango personalizado")
		}
		if !f.From.Before(f.To) {
			return f, domain.NewBadRequestError("from debe ser anterior a to")
		}
		if f.To.After(now) {
			f.To = now.UTC()
		}
		if !f.From.Before(f.To) {
			return f, domain.NewBadRequestError("el rango personalizado no puede estar en el futuro")
		}
	} else {
		var duration time.Duration
		switch f.Range {
		case "24h":
			duration = 24 * time.Hour
		case "7d":
			duration = 7 * 24 * time.Hour
		case "30d":
			duration = 30 * 24 * time.Hour
		default:
			return f, domain.NewBadRequestError("range debe ser 24h, 7d o 30d")
		}
		f.To = now.UTC()
		f.From = f.To.Add(-duration)
	}
	if f.APIKeyID != "" {
		if _, err := uuid.Parse(f.APIKeyID); err != nil {
			return f, domain.NewBadRequestError("keyId inválido")
		}
	}
	switch f.Status {
	case "", "2xx", "3xx", "4xx", "5xx":
	default:
		return f, domain.NewBadRequestError("status debe ser 2xx, 3xx, 4xx o 5xx")
	}
	f.Method = strings.ToUpper(strings.TrimSpace(f.Method))
	switch f.Method {
	case "", "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
	default:
		return f, domain.NewBadRequestError("method inválido")
	}
	f.Query = strings.TrimSpace(f.Query)
	if len(f.Query) > 128 {
		return f, domain.NewBadRequestError("q no puede superar 128 caracteres")
	}
	if f.Offset < 0 {
		return f, domain.NewBadRequestError("offset no puede ser negativo")
	}
	if f.Limit <= 0 {
		f.Limit = 25
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	return f, nil
}
func (s *APIUsageService) Overview(ctx context.Context, company string, f domain.APIUsageFilter) (*domain.APIUsageOverview, error) {
	f, err := NormalizeAPIUsageFilter(f, time.Now())
	if err != nil {
		return nil, err
	}
	return s.repo.GetAPIUsage(ctx, company, f)
}
func (s *APIUsageService) Requests(ctx context.Context, company string, f domain.APIUsageFilter) ([]domain.APIRequest, int64, error) {
	f, err := NormalizeAPIUsageFilter(f, time.Now())
	if err != nil {
		return nil, 0, err
	}
	return s.repo.ListAPIRequests(ctx, company, f)
}
