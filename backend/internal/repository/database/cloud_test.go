package database

import (
	"testing"
)

func TestCloudDatabaseRequiresTLSWithoutPlaintextFallback(t *testing.T) {
	for _, mode := range []string{"disable", "allow", "prefer", "require", "verify-ca", "verify-full"} {
		err := validateCloudTLS("postgres://user:secret@db.example.com/db?sslmode=" + mode)
		wantOK := mode == "require" || mode == "verify-ca" || mode == "verify-full"
		if (err == nil) != wantOK {
			t.Fatalf("%s err=%v", mode, err)
		}
	}
}
func TestNeonMigrationUsesDirectConnection(t *testing.T) {
	direct := "postgres://user:secret@ep-supay.sa-east-1.aws.neon.tech/db?sslmode=require"
	pooled := "postgres://user:secret@ep-supay-pooler.sa-east-1.aws.neon.tech/db?sslmode=require"
	if err := ValidateMigrationConnection(direct, "cloud"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMigrationConnection(pooled, "cloud"); err == nil {
		t.Fatal("migration pooler accepted")
	}
	if err := ValidateMigrationConnection(pooled, " CLOUD "); err == nil {
		t.Fatal("deployment mode normalization bypassed direct migration requirement")
	}
	if err := ValidateMigrationConnection("postgres://localhost/db?sslmode=disable", "selfhosted"); err != nil {
		t.Fatal(err)
	}
}
