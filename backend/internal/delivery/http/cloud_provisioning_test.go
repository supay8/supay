package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brandsrx/supay/internal/config"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/usecase"
)

type provisioningVerifier struct{ reject bool }

func (v provisioningVerifier) VerifyServiceIdentity(_ context.Context, token, audience, account string) error {
	if v.reject || token != "signed" || audience != "https://api.example.com" || account != "supay-cloud@project.iam.gserviceaccount.com" {
		return errors.New("invalid")
	}
	return nil
}

type provisioningFake struct {
	calls   int
	created bool
	err     error
}

func (f *provisioningFake) ProvisionCloudCompany(_ context.Context, req usecase.BootstrapCompanyRequest) (usecase.BootstrapCompanyResponse, bool, error) {
	f.calls++
	return usecase.BootstrapCompanyResponse{Company: &domain.Company{ID: "tenant", Nit: req.Nit, AuthOrganizationID: req.AuthOrganizationID}}, f.created, f.err
}
func TestCloudProvisioningAuthenticatesBeforeAccessingCompany(t *testing.T) {
	for _, tc := range []struct {
		name, header, body string
		reject             bool
		want               int
	}{
		{"missing identity", "", `{}`, false, 401},
		{"old shared secret", "secret", `{}`, false, 401},
		{"invalid identity", "Bearer signed", `{}`, true, 401},
		{"unknown fields", "Bearer signed", `{"auth_organization_id":"org","nit":"1","business_name":"company","owner":true}`, false, 400},
		{"trailing json", "Bearer signed", `{} {}`, false, 400},
		{"oversized", "Bearer signed", `{"business_name":"` + strings.Repeat("a", 17000) + `"}`, false, 400},
		{"valid", "Bearer signed", `{"auth_organization_id":"org","nit":"1","business_name":"company","ambiente":"PILOTO","modalidad":1}`, false, 201},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &provisioningFake{created: true}
			handler := NewCloudProvisioningHandler(service, provisioningVerifier{tc.reject}, "https://api.example.com", "supay-cloud@project.iam.gserviceaccount.com")
			req := httptest.NewRequest(http.MethodPost, "/v1/internal/companies", strings.NewReader(tc.body))
			req.Header.Set("Authorization", tc.header)
			rec := httptest.NewRecorder()
			handler(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if tc.want != 201 && service.calls != 0 {
				t.Fatal("unauthorized or invalid request reached provisioning")
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("response may be cached")
			}
		})
	}
}
func TestCloudProvisioningRouteIsCloudOnlyAndMetricsArePrivateByDefault(t *testing.T) {
	t.Setenv("GO_ENV", "test")
	for _, mode := range []string{"cloud", "selfhosted"} {
		service := &provisioningFake{}
		handler := NewCloudProvisioningHandler(service, provisioningVerifier{}, "https://api.example.com", "supay-cloud@project.iam.gserviceaccount.com")
		router := NewRouter(config.Config{DeploymentMode: mode}, nil, nil, AuthOptions{CloudProvisioning: handler})
		req := httptest.NewRequest(http.MethodPost, "/v1/internal/companies", strings.NewReader(`{}`))
		req.Header.Set("Authorization", "Bearer signed")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		want := 200
		if mode == "selfhosted" {
			want = 404
		}
		if rec.Code != want {
			t.Fatalf("%s status=%d", mode, rec.Code)
		}
		for _, path := range []string{"/metrics", "/v1/metrics"} {
			rec = httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			want = 200
			if mode == "cloud" {
				want = 404
			}
			if rec.Code != want {
				t.Fatalf("%s %s status=%d", mode, path, rec.Code)
			}
		}
	}
}
