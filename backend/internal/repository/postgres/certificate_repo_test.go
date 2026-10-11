package postgres

import (
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
)

func TestCertificateRepositoryWithoutRenewedFromColumn(t *testing.T) {
	db := newTestDB(t).Begin()
	if db.Error != nil {
		t.Fatal(db.Error)
	}
	t.Cleanup(func() { db.Rollback() })
	// Some deployed schemas removed this unused column. Keep the test's
	// schema change transactional so other repository tests are unaffected.
	if err := db.Exec("ALTER TABLE certificates DROP COLUMN IF EXISTS renewed_from").Error; err != nil {
		t.Fatal(err)
	}
	f := seedFixture(t, db)
	repo := NewPostgresCertificateRepository(db)
	cert := &domain.Certificate{
		CompanyId: f.companyID, Name: "principal", Type: "P12",
		Status:    domain.CertificateActive,
		NotBefore: time.Now(), NotAfter: time.Now().Add(365 * 24 * time.Hour),
		EncryptedP12Password: "encrypted-password",
	}
	if err := repo.Create(cert); err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	cert.P12StorageRef = "companies/test/cert.p12.enc"
	if err := repo.Update(cert); err != nil {
		t.Fatalf("persist storage reference: %v", err)
	}
	got, err := repo.GetActiveByCompany(f.companyID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != cert.ID || got.P12StorageRef != cert.P12StorageRef || got.EncryptedP12Password != cert.EncryptedP12Password {
		t.Fatalf("certificate material did not round-trip: %+v", got)
	}
	if err := repo.Delete(cert.ID); err != nil {
		t.Fatal(err)
	}
	got, err = repo.GetByID(cert.ID)
	if err != nil || got.Status != domain.CertificateRevoked {
		t.Fatalf("certificate revocation: %+v, %v", got, err)
	}
}
