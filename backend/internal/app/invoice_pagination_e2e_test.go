package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/testutil"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Exercises the actual TypeScript host, HTTP router and PostgreSQL together.
// No fiscal operations or external services are called.
func TestInvoicePaginationThroughDashboardHTTPClient(t *testing.T) {
	dsn := os.Getenv("PAGINATION_E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("PAGINATION_E2E_DATABASE_URL requires a disposable database")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	_, file, _, _ := runtime.Caller(0)
	frontend := filepath.Clean(filepath.Join(filepath.Dir(file), "../../../frontend"))
	db, err := gorm.Open(pgdriver.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	testutil.LockPostgres(t, pool)
	var name string
	db.Raw("SELECT current_database()").Scan(&name)
	if !strings.HasPrefix(name, "supay_pagination_") {
		t.Fatal("requires disposable supay_pagination_* database")
	}
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	a, err := NewSelfHostedApp(selfHostedConfig(t), WithDatabase(db))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	company := &domain.Company{Nit: fmt.Sprintf("%d", time.Now().UnixNano()%10000000000), BusinessName: "Pagination fixture", Ambiente: domain.EnvironmentPiloto}
	if err := a.companyRepo.Create(company); err != nil {
		t.Fatal(err)
	}
	pos := &domain.PointOfSale{CompanyId: company.ID, Name: "Fixture", Description: "Fixture", IsActive: true}
	if err := a.pointOfSaleRepo.Create(pos); err != nil {
		t.Fatal(err)
	}
	customer := &domain.Customer{CompanyId: company.ID, DocumentType: "CI", DocumentNumber: "1234567", Name: "Cliente histórico", CodigoCliente: "fixture-customer"}
	if err := a.customerRepo.Create(customer); err != nil {
		t.Fatal(err)
	}
	cufd := models.Cufd{TenantId: company.ID, PointOfSaleId: pos.ID, Cufd: "LOCAL-FIXTURE", Direccion: "Fixture", CodigoControl: "LOCAL", ValidFrom: time.Now().Add(-time.Hour), ValidTo: time.Now().Add(time.Hour), Active: true}
	if err := db.Create(&cufd).Error; err != nil {
		t.Fatal(err)
	}
	statuses := []models.InvoiceStatus{models.StatusSending, models.StatusPending, models.StatusRejected}
	rows := make([]models.Invoice, 1001)
	for i := range rows {
		rows[i] = models.Invoice{CompanyId: company.ID, PointOfSaleId: pos.ID, CustomerId: customer.ID, CufdId: cufd.ID, CustomerName: customer.Name, CustomerCode: customer.CodigoCliente, CustomerDocumentType: models.DocCI, CustomerDocumentNumber: customer.DocumentNumber, InvoiceNumber: i + 1, IssueDate: time.Now().Add(time.Duration(i) * time.Second), Status: statuses[i%3]}
	}
	if err := db.CreateInBatches(&rows, 100).Error; err != nil {
		t.Fatal(err)
	}
	key, _, err := a.apiKeyUsecase.Generate(company.ID, "pagination-test")
	if err != nil {
		t.Fatal(err)
	}
	var invoiceRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/invoices" {
			invoiceRequests.Add(1)
		}
		a.router.ServeHTTP(w, r)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "tests/invoice-pagination-e2e.mjs")
	cmd.Dir = frontend
	cmd.Env = append(os.Environ(), "SUPAY_PAGINATION_TEST_URL="+server.URL, "SUPAY_PAGINATION_TEST_KEY="+key, "SUPAY_PAGINATION_TEST_TENANT="+company.ID)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dashboard client: %v\n%s", err, output)
	}
	if got := invoiceRequests.Load(); got != 5 {
		t.Fatalf("got %d invoice requests, want 5 bounded reads", got)
	}
	t.Log(strings.TrimSpace(string(output)))
}
