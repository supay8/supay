package usecase

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"strings"
)

func (uc *SiatUsecase) auditRepository(companyID string) (ports.OperationAuditRepository, error) {
	if companyID == "" {
		return nil, domain.ErrMissingCompanyID
	}
	r, ok := uc.sentPackageRepo.(ports.OperationAuditRepository)
	if !ok {
		return nil, domain.NewConflictError("El historial de operaciones no está disponible")
	}
	return r, nil
}

func normalizeAuditFilter(f domain.OperationAuditFilter, events bool) (domain.OperationAuditFilter, error) {
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if f.Limit > 100 {
		f.Limit = 100
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	f.Query = strings.TrimSpace(f.Query)
	for _, id := range []string{f.PointOfSaleID, f.EventID} {
		if id != "" {
			if _, err := uuid.Parse(id); err != nil {
				return f, domain.NewBadRequestError("Identificador de punto de venta o evento inválido")
			}
		}
	}
	if events {
		if f.Status != "" && f.Status != "PENDING" && f.Status != "REGISTERED" {
			return f, domain.NewBadRequestError("Estado de evento inválido")
		}
	} else {
		if f.Type != "" && f.Type != "PAQUETE" && f.Type != "MASIVA" {
			return f, domain.NewBadRequestError("Tipo de lote inválido")
		}
		switch f.Status {
		case "", "WAITING", "SENDING", "UNKNOWN", "SENT", "PENDING_VALIDATION", "ACCEPTED", "REJECTED", "OBSERVED":
		default:
			return f, domain.NewBadRequestError("Estado de lote inválido")
		}
	}
	return f, nil
}

func (uc *SiatUsecase) ListBatchAudit(ctx context.Context, tenant string, f domain.OperationAuditFilter) ([]domain.BatchAudit, int64, error) {
	r, err := uc.auditRepository(tenant)
	if err != nil {
		return nil, 0, err
	}
	f, err = normalizeAuditFilter(f, false)
	if err != nil {
		return nil, 0, err
	}
	return r.ListBatchAudit(ctx, tenant, f)
}
func (uc *SiatUsecase) GetBatchAudit(ctx context.Context, tenant, id string) (*domain.BatchAuditDetail, error) {
	r, err := uc.auditRepository(tenant)
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewBadRequestError("Identificador de lote inválido")
	}
	return r.GetBatchAudit(ctx, tenant, id)
}
func (uc *SiatUsecase) ListContingencyAudit(ctx context.Context, tenant string, f domain.OperationAuditFilter) ([]domain.ContingencyAudit, int64, error) {
	r, err := uc.auditRepository(tenant)
	if err != nil {
		return nil, 0, err
	}
	f, err = normalizeAuditFilter(f, true)
	if err != nil {
		return nil, 0, err
	}
	return r.ListContingencyAudit(ctx, tenant, f)
}
func (uc *SiatUsecase) GetContingencyAudit(ctx context.Context, tenant, id string) (*domain.ContingencyAuditDetail, error) {
	r, err := uc.auditRepository(tenant)
	if err != nil {
		return nil, err
	}
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewBadRequestError("Identificador de evento inválido")
	}
	return r.GetContingencyAudit(ctx, tenant, id)
}
