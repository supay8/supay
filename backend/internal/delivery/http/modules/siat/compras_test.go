package siat

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPurchasesOutsideMVPScope(t *testing.T) {
	router := chi.NewRouter()
	module := NewModule(&mockSiatService{}, nil)
	module.RegisterRoutes(router)
	router.Route("/v1", module.RegisterV1Routes)
	for _, path := range []string{"/siat/compras/p", "/siat/compras/c/p", "/v1/siat/purchases/p", "/v1/siat/purchases/p/validate", "/v1/siat/purchases/p/annul"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
		if response.Code != http.StatusNotFound {
			t.Fatalf("%s: expected 404, got %d", path, response.Code)
		}
	}
}
