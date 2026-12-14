package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/repository/postgres"
	"github.com/brandsrx/supay/internal/testutil"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Uses a disposable database; proves tenant isolation through the production router.
func TestSandboxWorkspaceEndToEnd(t *testing.T) {
	dsn := os.Getenv("SANDBOX_E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("SANDBOX_E2E_DATABASE_URL requires a disposable database")
	}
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
	if !strings.HasPrefix(name, "supay_sandbox_") {
		t.Fatal("requires disposable supay_sandbox_* database")
	}
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	cfg := selfHostedConfig(t)
	a, err := NewSelfHostedApp(cfg, WithDatabase(db))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	handler := a.router
	token := ""
	companyID := ""
	call := func(method, path string, body any, key string, expected int) []byte {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "/v1"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-API-Key", key)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Company-ID", companyID)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, expected, w.Body.String())
		}
		return w.Body.Bytes()
	}
	decode := func(data []byte, out any) {
		t.Helper()
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: %v", data, err)
		}
	}
	var auth struct{ AccessToken string }
	decode(call("POST", "/auth/signup", map[string]string{"name": "Sandbox E2E", "email": fmt.Sprintf("sandbox-%d@example.test", time.Now().UnixNano()), "password": "fixture-password"}, "", 201), &auth)
	token = auth.AccessToken
	var sandbox domain.Company
	decode(call("POST", "/auth/sandbox", map[string]any{}, "", 200), &sandbox)
	companyID = sandbox.ID
	if !sandbox.Sandbox || sandbox.Nit == "" || sandbox.WorkspaceAccountID != sandbox.ID {
		t.Fatalf("sandbox identity: %+v", sandbox)
	}
	var sameSandbox domain.Company
	decode(call("POST", "/auth/sandbox", map[string]any{}, "", 200), &sameSandbox)
	if sameSandbox.ID != sandbox.ID {
		t.Fatalf("personal sandbox changed between requests: %s != %s", sameSandbox.ID, sandbox.ID)
	}
	call("POST", "/auth/companies", map[string]any{"businessName": "Empresa", "sandbox": true}, "", 400)
	call("POST", "/companies/"+sandbox.ID+"/workspaces", map[string]any{"sandbox": true}, "", 400)
	var live domain.Company
	decode(call("POST", "/auth/companies", map[string]any{"businessName": "Empresa fiscal", "sandbox": false, "nit": fmt.Sprintf("88%d", os.Getpid())}, "", 201), &live)
	if live.Sandbox || live.ID == sandbox.ID || live.WorkspaceAccountID != live.ID {
		t.Fatalf("live identity: %+v", live)
	}
	call("PATCH", "/companies/"+sandbox.ID, map[string]any{"sandbox": false}, "", 409)
	var branch domain.Branch
	decode(call("POST", "/branches", map[string]any{"codigoSucursal": 0, "name": "Prueba"}, "", 201), &branch)
	var pos domain.PointOfSale
	decode(call("POST", "/pos", map[string]any{"branchId": branch.ID, "name": "Caja", "description": "Sandbox"}, "", 201), &pos)
	call("POST", "/siat/setup/"+pos.ID, map[string]any{}, "", 200)
	var testKey struct{ APIKey string }
	decode(call("POST", "/companies/"+sandbox.ID+"/api-keys", map[string]string{"name": "Test"}, "", 201), &testKey)
	if !strings.HasPrefix(testKey.APIKey, "sup_test_") {
		t.Fatal("sandbox key has wrong mode")
	}
	companyID = live.ID
	var liveKey struct{ APIKey string }
	decode(call("POST", "/companies/"+live.ID+"/api-keys", map[string]string{"name": "Live"}, "", 201), &liveKey)
	if !strings.HasPrefix(liveKey.APIKey, "sup_live_") {
		t.Fatal("live key has wrong mode")
	}
	companyID = sandbox.ID
	input := map[string]any{"posId": pos.ID, "customer": map[string]any{"documentType": "ci", "documentNumber": "1234567", "name": "Cliente", "email": "test-recipient@example.test"}, "items": []map[string]any{{"sku": "DEMO", "description": "Producto de prueba", "quantity": 1, "price": 100, "codigoActividad": "101010", "codigoProductoSin": 5113100, "unidadMedida": 58}}}
	var invoice struct {
		ID     string
		Status string
		Cuf    string
	}
	decode(call("POST", "/invoices/emit", input, testKey.APIKey, 200), &invoice)
	if invoice.Status != "ACCEPTED" || invoice.Cuf == "" {
		t.Fatalf("invoice: %+v", invoice)
	}
	var notifications int64
	if err := db.Table("invoice_email_notifications").Where("invoice_id = ?", invoice.ID).Count(&notifications).Error; err != nil || notifications != 0 {
		t.Fatalf("sandbox queued a real email: count=%d err=%v", notifications, err)
	}
	call("GET", "/invoices/"+invoice.ID, nil, liveKey.APIKey, 404)
	xml := call("GET", "/invoices/"+invoice.ID+"/xml", nil, testKey.APIKey, 200)
	if !bytes.Contains(xml, []byte("facturaElectronicaCompraVenta")) {
		t.Fatalf("XML differs from real sector builder: %s", xml)
	}
	pdf := call("GET", "/invoices/"+invoice.ID+"/pdf", nil, testKey.APIKey, 200)
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("invalid PDF")
	}
	call("POST", "/invoices/"+invoice.ID+"/annul", map[string]any{"codigoMotivo": 1}, testKey.APIKey, 200)
	svc, err := a.siatProvider.GetForCompany(context.Background(), sandbox.ID)
	if err != nil {
		t.Fatal(err)
	}
	state, err := svc.VerifyStatus(context.Background(), ports.FiscalDocumentQuery{Cuf: invoice.Cuf})
	if err != nil || state.CodigoEstado != 905 {
		t.Fatalf("durable annulment: %+v %v", state, err)
	}
	call("POST", "/invoices/"+invoice.ID+"/annul/revert", map[string]any{}, testKey.APIKey, 200)
	call("GET", "/companies/"+sandbox.ID+"/workspaces", nil, testKey.APIKey, 403)
	call("PATCH", "/companies/"+sandbox.ID, map[string]any{"sandboxScenario": "rejected"}, "", 200)
	call("POST", "/invoices/emit", input, testKey.APIKey, 422)
	call("GET", "/branches/"+branch.ID, nil, liveKey.APIKey, 404)
	call("GET", "/pos/"+pos.ID, nil, liveKey.APIKey, 404)
	call("POST", "/pos", map[string]any{"branchId": branch.ID, "name": "Cross", "description": "Cross"}, liveKey.APIKey, 404)
	call("PATCH", "/companies/"+live.ID, map[string]any{"sandboxScenario": "rejected"}, liveKey.APIKey, 400)

	// Backend resolves a fresh simulator per call, preserving external state in PostgreSQL.
	store := postgres.NewSandboxStore(db)
	record, err := store.GetSandboxRecord(context.Background(), sandbox.ID, "document", invoice.Cuf)
	if err != nil || record.State != 908 {
		t.Fatalf("state: %+v %v", record, err)
	}
}
