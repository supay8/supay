package postgres

import (
	"context"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/google/uuid"
	"sync"
	"testing"
)

func TestWorkspacesAreImmutableAndConcurrentCreationIsIdempotent(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresCompanyRepository(db)
	account := &domain.Company{Sandbox: true, Nit: "900001", BusinessName: "Account", Ambiente: domain.EnvironmentPiloto}
	if err := repo.Create(account); err != nil {
		t.Fatal(err)
	}
	user := &models.User{ID: uuid.NewString(), Name: "Owner", Email: uuid.NewString() + "@example.test", PasswordHash: "unused", IsActive: true}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.UserTenant{UserID: user.ID, TenantID: account.ID, Role: "owner"}).Error; err != nil {
		t.Fatal(err)
	}
	uc := usecase.NewCompanyUsecase(repo, nil, nil)
	const n = 6
	results := make(chan *domain.Company, n)
	failures := make(chan error, n)
	var group sync.WaitGroup
	for range n {
		group.Add(1)
		go func() {
			defer group.Done()
			c, e := uc.CreateWorkspace(context.Background(), account.ID, usecase.RegisterCompanyRequest{Nit: "800001"})
			results <- c
			failures <- e
		}()
	}
	group.Wait()
	close(results)
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	id := ""
	for c := range results {
		if id != "" && id != c.ID {
			t.Fatal("duplicate live workspaces")
		}
		id = c.ID
		if c.Sandbox || c.WorkspaceAccountID != account.ID {
			t.Fatalf("bad identity: %+v", c)
		}
	}
	if err := db.Model(&models.Company{}).Where("id = ?", id).Update("sandbox", true).Error; err == nil {
		t.Fatal("database allowed workspace mode mutation")
	}
	memberships := NewPostgresAuthRepository(db)
	allowed, err := memberships.HasCompanyAccess(user.ID, id)
	if err != nil || !allowed {
		t.Fatalf("child workspace not authorized: %v %v", allowed, err)
	}
	companies, err := memberships.ListCompanies(user.ID)
	if err != nil || len(companies) != 2 {
		t.Fatalf("workspaces=%d err=%v", len(companies), err)
	}
	other := uuid.NewString()
	allowed, err = memberships.HasCompanyAccess(other, id)
	if err != nil || allowed {
		t.Fatal("unrelated user gained workspace access")
	}
	store := NewSandboxStore(db)
	// Real tenants must never acquire simulated external state, even via SQL.
	if err := db.Exec("INSERT INTO sandbox_records(tenant_id,kind,key,data) VALUES (?,'document','test','{}')", id).Error; err == nil {
		t.Fatal("real workspace accepted sandbox state")
	}
	if _, err := store.GetSandboxRecord(context.Background(), id, "document", "test"); err == nil {
		t.Fatal("sandbox state leaked to live")
	}
}

func TestCloudMembershipIncludesWorkspacesWithoutGrantingLocalIdentity(t *testing.T) {
	db := newTestDB(t)
	org := cloudOrganization(t, db)
	user := uuid.NewString()
	if err := db.Exec("INSERT INTO auth.users(id,name,email) VALUES (?,?,?)", user, "Cloud", uuid.NewString()+"@example.test").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO auth.members(id,organization_id,user_id,role) VALUES (?,?,?,'owner')", uuid.NewString(), org, user).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresCompanyRepository(db)
	root := &domain.Company{Nit: "800002", BusinessName: "Cloud", AuthOrganizationID: org, Ambiente: domain.EnvironmentPiloto}
	if err := repo.Create(root); err != nil {
		t.Fatal(err)
	}
	child, err := usecase.NewCompanyUsecase(repo, nil, nil).CreateWorkspace(context.Background(), root.ID, usecase.RegisterCompanyRequest{Sandbox: true})
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := NewBetterAuthMembershipRepository(db).HasCompanyAccess(user, child.ID)
	if err != nil || !allowed {
		t.Fatalf("cloud child access: %v %v", allowed, err)
	}
	allowed, err = NewPostgresAuthRepository(db).HasCompanyAccess(user, child.ID)
	if err != nil || allowed {
		t.Fatal("cloud identity was authorized as a local JWT identity")
	}
	if err := db.Exec("DELETE FROM auth.members WHERE user_id = ?", user).Error; err != nil {
		t.Fatal(err)
	}
	allowed, err = NewBetterAuthMembershipRepository(db).HasCompanyAccess(user, child.ID)
	if err != nil || allowed {
		t.Fatal("revoked member retained sandbox access")
	}
}
