package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/brandsrx/supay/internal/domain"
)

func TestLiveFixturesRequireExplicitOptIn(t *testing.T) {
	t.Setenv("SIAT_HOMOLOGATION_LIVE", "")
	if _, err := run(request{}); err == nil {
		t.Fatal("no debe acceder a API ni BD sin habilitación explícita")
	}
}

func TestFixtureAuthorizationRequiresPilotAdminMembership(t *testing.T) {
	for _, tc := range []struct {
		name, role, company string
		environment         domain.SiatEnvironment
		allowed             bool
	}{
		{"pilot owner", "owner", "company", domain.EnvironmentPiloto, true},
		{"pilot admin", "admin", "company", domain.EnvironmentPiloto, true},
		{"production owner", "owner", "company", domain.EnvironmentProduccion, false},
		{"other company", "owner", "other", domain.EnvironmentPiloto, false},
		{"viewer", "viewer", "company", domain.EnvironmentPiloto, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/auth/companies" || r.Header.Get("Authorization") != "Bearer private-test-token" {
					t.Error("la autorización debe comprobar la sesión contra la API")
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{
					"company": domain.Company{ID: tc.company, Ambiente: tc.environment}, "role": tc.role,
				}}})
			}))
			defer server.Close()
			err := authorize(context.Background(), request{BaseURL: server.URL, AccessToken: "private-test-token", CompanyID: "company"})
			if (err == nil) != tc.allowed {
				t.Fatalf("allowed=%v, err=%v", tc.allowed, err)
			}
		})
	}
}
