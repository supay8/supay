package siat

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/go-chi/chi/v5"
)

func TestOperationAuditRoutesAreTenantScoped(t *testing.T) {
	calls := 0
	svc := &mockSiatService{
		listBatchAuditFunc: func(_ context.Context, tenant string, f domain.OperationAuditFilter) ([]domain.BatchAudit, int64, error) {
			calls++
			if tenant != "comp-1" || f.Limit != 100 {
				t.Fatalf("tenant=%s filter=%+v", tenant, f)
			}
			return []domain.BatchAudit{{ID: "batch", ReceptionCode: "receipt", Status: domain.PackageStatusAccepted}}, 1, nil
		},
		getBatchAuditFunc: func(_ context.Context, tenant, id string) (*domain.BatchAuditDetail, error) {
			calls++
			if tenant != "comp-1" || id != "batch" {
				t.Fatal("wrong identity")
			}
			return &domain.BatchAuditDetail{Batch: domain.BatchAudit{ID: id}}, nil
		},
		listContingencyAuditFunc: func(_ context.Context, tenant string, f domain.OperationAuditFilter) ([]domain.ContingencyAudit, int64, error) {
			calls++
			if tenant != "comp-1" {
				t.Fatal("wrong tenant")
			}
			return []domain.ContingencyAudit{}, 0, nil
		},
		getContingencyAuditFunc: func(_ context.Context, tenant, id string) (*domain.ContingencyAuditDetail, error) {
			calls++
			if tenant != "comp-1" || id != "event" {
				t.Fatal("wrong identity")
			}
			return &domain.ContingencyAuditDetail{}, nil
		},
	}
	for _, authenticated := range []bool{false, true} {
		r := chi.NewRouter()
		if authenticated {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(deliveryHttp.WithCompanyID(r.Context(), "comp-1")))
				})
			})
		}
		NewModule(svc, nil).RegisterV1Routes(r)
		for _, path := range []string{"/siat/batches?limit=500", "/siat/batches/batch", "/siat/contingencies", "/siat/contingencies/event"} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			want := http.StatusUnauthorized
			if authenticated {
				want = http.StatusOK
			}
			if rec.Code != want {
				t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
			}
		}
		if authenticated {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/siat/batches?companyId=other", nil))
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "FORBIDDEN") {
				t.Fatalf("status=%d", rec.Code)
			}
		}
	}
	if calls != 4 {
		t.Fatalf("unauthorized audit reached the repository: calls=%d", calls)
	}
}
