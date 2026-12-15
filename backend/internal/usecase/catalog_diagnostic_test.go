package usecase

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
)

type diagnosticSyncStates struct{ states []*domain.CatalogSyncState }

func (s diagnosticSyncStates) List(string, string) ([]*domain.CatalogSyncState, error) {
	return s.states, nil
}
func (s diagnosticSyncStates) Upsert(domain.CatalogSyncState) error { return nil }

type diagnosticCertRepo struct {
	cert *domain.Certificate
	err  error
}

func (r diagnosticCertRepo) Create(*domain.Certificate) error            { return nil }
func (r diagnosticCertRepo) GetByID(string) (*domain.Certificate, error) { return r.cert, r.err }
func (r diagnosticCertRepo) GetActiveByCompany(string) (*domain.Certificate, error) {
	return r.cert, r.err
}
func (r diagnosticCertRepo) ListByCompany(string) ([]*domain.Certificate, error) { return nil, nil }
func (r diagnosticCertRepo) Update(*domain.Certificate) error                    { return nil }
func (r diagnosticCertRepo) Delete(string) error                                 { return nil }

func TestCatalogReadinessReportsCertificateState(t *testing.T) {
	future := time.Now().Add(24 * time.Hour)
	past := time.Now().Add(-time.Hour)
	for _, tc := range []struct {
		name string
		cert *domain.Certificate
		err  error
		want string
	}{
		{"missing", nil, domain.ErrNotFound, "certificate"},
		{"inactive", &domain.Certificate{Status: domain.CertificateExpired, NotAfter: future}, nil, "certificate"},
		{"expired", &domain.Certificate{Status: domain.CertificateActive, NotAfter: past}, nil, "certificate_expired"},
		{"active", &domain.Certificate{Status: domain.CertificateActive, NotAfter: future}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc := &SiatUsecase{syncStateRepo: diagnosticSyncStates{}, certificateRepo: diagnosticCertRepo{cert: tc.cert, err: tc.err}}
			readiness, err := uc.CatalogReadiness("company", "pos")
			if err != nil {
				t.Fatal(err)
			}
			found := ""
			for _, item := range readiness.Missing {
				if item == "certificate" || item == "certificate_expired" {
					found = item
				}
			}
			if found != tc.want {
				t.Fatalf("missing=%v, se esperaba %q", readiness.Missing, tc.want)
			}
		})
	}
}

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
		err := uc.ensureCatalogReadiness("company", "pos", false)
		var diagnostic *domain.OperationError
		if !errors.As(err, &diagnostic) || diagnostic.Reason != "CATALOG_NOT_READY" || !strings.Contains(diagnostic.Message, tc.want) || diagnostic.Field != "catalogs.actividades" {
			t.Fatalf("missing %s: %v", tc.want, err)
		}
	}
}

// Solo una empresa real en modalidad electrónica firma; el sandbox simula el
// SIAT y la modalidad computarizada no usa firma digital.
func TestCatalogReadinessRequiresCertificateOnlyWhenSigning(t *testing.T) {
	for _, tc := range []struct {
		name    string
		company domain.Company
		want    bool
	}{
		{"sandbox", domain.Company{ID: "company", Sandbox: true, Modalidad: 1}, false},
		{"computarizada", domain.Company{ID: "company", Modalidad: 2}, false},
		{"electronica", domain.Company{ID: "company", Modalidad: 1}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			company := tc.company
			uc := &SiatUsecase{syncStateRepo: diagnosticSyncStates{}, certificateRepo: diagnosticCertRepo{err: domain.ErrNotFound}, companyRepo: &stubCompanyRepo{company: &company}}
			readiness, err := uc.CatalogReadiness("company", "pos")
			if err != nil {
				t.Fatal(err)
			}
			got := false
			for _, item := range readiness.Missing {
				got = got || item == "certificate"
			}
			if got != tc.want {
				t.Fatalf("missing=%v, certificado requerido=%v", readiness.Missing, tc.want)
			}
		})
	}
}
