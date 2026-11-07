package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/observability"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestDiagnosticResponseAndLogsShareReferenceWithoutLeakingCause(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(observability.NewRedactingHandler(slog.NewJSONHandler(&logs, nil))))
	defer slog.SetDefault(previous)
	w := httptest.NewRecorder()
	w.Header().Set("X-Request-ID", "trace-test-42")
	cause := fmt.Errorf("query password=never-public: %w", &pgconn.PgError{Code: "42703", Message: "secret SQL and customer data"})
	RespondErrorWithInvoiceID(w, cause, "invoice-42")
	var response errorEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	b := response.Error
	if w.Code != 500 || b.Reason != "DATABASE_SCHEMA_MISMATCH" || b.RequestID != "trace-test-42" || b.InvoiceID != "invoice-42" || !strings.Contains(b.Message, "estructura") {
		t.Fatalf("missing diagnosis: %s", w.Body.String())
	}
	for _, secret := range []string{"never-public", "secret SQL", "customer data"} {
		if strings.Contains(w.Body.String()+logs.String(), secret) {
			t.Fatalf("leaked cause: %s", secret)
		}
	}
	for _, fact := range []string{"trace-test-42", "42703", "pgconn.PgError", "failure_fingerprint"} {
		if !strings.Contains(logs.String(), fact) {
			t.Fatalf("missing safe log diagnostic %s: %s", fact, logs.String())
		}
	}
}

func TestContextualErrorPreservesSemanticStatusAndAction(t *testing.T) {
	cause := domain.NewConflictError("catalog not ready")
	err := &domain.OperationError{Cause: cause, Reason: "CATALOG_NOT_READY", Operation: "invoice.create", Field: "catalogs.actividades", Message: "El catálogo de actividades está vencido.", Action: "Sincronice las actividades del punto de venta."}
	if !errors.Is(err, cause) {
		t.Fatal("lost cause")
	}
	w := httptest.NewRecorder()
	RespondError(w, fmt.Errorf("wrapped: %w", err))
	var response errorEnvelope
	_ = json.Unmarshal(w.Body.Bytes(), &response)
	if w.Code != 409 || response.Error.Code != CodeConflict || response.Error.Reason != "CATALOG_NOT_READY" || response.Error.Action != err.Action || response.Error.Field != err.Field {
		t.Fatalf("lost structured context: %s", w.Body.String())
	}
}

func TestDeadlineAndDuplicateHaveDistinctDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		reason string
	}{{context.DeadlineExceeded, 504, "OPERATION_TIMEOUT"}, {&pgconn.PgError{Code: "23505"}, 409, "DUPLICATE_RECORD"}} {
		status, body := classifyError(tc.err)
		if status != tc.status || body.Reason != tc.reason {
			t.Fatalf("%v: %d %+v", tc.err, status, body)
		}
	}
}

func TestPanicReturnsJSONProblemWithRequestReference(t *testing.T) {
	handler := RecoverErrors(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("password=private") }))
	rec := httptest.NewRecorder()
	rec.Header().Set("X-Request-ID", "panic-trace")
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	var response errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if rec.Code != 500 || response.Error.RequestID != "panic-trace" || strings.Contains(rec.Body.String(), "private") {
		t.Fatalf("nonstandard recovery: %s", rec.Body.String())
	}
}
