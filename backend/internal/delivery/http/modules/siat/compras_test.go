package siat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
)

func TestComprasLifecycleRutasV1(t *testing.T) {
	for _, operation := range []string{"validate", "annul"} {
		t.Run(operation, func(t *testing.T) {
			called := false
			svc := &mockSiatService{
				validarComprasFunc: func(_ context.Context, company, pos string, input usecase.ComprasValidacionInput) (*usecase.ComprasResultado, error) {
					called = true
					if company != "tenant-qa" || pos != "pos-qa" || input.CodigoRecepcion != "RCV" || input.TipoCompra != 2 {
						t.Fatal("contexto/payload de validación incorrecto")
					}
					return &usecase.ComprasResultado{Response: &ports.FiscalPurchaseResult{Transaccion: true, CodigoRecepcion: "RCV"}}, nil
				},
				anularCompraFunc: func(_ context.Context, company, pos string, input usecase.CompraAnulacionInput) (*usecase.ComprasResultado, error) {
					called = true
					if company != "tenant-qa" || pos != "pos-qa" || input.NroFactura != 123 || input.NitProveedor != 1111111010 || input.CodAutorizacion != "AUTH" || input.NroDuiDim != "0" {
						t.Fatal("contexto/payload de anulación incorrecto")
					}
					return &usecase.ComprasResultado{Response: &ports.FiscalPurchaseResult{Transaccion: false, Mensajes: []ports.FiscalMessage{{Codigo: 3235}}}}, nil
				},
			}
			router := chi.NewRouter()
			router.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(deliveryHttp.WithCompanyID(r.Context(), "tenant-qa")))
				})
			})
			router.Route("/v1", NewModule(svc, nil).RegisterV1Routes)
			body := `{"tipoCompra":2,"codigoRecepcion":"RCV"}`
			if operation == "annul" {
				body = `{"tipoCompra":2,"nroFactura":123,"nitProveedor":1111111010,"codAutorizacion":"AUTH","nroDuiDim":"0"}`
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/siat/purchases/pos-qa/"+operation, strings.NewReader(body)))
			if !called || rec.Code != 200 {
				t.Fatalf("ruta incorrecta: HTTP %d %s", rec.Code, rec.Body.String())
			}
			var response struct {
				Response ports.FiscalPurchaseResult `json:"response"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if operation == "annul" && (response.Response.Transaccion || len(response.Response.Mensajes) != 1 || response.Response.Mensajes[0].Codigo != 3235) {
				t.Fatal("se ocultó un rechazo SIAT")
			}
		})
	}
}
