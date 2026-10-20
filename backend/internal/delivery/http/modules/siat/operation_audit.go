package siat

import (
	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
)

func auditFilter(r *http.Request) domain.OperationAuditFilter {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return domain.OperationAuditFilter{PointOfSaleID: q.Get("posId"), EventID: q.Get("eventId"), Type: q.Get("type"), Status: q.Get("status"), Query: q.Get("q"), Limit: limit, Offset: offset}
}
func (h *handler) listBatchAudit(w http.ResponseWriter, r *http.Request) {
	tenant, ok := authenticatedCompany(w, r)
	if !ok {
		return
	}
	f := auditFilter(r)
	items, total, err := h.siatUC.ListBatchAudit(r.Context(), tenant, f)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.RespondList(w, items, int(total), f.Limit, f.Offset)
}
func (h *handler) getBatchAudit(w http.ResponseWriter, r *http.Request) {
	tenant, ok := authenticatedCompany(w, r)
	if !ok {
		return
	}
	item, err := h.siatUC.GetBatchAudit(r.Context(), tenant, chi.URLParam(r, "batchId"))
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, item)
}
func (h *handler) listContingencyAudit(w http.ResponseWriter, r *http.Request) {
	tenant, ok := authenticatedCompany(w, r)
	if !ok {
		return
	}
	f := auditFilter(r)
	items, total, err := h.siatUC.ListContingencyAudit(r.Context(), tenant, f)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.RespondList(w, items, int(total), f.Limit, f.Offset)
}
func (h *handler) getContingencyAudit(w http.ResponseWriter, r *http.Request) {
	tenant, ok := authenticatedCompany(w, r)
	if !ok {
		return
	}
	item, err := h.siatUC.GetContingencyAudit(r.Context(), tenant, chi.URLParam(r, "eventId"))
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, item)
}
