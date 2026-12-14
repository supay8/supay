package usecase

import (
	"context"
	"log/slog"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type CuisResultado struct {
	Success bool              `json:"success"`
	Data    *ports.CuisResult `json:"data"`
}

// SolicitarCUIS fuerza la obtención de un CUIS nuevo (endpoint explícito).
func (uc *SiatUsecase) SolicitarCUIS(ctx context.Context, companyID, posID string) (*CuisResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	company, pointOfSale, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}
	resp, err := uc.credentials.RefreshCuis(ctx, company, pointOfSale)
	if err != nil {
		return nil, err
	}
	return &CuisResultado{Success: resp.Transaccion, Data: resp}, nil
}

type CufdResultado struct {
	Company     *domain.Company     `json:"company"`
	PointOfSale *domain.PointOfSale `json:"pos"`
	Response    *ports.CufdResult   `json:"response"`
}

func (uc *SiatUsecase) SolicitarCUFD(ctx context.Context, companyID, posID string) (*CufdResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	company, pointOfSale, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}
	resp, _, err := uc.credentials.RefreshCufd(ctx, company, pointOfSale)
	if err != nil {
		return nil, err
	}
	return &CufdResultado{Company: company, PointOfSale: pointOfSale, Response: resp}, nil
}

// SetupResultado es la respuesta de POST /setup: credenciales resueltas,
// resultado de la sincronización y readiness final.
type SetupResultado struct {
	RequestID string `json:"requestId,omitempty"`
	// Cuis es la respuesta del SIAT solo cuando se solicitó uno nuevo;
	// nil cuando el punto de venta ya tenía CUIS.
	Cuis       *ports.CuisResult        `json:"cuis,omitempty"`
	Cufd       *domain.Cufd             `json:"cufd"`
	Operations []SincronizacionOpResult `json:"operations"`
	Errors     []SincronizacionOpError  `json:"errors,omitempty"`
	Readiness  *domain.CatalogReadiness `json:"readiness,omitempty"`
}

// Setup orquesta el alta completa de un punto de venta en una llamada:
// CUIS (lazy) → sincronización de catálogos → CUFD (lazy) → readiness.
// Es idempotente: re-ejecutarla reutiliza las credenciales vigentes y
// refresca los catálogos.
func (uc *SiatUsecase) Setup(ctx context.Context, companyID, posID string) (*SetupResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	company, pointOfSale, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}

	out := &SetupResultado{}

	if pointOfSale.Cuis == nil || *pointOfSale.Cuis == "" {
		resp, err := uc.credentials.RefreshCuis(ctx, company, pointOfSale)
		if err != nil {
			return nil, err
		}
		out.Cuis = resp
	}

	syncRes, err := uc.Sincronizar(ctx, companyID, posID, "")
	if err != nil {
		return nil, err
	}
	out.Operations = syncRes.Operations
	out.Errors = syncRes.Errors
	uc.assignActividadPrincipal(companyID, company)

	cufd, err := uc.credentials.EnsureCufd(ctx, company, pointOfSale)
	if err != nil {
		return nil, err
	}
	out.Cufd = cufd

	if readiness, rerr := uc.CatalogReadiness(companyID, posID); rerr == nil {
		out.Readiness = readiness
	}
	return out, nil
}

// assignActividadPrincipal completa la actividad principal de la empresa con
// la que el propio SIAT marca como principal (tipoActividad "P") en el catálogo
// recién sincronizado, o con la única actividad si solo hay una. Nunca
// reemplaza una actividad ya configurada.
func (uc *SiatUsecase) assignActividadPrincipal(companyID string, company *domain.Company) {
	if uc.actividadRepo == nil || uc.companyRepo == nil || company == nil {
		return
	}
	if company.CodigoActividad != nil && strings.TrimSpace(*company.CodigoActividad) != "" {
		return
	}
	items, err := uc.actividadRepo.List(companyID)
	if err != nil || len(items) == 0 {
		return
	}
	principal := ""
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it.TipoActividad), "P") {
			principal = strings.TrimSpace(it.CodigoCaeb)
			break
		}
	}
	if principal == "" && len(items) == 1 {
		principal = strings.TrimSpace(items[0].CodigoCaeb)
	}
	if principal == "" {
		return
	}
	fresh, err := uc.companyRepo.GetByID(companyID)
	if err != nil || fresh == nil {
		return
	}
	if fresh.CodigoActividad != nil && strings.TrimSpace(*fresh.CodigoActividad) != "" {
		company.CodigoActividad = fresh.CodigoActividad
		return
	}
	fresh.CodigoActividad = &principal
	if err := uc.companyRepo.Update(fresh); err != nil {
		slog.Warn("no se pudo asignar la actividad principal sincronizada", "company_id", companyID, "error", err)
		return
	}
	company.CodigoActividad = &principal
}
