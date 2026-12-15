package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/usecase"
	goSiat "github.com/supay8/go-siat"
	"gorm.io/gorm"
)

func TestClassifyError(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
		wantDetails int
	}{
		{
			name:        "bad request tipado",
			err:         domain.NewBadRequestError("el nit es obligatorio"),
			wantStatus:  http.StatusBadRequest,
			wantCode:    CodeValidation,
			wantMessage: "el nit es obligatorio",
		},
		{
			name:        "not found tipado",
			err:         domain.NewNotFoundError("empresa no encontrada"),
			wantStatus:  http.StatusNotFound,
			wantCode:    CodeNotFound,
			wantMessage: "empresa no encontrada",
		},
		{
			name:        "conflict tipado",
			err:         domain.NewConflictError("no hay un cufd vigente"),
			wantStatus:  http.StatusConflict,
			wantCode:    CodeConflict,
			wantMessage: "no hay un cufd vigente",
		},
		{
			name:       "conflicto centinela de dominio (dependencias de POS)",
			err:        domain.ErrPointOfSaleHasDependencies,
			wantStatus: http.StatusConflict,
			wantCode:   CodeConflict,
		},
		{
			name:       "gorm not found",
			err:        gorm.ErrRecordNotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   CodeNotFound,
		},
		{
			name:       "siat no disponible",
			err:        usecase.ErrSiatNoDisponible,
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   CodeSiatUnavailable,
		},
		{
			name: "rechazo del siat con detalles",
			err: &usecase.EmissionRejectedError{
				CodigoEstado: 902,
				Mensajes: []ports.FiscalMessage{
					{Codigo: 926, Descripcion: "CUF duplicado"},
					{Codigo: 931, Descripcion: "sector no soportado"},
				},
			},
			wantStatus:  http.StatusUnprocessableEntity,
			wantCode:    CodeSiatRejected,
			wantDetails: 2,
		},
		{
			name:        "error no tipado es interno y no filtra detalle",
			err:         errors.New("sql: connection refused"),
			wantStatus:  http.StatusInternalServerError,
			wantCode:    CodeInternal,
			wantMessage: "error interno del servidor",
		},
		{
			name:        "error tipado envuelto se desenreda",
			err:         fmt.Errorf("emisión: %w", domain.NewBadRequestError("dato inválido")),
			wantStatus:  http.StatusBadRequest,
			wantCode:    CodeValidation,
			wantMessage: "emisión: dato inválido",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := classifyError(tc.err)
			if status != tc.wantStatus {
				t.Fatalf("status=%d, se esperaba %d", status, tc.wantStatus)
			}
			if body.Code != tc.wantCode {
				t.Fatalf("code=%q, se esperaba %q", body.Code, tc.wantCode)
			}
			if tc.wantMessage != "" && body.Message != tc.wantMessage {
				t.Fatalf("message=%q, se esperaba %q", body.Message, tc.wantMessage)
			}
			if len(body.Details) != tc.wantDetails {
				t.Fatalf("details=%d, se esperaban %d", len(body.Details), tc.wantDetails)
			}
		})
	}
}

func TestRespondErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	RespondError(rec, domain.NewBadRequestError("el sku es obligatorio"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("json inválido: %v", err)
	}
	if env.Error.Code != CodeValidation || env.Error.Field != "items[].sku" {
		t.Fatalf("clasificación inesperada: %+v", env.Error)
	}
	if len(env.Error.Suggestions) == 0 || env.Error.Action == "" {
		t.Fatalf("el error no enseña cómo recuperarse: %+v", env.Error)
	}
}

func TestRespondErrorSiatRejectedConDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	RespondError(rec, &usecase.EmissionRejectedError{
		Mensajes: []ports.FiscalMessage{{Codigo: 926, Descripcion: "CUF duplicado"}},
	})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d", rec.Code)
	}
	var env struct {
		Error struct {
			Code    string `json:"code"`
			Details []struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("json inválido: %v", err)
	}
	if env.Error.Code != CodeSiatRejected || len(env.Error.Details) != 1 {
		t.Fatalf("envelope inesperado: %+v", env)
	}
	if env.Error.Details[0].Code != 926 || env.Error.Details[0].Message != "CUF duplicado" {
		t.Fatalf("detail inesperado: %+v", env.Error.Details[0])
	}
}

func TestRespondErrorInternoNoFiltroDetalle(t *testing.T) {
	rec := httptest.NewRecorder()
	RespondError(rec, errors.New("panic en repositorio: SELECT * FROM..."))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "SELECT") {
		t.Fatalf("el cuerpo filtró detalle interno: %s", rec.Body.String())
	}
}

func TestRespondErrorSiatRejectedSinMensajesConservaEstado(t *testing.T) {
	rec := httptest.NewRecorder()
	RespondErrorWithInvoiceID(rec, &usecase.EmissionRejectedError{CodigoEstado: -1}, "invoice-1")
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusUnprocessableEntity || env.Error.InvoiceID != "invoice-1" || env.Error.Code != CodeSiatRejected {
		t.Fatalf("respuesta inesperada: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(env.Error.Details) != 1 || env.Error.Details[0].Code != -1 || env.Error.Details[0].Message != "El SIAT no devolvió una descripción del rechazo." {
		t.Fatalf("falta diagnostico SIAT: %+v", env.Error.Details)
	}
}

func TestRespondList(t *testing.T) {
	t.Run("slice nil se serializa como lista vacía", func(t *testing.T) {
		rec := httptest.NewRecorder()
		var items []*domain.Customer // nil
		RespondList(rec, items, 0, 0, 0)
		want := `{"items":[],"total":0}`
		if got := strings.TrimSpace(rec.Body.String()); got != want {
			t.Fatalf("body=%s, se esperaba %s", got, want)
		}
	})

	t.Run("listado paginado incluye limit y offset", func(t *testing.T) {
		rec := httptest.NewRecorder()
		RespondList(rec, []int{1, 2}, 10, 2, 4)
		var body struct {
			Items  []int `json:"items"`
			Total  int   `json:"total"`
			Limit  int   `json:"limit"`
			Offset int   `json:"offset"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("json inválido: %v", err)
		}
		if body.Total != 10 || body.Limit != 2 || body.Offset != 4 || len(body.Items) != 2 {
			t.Fatalf("envelope inesperado: %+v", body)
		}
	})
}

func TestTenantMiddlewareEnvelope(t *testing.T) {
	oldVerify := verifyAPIKey
	verifyAPIKey = func(plain, hash string) bool { return plain == "sup_live_abc_xxxxxxxx" }
	defer func() { verifyAPIKey = oldVerify }()

	lookup := &fakeApiKeyLookup{
		key: &models.ApiKey{
			ID:        "key-1",
			CompanyId: "comp-1",
			KeyPrefix: "sup_live_abc",
			KeyHash:   "hash",
			IsActive:  true,
		},
	}
	handler := TenantMiddleware(lookup)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("sin key", func(t *testing.T) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d", rec.Code)
		}
		var env errorEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("json inválido: %v", err)
		}
		if env.Error.Code != CodeUnauthorized || env.Error.Field != "X-API-Key" || env.Error.Action == "" {
			t.Fatalf("body=%s", strings.TrimSpace(rec.Body.String()))
		}
	})

	t.Run("key válida pasa", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-API-Key", "sup_live_abc_xxxxxxxx")
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestSINTokenFaultHasTargetedNonRetryableDiagnostic(t *testing.T) {
	err := &domain.OperationError{Cause: goSiat.NewAuthError("API KEY NO VALIDO"), Reason: "SIAT_AUTH_REJECTED", Operation: "tipoMoneda", Field: "tokenDelegado", Message: "El SIAT rechazó el token delegado: API KEY NO VALIDO.", Action: "Actualice el token delegado de la empresa."}
	status, body := classifyError(err)
	body = enrichError(status, body)
	if status != http.StatusBadGateway || body.Code != CodeSiatUnavailable || body.Reason != "SIAT_AUTH_REJECTED" || body.Retryable || body.Field != "tokenDelegado" || body.Operation != "tipoMoneda" || !strings.Contains(body.Message, "API KEY NO VALIDO") {
		t.Fatalf("incorrect upstream authentication diagnostic: status=%d body=%+v", status, body)
	}
	encoded, _ := json.Marshal(body)
	if strings.Contains(string(encoded), "contingencia") || strings.Contains(string(encoded), "X-API-Key") || strings.Contains(string(encoded), "Bearer") {
		t.Fatalf("SIN authentication was confused with contingency or application authentication: %s", encoded)
	}
}

func TestSiatRejectionExposesSIATReason(t *testing.T) {
	t.Run("token rechazado en CUIS", func(t *testing.T) {
		siatErr := goSiat.NewAuthError("el SIAT rechazó las credenciales: API KEY NO VALIDO")
		siatErr.Details = map[string]any{"faultstring": "API KEY NO VALIDO"}
		status, body := classifyError(fmt.Errorf("siat cuis: %w", siatErr))
		body = enrichError(status, body)
		if status != http.StatusBadGateway || body.Reason != "SIAT_AUTH_REJECTED" || body.Field != "tokenDelegado" || body.Retryable || !strings.Contains(body.Message, "API KEY NO VALIDO") {
			t.Fatalf("status=%d body=%+v", status, body)
		}
	})
	t.Run("mensajes del SIAT llegan como detalles", func(t *testing.T) {
		siatErr := goSiat.NewSiatError(904, "[904] CUIS INVALIDO")
		siatErr.Mensajes = []goSiat.MensajeServicio{{Codigo: 904, Descripcion: "CUIS INVALIDO"}}
		status, body := classifyError(fmt.Errorf("siat cufd: %w", siatErr))
		if status != http.StatusBadGateway || body.Code != CodeSiatRejected || len(body.Details) != 1 || body.Details[0].Code != 904 || !strings.Contains(body.Message, "904") {
			t.Fatalf("status=%d body=%+v", status, body)
		}
	})
}
