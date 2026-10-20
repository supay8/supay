package http

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type usageSink struct {
	entries []domain.APIRequest
	err     error
}

func (s *usageSink) RecordAPIRequest(ctx context.Context, entry *domain.APIRequest) error {
	if _, ok := ctx.Deadline(); !ok {
		panic("usage writes need a deadline")
	}
	s.entries = append(s.entries, *entry)
	return s.err
}
func TestAPIUsageRecordsAuthenticatedKeyWithoutSecretsAndLinksEmission(t *testing.T) {
	old := verifyAPIKey
	verifyAPIKey = func(string, string) bool { return true }
	defer func() { verifyAPIKey = old }()
	lookup := &fakeApiKeyLookup{key: &models.ApiKey{ID: "11111111-1111-4111-8111-111111111111", CompanyId: "22222222-2222-4222-8222-222222222222", KeyPrefix: "sup_test_abc", KeyHash: "HASH_SECRET", IsActive: true}}
	for _, tc := range []struct {
		name, path, method string
		status             int
		panic              bool
	}{
		{"emission", "/v1/invoices/emit?email=PRIVATE_EMAIL", "POST", 200, false},
		{"client error", "/v1/invoices/33333333-3333-4333-8333-333333333333?token=PRIVATE_QUERY", "GET", 422, false},
		{"server panic", "/v1/invoices/33333333-3333-4333-8333-333333333333", "GET", 500, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sink := &usageSink{err: errors.New("telemetry unavailable")}
			router := chi.NewRouter()
			router.Use(middleware.RequestID, RequestIDHeader, middleware.Recoverer)
			router.Group(func(r chi.Router) {
				r.Use(TenantAccessMiddleware(lookup, fakeTokenVerifier{userID: "human"}, fakeMembershipLookup{allowed: true}, sink))
				handler := func(w http.ResponseWriter, r *http.Request) {
					if id, ok := APIKeyIDFromContext(r.Context()); !ok || id != lookup.key.ID {
						t.Fatal("key context missing")
					}
					if tc.panic {
						panic("application error")
					}
					if tc.method == "POST" {
						w.Header().Set("Location", "/v1/invoices/33333333-3333-4333-8333-333333333333")
					}
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte("PRIVATE_BODY"))
				}
				r.Post("/v1/invoices/emit", handler)
				r.Get("/v1/invoices/{id}", handler)
			})
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("PRIVATE_REQUEST_BODY"))
			req.Header.Set("X-API-Key", "sup_test_abc_PRIVATESECRET")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status || len(sink.entries) != 1 {
				t.Fatalf("status=%d entries=%v", rec.Code, sink.entries)
			}
			e := sink.entries[0]
			if e.CompanyID != lookup.key.CompanyId || e.APIKeyID != lookup.key.ID || e.Status != tc.status || e.ResourceID == nil || e.ResourceType != "invoice" || e.RequestID == "" || rec.Header().Get("X-Request-ID") != e.RequestID {
				t.Fatalf("entry=%+v", e)
			}
			serialized, _ := json.Marshal(e)
			if strings.Contains(string(serialized), "PRIVATE") || strings.Contains(string(serialized), "HASH_SECRET") || strings.Contains(e.Route, "33333333") {
				t.Fatalf("private data leaked: %s", serialized)
			}
		})
	}
}
func TestAPIUsageDoesNotCountDashboardSessionsOrUnknownCredentials(t *testing.T) {
	sink := &usageSink{}
	handler := TenantAccessMiddleware(nil, fakeTokenVerifier{userID: "human"}, fakeMembershipLookup{allowed: true}, sink)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, kind := range []string{"jwt", "invalid key"} {
		req := httptest.NewRequest("GET", "/v1/invoices", nil)
		if kind == "jwt" {
			req.Header.Set("Authorization", "Bearer HUMAN_SESSION")
			req.Header.Set("X-Company-ID", "company")
		} else {
			req.Header.Set("X-API-Key", "sup_test_x_INVALID")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if len(sink.entries) != 0 {
			t.Fatal("dashboard or invalid credential counted as integration usage")
		}
	}
}
