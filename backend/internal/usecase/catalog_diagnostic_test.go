package usecase

import (
	"errors"
	"github.com/brandsrx/supay/internal/domain"
	"strings"
	"testing"
	"time"
)

type diagnosticSyncStates struct{ states []*domain.CatalogSyncState }

func (s diagnosticSyncStates) List(string, string) ([]*domain.CatalogSyncState, error) {
	return s.states, nil
}
func (s diagnosticSyncStates) Upsert(domain.CatalogSyncState) error { return nil }
func TestCatalogReadinessExplainsMissingFailedAndExpiredSync(t *testing.T) {
	expired := time.Now().Add(-25 * time.Hour)
	for _, tc := range []struct {
		state *domain.CatalogSyncState
		want  string
	}{
		{nil, "no se ha sincronizado"},
		{&domain.CatalogSyncState{Operation: "actividades", Status: "FAILED"}, "último intento"},
		{&domain.CatalogSyncState{Operation: "actividades", Status: "EMPTY"}, "no obtuvo registros"},
		{&domain.CatalogSyncState{Operation: "actividades", Status: "SUCCESS", SyncedAt: &expired}, "más de 24 horas"},
	} {
		uc := &InvoiceUsecase{}
		stub := diagnosticSyncStates{}
		if tc.state != nil {
			stub.states = []*domain.CatalogSyncState{tc.state}
		}
		uc.syncStateRepo = stub
		err := uc.ensureCatalogReadiness("company", "pos")
		var diagnostic *domain.OperationError
		if !errors.As(err, &diagnostic) || diagnostic.Reason != "CATALOG_NOT_READY" || !strings.Contains(diagnostic.Message, tc.want) || diagnostic.Field != "catalogs.actividades" {
			t.Fatalf("missing %s: %v", tc.want, err)
		}
	}
}
