package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
)

type EventoSignificativoInput struct {
	CodigoMotivoEvento    int    `json:"codigoMotivoEvento"`
	Descripcion           string `json:"descripcion"`
	CufdEvento            string `json:"cufdEvento"`
	FechaHoraInicioEvento string `json:"fechaHoraInicioEvento"`
	FechaHoraFinEvento    string `json:"fechaHoraFinEvento"`
}

type EventoSignificativoResultado struct {
	Company     *domain.Company          `json:"company"`
	PointOfSale *domain.PointOfSale      `json:"pos"`
	Response    *ports.FiscalEventResult `json:"response"`
}

// RegistrarEventoSignificativo coordinates manual registration with the recovery
// worker. Fiscal validity of caller-supplied dates remains the SIN's decision.
func (uc *SiatUsecase) RegistrarEventoSignificativo(ctx context.Context, companyID, posID string, body EventoSignificativoInput) (*EventoSignificativoResultado, error) {
	if uc.recoveryRepository == nil {
		return uc.registerSignificantEvent(ctx, companyID, posID, body)
	}

	target := ports.RecoveryTarget{CompanyID: companyID, PointOfSaleID: posID}
	owner := "manual:" + uuid.NewString()
	claimed, _, err := uc.recoveryRepository.Claim(ctx, target, owner, time.Now(), 2*time.Minute)
	if err != nil {
		return nil, err
	}
	if !claimed {
		return nil, domain.NewConflictError("la recuperación de este punto de venta está en curso; espere el próximo intento")
	}

	result, registrationErr := uc.registerSignificantEvent(ctx, companyID, posID, body)
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	message := ""
	if registrationErr != nil {
		message = registrationErr.Error()
	}
	finishErr := uc.recoveryRepository.Finish(finishCtx, target, owner, time.Now().Add(30*time.Second), message)
	return result, errors.Join(registrationErr, finishErr)
}

func (uc *SiatUsecase) registerSignificantEvent(ctx context.Context, companyID, posID string, body EventoSignificativoInput) (*EventoSignificativoResultado, error) {
	if err := uc.requireService(); err != nil {
		return nil, err
	}
	registration, err := uc.loadSignificantEventContext(companyID, posID)
	if err != nil {
		return nil, err
	}
	request, err := uc.buildSignificantEventRequest(body, registration, time.Now())
	if err != nil {
		return nil, err
	}
	service, err := uc.resolveService(ctx, registration.company.ID)
	if err != nil {
		return nil, err
	}
	if err := uc.closeEventForManualRegistration(ctx, registration.pending, &request); err != nil {
		return nil, err
	}
	result, err := findOrRegisterSignificantEvent(ctx, service, request)
	if err != nil {
		return nil, err
	}
	uc.persistSignificantEventReceipt(registration, request, result)
	return &EventoSignificativoResultado{Company: registration.company, PointOfSale: registration.pos, Response: &result}, nil
}
