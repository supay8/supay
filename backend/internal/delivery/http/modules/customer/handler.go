package customer

import (
	"net/http"

	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
)

type handler struct {
	uc *usecase.CustomerUsecase
}

func newHandler(uc *usecase.CustomerUsecase) *handler {
	return &handler{uc: uc}
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	companyID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return
	}
	list, err := h.uc.List(companyID)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.RespondList(w, list, len(list), 0, 0)
}

func (h *handler) getByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	c, err := h.uc.GetByID(id)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	companyID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return
	}
	if c.CompanyId != companyID {
		deliveryHttp.RespondNotFound(w, "cliente no encontrado")
		return
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, c)
}
