package apiusage

import (
	delivery "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"
	"time"
)

type Module struct{ service *usecase.APIUsageService }

func NewModule(service *usecase.APIUsageService) *Module { return &Module{service: service} }
func (*Module) PathPrefix() string                       { return "/api" }
func (m *Module) RegisterRoutes(r chi.Router) {
	r.Get("/usage", m.overview)
	r.Get("/requests", m.requests)
}
func filter(r *http.Request) (domain.APIUsageFilter, error) {
	q := r.URL.Query()
	f := domain.APIUsageFilter{Range: q.Get("range"), APIKeyID: q.Get("keyId"), Status: q.Get("status"), Method: q.Get("method"), Query: q.Get("q"), Limit: 25}
	var err error
	if q.Has("limit") {
		f.Limit, err = strconv.Atoi(q.Get("limit"))
		if err != nil {
			return f, domain.NewBadRequestError("limit inválido")
		}
	}
	if q.Has("offset") {
		f.Offset, err = strconv.Atoi(q.Get("offset"))
		if err != nil {
			return f, domain.NewBadRequestError("offset inválido")
		}
	}
	return usecase.NormalizeAPIUsageFilter(f, time.Now())
}
func (m *Module) overview(w http.ResponseWriter, r *http.Request) {
	company, ok := delivery.CompanyIDFromContext(r.Context())
	if !ok {
		delivery.WriteErrorBody(w, 401, delivery.CodeUnauthorized, "sesión requerida")
		return
	}
	f, err := filter(r)
	if err != nil {
		delivery.RespondError(w, err)
		return
	}
	out, err := m.service.Overview(r.Context(), company, f)
	if err != nil {
		delivery.RespondError(w, err)
		return
	}
	delivery.WriteJSON(w, 200, out)
}
func (m *Module) requests(w http.ResponseWriter, r *http.Request) {
	company, ok := delivery.CompanyIDFromContext(r.Context())
	if !ok {
		delivery.WriteErrorBody(w, 401, delivery.CodeUnauthorized, "sesión requerida")
		return
	}
	f, err := filter(r)
	if err != nil {
		delivery.RespondError(w, err)
		return
	}
	items, total, err := m.service.Requests(r.Context(), company, f)
	if err != nil {
		delivery.RespondError(w, err)
		return
	}
	delivery.RespondList(w, items, int(total), f.Limit, f.Offset)
}
