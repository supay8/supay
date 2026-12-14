package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/testutil"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestSandboxDashboardFlow reproduce lo que hace el panel en el sandbox
// personal (mismos endpoints y payloads que sandbox-page.tsx) y exige que todo
// funcione sin NIT, token SIAT ni certificado digital.
func TestSandboxDashboardFlow(t *testing.T) {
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
	a, err := NewSelfHostedApp(selfHostedConfig(t), WithDatabase(db))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	token, companyID := "", ""
	call := func(method, path string, body any, key string, expected int) []byte {
		t.Helper()
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		req := httptest.NewRequest(method, "/v1"+path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("X-API-Key", key)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
			if companyID != "" {
				req.Header.Set("X-Company-ID", companyID)
			}
		}
		w := httptest.NewRecorder()
		a.router.ServeHTTP(w, req)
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
	decode(call("POST", "/auth/signup", map[string]string{"name": "Dev", "email": fmt.Sprintf("dev-%d@example.test", time.Now().UnixNano()), "password": "fixture-password"}, "", 201), &auth)
	token = auth.AccessToken
	var sandbox struct {
		ID      string
		Sandbox bool
	}
	decode(call("POST", "/auth/sandbox", nil, "", 200), &sandbox)
	if !sandbox.Sandbox {
		t.Fatal("el sandbox personal debe ser sandbox")
	}
	companyID = sandbox.ID

	// «Preparar datos de prueba» (sandbox-page.tsx); el host envía camelCase.
	var branch struct{ ID string }
	decode(call("POST", "/branches", map[string]any{"companyId": companyID, "codigoSucursal": 0, "name": "Casa matriz de prueba"}, "", 201), &branch)
	var pos struct{ ID string }
	decode(call("POST", "/pos", map[string]any{"branchId": branch.ID, "name": "Caja de prueba", "description": "Integración sandbox", "tipoPuntoVenta": 2}, "", 201), &pos)
	call("POST", "/siat/setup/"+pos.ID, nil, "", 200)

	// El sandbox no requiere credenciales fiscales: ninguna verificación de
	// requisitos debe pedir certificado.
	var readiness struct {
		Ready   bool
		Missing []string
	}
	decode(call("GET", "/companies/"+companyID+"/catalogs/readiness?posId="+pos.ID, nil, "", 200), &readiness)
	if !readiness.Ready || len(readiness.Missing) > 0 {
		t.Fatalf("readiness del sandbox incompleto: %+v", readiness)
	}

	var key struct{ APIKey string }
	decode(call("POST", "/companies/"+companyID+"/api-keys", map[string]string{"name": "Test"}, "", 201), &key)

	// Payload literal del ejemplo «Envía tu primera factura».
	payload := map[string]any{
		"posId":    pos.ID,
		"sector":   "1",
		"customer": map[string]any{"documentType": "ci", "documentNumber": "1234567", "name": "Cliente de prueba"},
		"items": []map[string]any{{
			"description": "Producto de prueba", "quantity": 1, "price": 100, "sku": "DEMO-001",
			"codigoProductoSin": 5113100, "codigoActividad": "101010", "unidadMedida": 58,
		}},
		"payment": map[string]any{"methodCode": 1, "currencyCode": 1, "exchangeRate": 1},
	}
	var invoice struct {
		ID, Status, Cuf string
	}
	decode(call("POST", "/invoices/emit", payload, key.APIKey, 200), &invoice)
	if invoice.Status != "ACCEPTED" || invoice.Cuf == "" {
		t.Fatalf("emisión sandbox: %+v", invoice)
	}
	// El panel (sesión) también emite y consulta en el sandbox.
	call("POST", "/invoices/emit", payload, "", 200)
	call("GET", "/invoices/"+invoice.ID+"/siat-status", nil, key.APIKey, 200)
	call("POST", "/invoices/"+invoice.ID+"/annul", map[string]any{"codigoMotivo": 1}, key.APIKey, 200)
	call("POST", "/invoices/"+invoice.ID+"/annul/revert", nil, key.APIKey, 200)
}
