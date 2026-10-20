package usecase

import (
	"errors"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type EventCufdInfo struct {
	ID        string    `json:"id"`
	Cufd      string    `json:"cufd"`
	ValidFrom time.Time `json:"validFrom"`
	ValidTo   time.Time `json:"validTo"`
	Active    bool      `json:"active"`
}

type EventContext struct {
	CurrentCufd *EventCufdInfo                   `json:"currentCufd"`
	EventCufd   *EventCufdInfo                   `json:"eventCufd"`
	Event       *domain.ContingencyEvent         `json:"event"`
	Invoices    *domain.ContingencyInvoiceWindow `json:"invoices"`
}

func eventCufdInfo(cufd *domain.Cufd) *EventCufdInfo {
	if cufd == nil {
		return nil
	}
	return &EventCufdInfo{ID: cufd.ID, Cufd: cufd.Cufd, ValidFrom: cufd.ValidFrom, ValidTo: cufd.ValidTo, Active: cufd.Active}
}

// GetEventContext is read-only; viewing a form must never rotate credentials.
func (uc *SiatUsecase) GetEventContext(companyID, posID string) (*EventContext, error) {
	_, pos, err := uc.LoadCompanyAndPointOfSale(companyID, posID)
	if err != nil {
		return nil, err
	}
	current, err := uc.cufdRepo.GetActiveByPos(pos.ID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	result := &EventContext{CurrentCufd: eventCufdInfo(current)}
	if uc.contingencyRepo == nil {
		return result, nil
	}
	event, err := uc.contingencyRepo.GetLatestByPointOfSale(pos.ID)
	if errors.Is(err, domain.ErrNotFound) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	if event == nil || event.IsSynced {
		return result, nil
	}
	result.Event = event
	if reader, ok := uc.contingencyRepo.(ports.ContingencyInvoiceWindowReader); ok {
		result.Invoices, err = reader.GetInvoiceWindow(companyID, event.ID)
		if err != nil {
			return nil, err
		}
	}
	if event.CufdID != nil {
		historical, err := historicalContingencyCufd(uc.cufdRepo, event)
		if err != nil {
			return nil, err
		}
		result.EventCufd = eventCufdInfo(historical)
	}
	return result, nil
}
