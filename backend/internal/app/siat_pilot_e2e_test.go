package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/config"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/testutil"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// TestSiatPilotEndToEnd recorre el flujo fiscal completo de una empresa real
// contra el SIAT piloto, a través del router de producción:
//
//	registro → empresa → token delegado → certificado → sucursal/POS →
//	setup (CUIS, catálogos, CUFD) → emisión → estado SIAT → XML/PDF →
//	anulación (905) → reversión (907/908).
//
// Requiere:
//
//	SIAT_PILOT_E2E_DATABASE_URL  base desechable cuyo nombre empiece con supay_e2e_
//	SIAT_PILOT_E2E_ENV           archivo KEY=VALUE con SIAT_NIT, SIAT_TOKEN,
//	                             SIAT_CODIGO_SISTEMA, SIAT_P12_PATH, SIAT_P12_PASSWORD
//	                             (opcional SIAT_BASE_URL, SIAT_MODALIDAD)
//
// Las credenciales nunca se escriben en el repositorio.
func TestSiatPilotEndToEnd(t *testing.T) {
	dsn := os.Getenv("SIAT_PILOT_E2E_DATABASE_URL")
	envPath := os.Getenv("SIAT_PILOT_E2E_ENV")
	if dsn == "" || envPath == "" {
		t.Skip("SIAT_PILOT_E2E_DATABASE_URL y SIAT_PILOT_E2E_ENV son obligatorios para el e2e contra el SIAT piloto")
	}
	env := readEnvFile(t, envPath)
	for _, key := range []string{"SIAT_NIT", "SIAT_TOKEN", "SIAT_CODIGO_SISTEMA", "SIAT_P12_PATH", "SIAT_P12_PASSWORD"} {
		if env[key] == "" {
			t.Fatalf("%s falta en %s", key, envPath)
		}
	}
	p12Path := env["SIAT_P12_PATH"]
	if !filepath.IsAbs(p12Path) {
		p12Path = filepath.Join(filepath.Dir(envPath), p12Path)
	}
	p12, err := os.ReadFile(p12Path)
	if err != nil {
		t.Fatalf("certificado P12: %v", err)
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
	if !strings.HasPrefix(name, "supay_e2e_") {
		t.Fatal("requiere una base desechable supay_e2e_*")
	}
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}

	cfg := selfHostedConfig(t)
	cfg.EncryptionKey = strings.Repeat("k", 32)
	baseURL := env["SIAT_BASE_URL"]
	if baseURL == "" {
		baseURL = "https://pilotosiatservicios.impuestos.gob.bo/v2"
	}
	modalidad := 1
	if env["SIAT_MODALIDAD"] == "2" {
		modalidad = 2
	}
	cfg.SiatInfra = config.SiatInfraConfig{BaseURL: baseURL, CodigoAmbiente: 2, CodigoSistema: env["SIAT_CODIGO_SISTEMA"], Timeout: 60 * time.Second, Modalidad: modalidad}
	cfg.SiatModalidad = modalidad
	a, err := NewSelfHostedApp(cfg, WithDatabase(db))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	token, companyID := "", ""
	do := func(req *http.Request, key string, expected int) []byte {
		t.Helper()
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
			t.Fatalf("%s %s: got %d want %d: %s", req.Method, req.URL.Path, w.Code, expected, w.Body.String())
		}
		return w.Body.Bytes()
	}
	call := func(method, path string, body any, key string, expected int) []byte {
		t.Helper()
		var reader io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			reader = bytes.NewReader(data)
		}
		req := httptest.NewRequest(method, "/v1"+path, reader)
		req.Header.Set("Content-Type", "application/json")
		return do(req, key, expected)
	}
	decode := func(data []byte, out any) {
		t.Helper()
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s: %v", data, err)
		}
	}
	step := func(name string) { t.Logf("── %s", name) }

	step("registro y empresa fiscal")
	var auth struct{ AccessToken string }
	decode(call("POST", "/auth/signup", map[string]string{"name": "Pilot E2E", "email": fmt.Sprintf("pilot-%d@example.test", time.Now().UnixNano()), "password": "fixture-password"}, "", 201), &auth)
	token = auth.AccessToken
	var company struct {
		ID      string
		Sandbox bool
	}
	decode(call("POST", "/auth/companies", map[string]any{"businessName": "Empresa piloto E2E", "nit": env["SIAT_NIT"], "ambiente": "PILOTO", "modalidad": modalidad, "municipio": "La Paz", "telefono": "70000000"}, "", 201), &company)
	if company.Sandbox {
		t.Fatal("la empresa fiscal no debe ser sandbox")
	}
	companyID = company.ID
	call("PATCH", "/companies/"+companyID, map[string]any{"tokenDelegado": env["SIAT_TOKEN"]}, "", 200)

	step("certificado de firma digital")
	var form bytes.Buffer
	mw := multipart.NewWriter(&form)
	fw, _ := mw.CreateFormFile("p12_file", "firma.p12")
	fw.Write(p12)
	mw.WriteField("name", "Firma E2E")
	mw.WriteField("p12_password", env["SIAT_P12_PASSWORD"])
	mw.Close()
	req := httptest.NewRequest("POST", "/v1/companies/"+companyID+"/certificates", &form)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	do(req, "", 201)

	step("sucursal, punto de venta y setup SIAT (CUIS + catálogos + CUFD)")
	var branch struct{ ID string }
	decode(call("POST", "/branches", map[string]any{"codigoSucursal": 0, "name": "Casa matriz", "direccion": "La Paz"}, "", 201), &branch)
	var pos struct{ ID string }
	decode(call("POST", "/pos", map[string]any{"branchId": branch.ID, "name": "Caja 0", "description": "E2E", "codigoPuntoVenta": 0}, "", 201), &pos)
	var setup struct {
		Cufd   *struct{ Cufd string }
		Errors []any
	}
	decode(call("POST", "/siat/setup/"+pos.ID, map[string]any{}, "", 200), &setup)
	if setup.Cufd == nil || setup.Cufd.Cufd == "" {
		t.Fatalf("setup sin CUFD: %+v", setup)
	}
	if len(setup.Errors) > 0 {
		t.Fatalf("setup con errores de sincronización: %+v", setup.Errors)
	}

	step("catálogos sincronizados")
	var boot struct {
		Actividades      []struct{ CodigoCaeb string }
		DocumentosSector []struct {
			CodigoActividad       string
			CodigoDocumentoSector int
		}
		MotivosAnulacion []struct{ Codigo int }
		UnidadesMedida   []struct{ Codigo int }
	}
	decode(call("GET", "/companies/"+companyID+"/catalogs/emision-bootstrap", nil, "", 200), &boot)
	if len(boot.MotivosAnulacion) == 0 {
		t.Fatal("el catálogo motivoAnulacion no se sincronizó")
	}
	actividad := ""
	for _, d := range boot.DocumentosSector {
		if d.CodigoDocumentoSector == 1 {
			actividad = d.CodigoActividad
			break
		}
	}
	if actividad == "" {
		t.Fatalf("la empresa no tiene una actividad habilitada para compra-venta (sector 1): %+v", boot.DocumentosSector)
	}
	var productos struct {
		Items []struct {
			CodigoProductoSin int64
			CodigoActividad   int64
		}
	}
	decode(call("GET", "/companies/"+companyID+"/catalogs/productos-sin?limit=500", nil, "", 200), &productos)
	var productoSin int64
	for _, p := range productos.Items {
		if fmt.Sprint(p.CodigoActividad) == actividad {
			productoSin = p.CodigoProductoSin
			break
		}
	}
	if productoSin == 0 {
		t.Fatalf("no hay producto SIN para la actividad %s", actividad)
	}

	step("API key live y emisión")
	var liveKey struct{ APIKey string }
	decode(call("POST", "/companies/"+companyID+"/api-keys", map[string]string{"name": "E2E"}, "", 201), &liveKey)
	if !strings.HasPrefix(liveKey.APIKey, "sup_live_") {
		t.Fatalf("la key de una empresa fiscal debe ser live: %q", liveKey.APIKey)
	}
	input := map[string]any{
		"posId":    pos.ID,
		"customer": map[string]any{"documentType": "ci", "documentNumber": "1234567", "name": "Cliente E2E"},
		"items": []map[string]any{{
			"sku": "E2E-1", "description": "Producto de prueba", "quantity": 2, "price": 50,
			"codigoActividad": actividad, "codigoProductoSin": productoSin, "unidadMedida": 58,
		}},
	}
	var invoice struct {
		ID           string
		Status       string
		Cuf          string
		Total        float64
		SiatMensajes []any
	}
	decode(call("POST", "/invoices/emit", input, liveKey.APIKey, 200), &invoice)
	if invoice.Status != "ACCEPTED" || invoice.Cuf == "" {
		t.Fatalf("la factura no fue aceptada por el SIAT: %+v", invoice)
	}
	t.Logf("factura aceptada: cuf=%s total=%.2f", invoice.Cuf, invoice.Total)

	status := func(wantLocal string, want ...int) {
		t.Helper()
		var local struct{ Status string }
		decode(call("GET", "/invoices/"+invoice.ID+"/siat-status", nil, liveKey.APIKey, 200), &local)
		if local.Status != wantLocal {
			t.Fatalf("estado local %q, se esperaba %q", local.Status, wantLocal)
		}
		svc, err := a.siatProvider.GetForCompany(context.Background(), companyID)
		if err != nil {
			t.Fatal(err)
		}
		var fiscal struct{ Cuis, Cufd string }
		db.Raw(`SELECT p.cuis, c.cufd FROM points_of_sale p JOIN cufd_history c ON c.point_of_sale_id = p.id AND c.is_active WHERE p.id = ?`, pos.ID).Scan(&fiscal)
		state, err := svc.VerifyStatus(context.Background(), ports.FiscalDocumentQuery{
			CodigoAmbiente: 2, CodigoSistema: env["SIAT_CODIGO_SISTEMA"], Nit: env["SIAT_NIT"], Modalidad: modalidad,
			Cuf: invoice.Cuf, Cuis: fiscal.Cuis, Cufd: fiscal.Cufd, CodigoDocumentoSector: 1, CodigoTipoFactura: 1,
		})
		if err != nil {
			t.Fatalf("verificación SIAT: %v", err)
		}
		t.Logf("verificación SIAT: codigoEstado=%d local=%s mensajes=%+v", state.CodigoEstado, local.Status, state.Mensajes)
		for _, code := range want {
			if state.CodigoEstado == code {
				return
			}
		}
		t.Fatalf("estado SIAT %d (se esperaba %v): %+v", state.CodigoEstado, want, state)
	}
	status("ACCEPTED", 690, 908)

	step("XML y PDF")
	if xml := call("GET", "/invoices/"+invoice.ID+"/xml", nil, liveKey.APIKey, 200); !bytes.Contains(xml, []byte("facturaElectronicaCompraVenta")) && !bytes.Contains(xml, []byte("facturaComputarizadaCompraVenta")) {
		t.Fatalf("XML inesperado: %.300s", xml)
	}
	if pdf := call("GET", "/invoices/"+invoice.ID+"/pdf", nil, liveKey.APIKey, 200); !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("PDF inválido")
	}

	step("anulación con motivo del catálogo")
	call("POST", "/invoices/"+invoice.ID+"/annul", map[string]any{"codigoMotivo": 90}, liveKey.APIKey, 400)
	var annulled struct{ Status string }
	decode(call("POST", "/invoices/"+invoice.ID+"/annul", map[string]any{"codigoMotivo": boot.MotivosAnulacion[0].Codigo}, liveKey.APIKey, 200), &annulled)
	if annulled.Status != "CANCELLED" {
		t.Fatalf("anulación: %+v", annulled)
	}
	status("CANCELLED", 691, 905)

	step("reversión de anulación")
	var reverted struct{ Status string }
	decode(call("POST", "/invoices/"+invoice.ID+"/annul/revert", map[string]any{}, liveKey.APIKey, 200), &reverted)
	if reverted.Status != "ACCEPTED" {
		t.Fatalf("reversión: %+v", reverted)
	}
	status("ACCEPTED", 690, 907, 908)
}

func readEnvFile(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out
}
