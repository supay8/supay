package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/brandsrx/supay/internal/config"
	delivery "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/delivery/http/modules"
	"github.com/brandsrx/supay/internal/delivery/http/modules/apiusage"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
)

type usageProbe struct{}

func (usageProbe) PathPrefix() string { return "/usage-probe" }
func (usageProbe) RegisterRoutes(r chi.Router) {
	r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(422) })
}

type usageHuman struct{}

func (usageHuman) VerifyAccessToken(string) (string, error)      { return "human", nil }
func (usageHuman) HasCompanyAccess(string, string) (bool, error) { return true, nil }

func TestAPIUsageLiveRequestPersistsAndDashboardReadsDoNotCount(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	plain := "sup_test_probe_longsecret"
	hash, err := HashKey(plain)
	if err != nil {
		t.Fatal(err)
	}
	key := &domain.ApiKey{CompanyId: f.companyID, Name: "Integration", KeyPrefix: "sup_test_probe", KeyHash: hash, IsActive: true, Scopes: []string{"read", "write"}}
	keys := NewPostgresApiKeyRepository(db)
	if err := keys.Create(key); err != nil {
		t.Fatal(err)
	}
	usage := NewPostgresAPIUsageRepository(db)
	delivery.SetVerifyAPIKey(VerifyKey)
	router := delivery.NewRouter(config.Config{DeploymentMode: "test"}, []modules.Module{usageProbe{}, apiusage.NewModule(usecase.NewAPIUsageService(usage))}, keys, delivery.AuthOptions{Tokens: usageHuman{}, Memberships: usageHuman{}, APIUsage: usage})
	r := httptest.NewRequest("GET", "/v1/usage-probe/anything?secret=SHOULD_NOT_STORE", nil)
	r.Header.Set("X-API-Key", plain)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, r)
	if response.Code != 422 || response.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response=%d", response.Code)
	}
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest("GET", "/v1/api/usage", nil)
		r.Header.Set("Authorization", "Bearer human")
		r.Header.Set("X-Company-ID", f.companyID)
		got := httptest.NewRecorder()
		router.ServeHTTP(got, r)
		var body struct {
			Totals struct{ Requests, ClientErrors int64 }
			Keys   []struct{ ID, Name, Prefix string }
		}
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if got.Code != 200 || body.Totals.Requests != 1 || body.Totals.ClientErrors != 1 || len(body.Keys) != 1 || body.Keys[0].ID != key.ID {
			t.Fatalf("status=%d body=%s", got.Code, got.Body.String())
		}
	}
	var entry domain.APIRequest
	if err := db.First(&entry, "tenant_id=?", f.companyID).Error; err != nil {
		t.Fatal(err)
	}
	if entry.Route != "/v1/usage-probe/{id}" || entry.RequestID != response.Header().Get("X-Request-ID") || entry.Status != 422 {
		t.Fatalf("entry=%+v", entry)
	}
}
