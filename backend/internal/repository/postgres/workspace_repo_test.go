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

func TestLegacySandboxWorkspaceIsHiddenAndCannotCreatePerCompanySandbox(t *testing.T) {
	db := newTestDB(t)
	repo := &PostgresCompanyRepository{db: db}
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
	memberships := NewPostgresAuthRepository(db)
	allowed, err := memberships.HasCompanyAccess(user.ID, account.ID)
	if err != nil || allowed {
		t.Fatalf("legacy sandbox remained accessible: %v %v", allowed, err)
	}
	companies, err := memberships.ListCompanies(user.ID)
	if err != nil || len(companies) != 0 {
		t.Fatalf("legacy sandbox visible in company list: %d err=%v", len(companies), err)
	}
	if _, err := repo.GetByID(account.ID); err != nil {
		t.Fatalf("legacy sandbox data was removed: %v", err)
	}
	_, err = usecase.NewCompanyUsecase(repo, nil, nil).CreateWorkspace(context.Background(), account.ID, usecase.RegisterCompanyRequest{Sandbox: true})
	if err == nil {
		t.Fatal("legacy workspace API allowed a per-company sandbox")
	}
}

func TestCloudMembershipIncludesPersonalSandboxWithoutGrantingLocalIdentity(t *testing.T) {
	db := newTestDB(t)
	org := cloudOrganization(t, db)
	user := uuid.NewString()
	if err := db.Exec("INSERT INTO auth.users(id,name,email) VALUES (?,?,?)", user, "Cloud", uuid.NewString()+"@example.test").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO auth.members(id,organization_id,user_id,role) VALUES (?,?,?,'owner')", uuid.NewString(), org, user).Error; err != nil {
		t.Fatal(err)
	}
	repo := &PostgresCompanyRepository{db: db}
	root := &domain.Company{Nit: "800002", BusinessName: "Cloud", AuthOrganizationID: org, Ambiente: domain.EnvironmentPiloto}
	if err := repo.Create(root); err != nil {
		t.Fatal(err)
	}
	legacySandbox, err := repo.EnsureWorkspace(context.Background(), root.ID, &domain.Company{
		Sandbox:      true,
		Nit:          "800004",
		BusinessName: "Legacy sandbox",
		Ambiente:     domain.EnvironmentPiloto,
	})
	if err != nil {
		t.Fatal(err)
	}
	allowed, err := NewBetterAuthMembershipRepository(db).HasCompanyAccess(user, root.ID)
	if err != nil || !allowed {
		t.Fatalf("cloud company access: %v %v", allowed, err)
	}
	allowed, err = NewBetterAuthMembershipRepository(db).HasCompanyAccess(user, legacySandbox.ID)
	if err != nil || allowed {
		t.Fatal("legacy per-company sandbox remained accessible")
	}
	allowed, err = NewPostgresAuthRepository(db).HasCompanyAccess(user, root.ID)
	if err != nil || allowed {
		t.Fatal("cloud identity was authorized as a local JWT identity")
	}
	if err := db.Exec("DELETE FROM auth.members WHERE user_id = ?", user).Error; err != nil {
		t.Fatal(err)
	}
	allowed, err = NewBetterAuthMembershipRepository(db).HasCompanyAccess(user, root.ID)
	if err != nil || allowed {
		t.Fatal("revoked member retained company access")
	}

	if err := db.Exec("INSERT INTO auth.members(id,organization_id,user_id,role) VALUES (?,?,?,'owner')", uuid.NewString(), org, user).Error; err != nil {
		t.Fatal(err)
	}
	sandbox, err := usecase.NewCompanyUsecase(repo, nil, nil).GetOrCreatePersonalSandbox(context.Background(), "better_auth", user)
	if err != nil {
		t.Fatal(err)
	}
	allowed, err = NewBetterAuthMembershipRepository(db).HasCompanyAccess(user, sandbox.ID)
	if err != nil || !allowed {
		t.Fatalf("personal cloud sandbox access: %v %v", allowed, err)
	}
	allowed, err = NewPostgresAuthRepository(db).HasCompanyAccess(user, sandbox.ID)
	if err != nil || allowed {
		t.Fatal("cloud sandbox identity was authorized as a local JWT identity")
	}
}

func TestPersonalSandboxIsUniquePerUserAndIsolated(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresCompanyRepository(db)
	user := &models.User{ID: uuid.NewString(), Name: "Owner", Email: uuid.NewString() + "@example.test", PasswordHash: "unused", IsActive: true}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	other := &models.User{ID: uuid.NewString(), Name: "Other", Email: uuid.NewString() + "@example.test", PasswordHash: "unused", IsActive: true}
	if err := db.Create(other).Error; err != nil {
		t.Fatal(err)
	}

	uc := usecase.NewCompanyUsecase(repo, nil, nil)
	const n = 6
	type result struct {
		company *domain.Company
		err     error
	}
	results := make(chan result, n)
	var group sync.WaitGroup
	for range n {
		group.Add(1)
		go func() {
			defer group.Done()
			company, err := uc.GetOrCreatePersonalSandbox(context.Background(), "jwt", user.ID)
			results <- result{company, err}
		}()
	}
	group.Wait()
	close(results)
	firstID := ""
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if firstID != "" && result.company.ID != firstID {
			t.Fatal("concurrent requests created multiple personal sandboxes")
		}
		firstID = result.company.ID
	}
	first, err := uc.GetOrCreatePersonalSandbox(context.Background(), "jwt", user.ID)
	if err != nil || first.ID != firstID {
		t.Fatalf("same user sandbox changed: first=%s got=%v err=%v", firstID, first, err)
	}
	secondUser, err := uc.GetOrCreatePersonalSandbox(context.Background(), "jwt", other.ID)
	if err != nil || secondUser.ID == first.ID {
		t.Fatalf("users shared a sandbox: first=%s second=%v err=%v", first.ID, secondUser, err)
	}

	localMemberships := NewPostgresAuthRepository(db)
	allowed, err := localMemberships.HasCompanyAccess(user.ID, first.ID)
	if err != nil || !allowed {
		t.Fatalf("owner cannot access personal sandbox: %v %v", allowed, err)
	}
	allowed, err = localMemberships.HasCompanyAccess(other.ID, first.ID)
	if err != nil || allowed {
		t.Fatal("another user gained access to the personal sandbox")
	}
	if !first.Sandbox || first.WorkspaceAccountID != first.ID {
		t.Fatalf("personal sandbox identity: %+v", first)
	}
}
