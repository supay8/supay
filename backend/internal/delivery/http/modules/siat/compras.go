package siat

import (
	"net/http"

	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
)

func (h *handler) validarCompras(w http.ResponseWriter, r *http.Request) {
	companyID, ok := authenticatedCompany(w, r)
	if !ok {
		return
	}
	var body usecase.ComprasValidacionInput
	if !h.decodeBody(w, r, &body) {
		return
	}
	res, err := h.siatUC.ValidarCompras(r.Context(), companyID, chi.URLParam(r, "posId"), body)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, map[string]any{"response": res.Response})
}

func (h *handler) anularCompra(w http.ResponseWriter, r *http.Request) {
	companyID, ok := authenticatedCompany(w, r)
	if !ok {
		return
	}
	var body usecase.CompraAnulacionInput
	if !h.decodeBody(w, r, &body) {
		return
	}
	res, err := h.siatUC.AnularCompra(r.Context(), companyID, chi.URLParam(r, "posId"), body)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, map[string]any{"response": res.Response})
}
