package postgres

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	authn "github.com/brandsrx/supay/internal/auth"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func cloudOrganization(t *testing.T, db *gorm.DB) string {
	t.Helper()
	id := uuid.NewString()
	if err := db.Exec("INSERT INTO auth.organizations(id,name,slug) VALUES (?, ?, ?)", id, "Cloud Test", id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}
func cloudRequest(org, nit string) usecase.BootstrapCompanyRequest {
	return usecase.BootstrapCompanyRequest{RegisterCompanyRequest: usecase.RegisterCompanyRequest{AuthOrganizationID: org, Nit: nit, BusinessName: "Cloud Test", Ambiente: domain.EnvironmentPiloto}}
}
func provisioningUsecase(db *gorm.DB, hasher ports.SecretHasher) *usecase.ApiKeyUsecase {
	return usecase.NewApiKeyUsecase(NewPostgresCompanyRepository(db), NewPostgresApiKeyRepository(db), NewCompanyBootstrap(db), hasher)
}
func TestCloudProvisioningConcurrentRetriesCreateOneTenantAndKey(t *testing.T) {
	db := newTestDB(t)
	org := cloudOrganization(t, db)
	uc := provisioningUsecase(db, authn.BcryptHasher{})
	const count = 8
	type result struct {
		response usecase.BootstrapCompanyResponse
		created  bool
		err      error
	}
	results := make(chan result, count)
	var group sync.WaitGroup
	for i := 0; i < count; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			id := org
			if i%2 == 0 {
				id = strings.ToUpper(id)
			}
			r, c, e := uc.ProvisionCloudCompany(context.Background(), cloudRequest(id, "990000001"))
			results <- result{r, c, e}
		}(i)
	}
	group.Wait()
	close(results)
	tenantID := ""
	createdCount := 0
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		if tenantID == "" {
			tenantID = r.response.Company.ID
		}
		if tenantID != r.response.Company.ID {
			t.Fatal("duplicate tenant")
		}
		if r.created {
			createdCount++
			if r.response.APIKey == "" {
				t.Fatal("first key missing")
			}
		} else if r.response.APIKey != "" {
			t.Fatal("plaintext key replayed")
		}
	}
	if createdCount != 1 {
		t.Fatalf("created=%d", createdCount)
	}
	var keys int64
	if err := db.Table("api_keys").Where("tenant_id = ?", tenantID).Count(&keys).Error; err != nil {
		t.Fatal(err)
	}
	if keys != 1 {
		t.Fatalf("keys=%d", keys)
	}
	if _, _, err := uc.ProvisionCloudCompany(context.Background(), cloudRequest(org, "990000002")); err == nil {
		t.Fatal("organization rebound to another NIT")
	}
	other := cloudOrganization(t, db)
	if _, _, err := uc.ProvisionCloudCompany(context.Background(), cloudRequest(other, "990000001")); err == nil {
		t.Fatal("NIT captured by another organization")
	}
	if err := db.Table("tenants").Where("id = ?", tenantID).Update("is_active", false).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := uc.ProvisionCloudCompany(context.Background(), cloudRequest(org, "990000001")); err == nil {
		t.Fatal("disabled tenant reactivated")
	}
}

type failingProvisioningHasher struct{}

func (failingProvisioningHasher) Hash(string) (string, error) { return "", errors.New("hash failure") }
func (failingProvisioningHasher) Verify(string, string) bool  { return false }

func TestCloudProvisioningRollsBackAndRequiresExistingOrganization(t *testing.T) {
	db := newTestDB(t)
	org := cloudOrganization(t, db)
	uc := provisioningUsecase(db, failingProvisioningHasher{})
	if _, created, err := uc.ProvisionCloudCompany(context.Background(), cloudRequest(org, "990000003")); err == nil || created {
		t.Fatal("failed key generation committed")
	}
	var tenants int64
	if err := db.Table("tenants").Where("auth_organization_id = ?", org).Count(&tenants).Error; err != nil {
		t.Fatal(err)
	}
	if tenants != 0 {
		t.Fatal("orphan tenant after rollback")
	}
	uc = provisioningUsecase(db, authn.BcryptHasher{})
	if _, _, err := uc.ProvisionCloudCompany(context.Background(), cloudRequest(uuid.NewString(), "990000003")); err == nil {
		t.Fatal("missing identity organization accepted")
	}
	if _, _, err := uc.ProvisionCloudCompany(context.Background(), cloudRequest("", "990000003")); err == nil {
		t.Fatal("missing organization accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := uc.ProvisionCloudCompany(ctx, cloudRequest(org, "990000003")); err == nil {
		t.Fatal("cancelled request committed")
	}
}
