package app

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	authn "github.com/brandsrx/supay/internal/auth"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// Exercises the production HTTP router, JWT/membership checks, PostgreSQL,
// tenant credential provider, PKCS12 signing, object storage and real SDK SOAP
// transport. Only the external SIN boundary is simulated. Never uses user data.
// Requires a dedicated, disposable migrated database; the fixture transaction
// is rolled back. This is NOT evidence of acceptance by the pilot SIN service.
func TestRecentSectorsEndToEnd(t *testing.T) {
	dsn := os.Getenv("SECTORS_E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("set SECTORS_E2E_DATABASE_URL to a disposable migrated PostgreSQL database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var databaseName string
	if err := db.Raw("SELECT current_database()").Scan(&databaseName).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(databaseName, "supay_sector_e2e_") {
		t.Fatal("requires a disposable database named supay_sector_e2e_*")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []int{1, 2} {
		t.Run(fmt.Sprintf("modalidad_%d", mode), func(t *testing.T) {
			tx := db.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			var mu sync.Mutex
			var documents []string
			reject := false
			renewal := &renewalSOAPFixture{}
			soap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				if renewal.serve(w, raw) {
					return
				}
				decoder := xml.NewDecoder(bytes.NewReader(raw))
				archive := ""
				for {
					tok, e := decoder.Token()
					if e == io.EOF {
						break
					}
					if e != nil {
						t.Error(e)
						w.WriteHeader(400)
						return
					}
					if element, ok := tok.(xml.StartElement); ok && element.Name.Local == "archivo" {
						if e := decoder.DecodeElement(&archive, &element); e != nil {
							t.Error(e)
						}
						break
					}
				}
				packed, err := base64.StdEncoding.DecodeString(archive)
				if err != nil {
					t.Error(err)
					w.WriteHeader(400)
					return
				}
				gz, err := gzip.NewReader(bytes.NewReader(packed))
				if err != nil {
					t.Errorf("expected signed compressed document: %v", err)
					w.WriteHeader(400)
					return
				}
				doc, err := io.ReadAll(gz)
				gz.Close()
				if err != nil {
					t.Error(err)
				}
				mu.Lock()
				documents = append(documents, string(doc))
				rejected := reject
				mu.Unlock()
				code, ok := 908, "true"
				if rejected {
					code, ok = 902, "false"
				}
				w.Header().Set("Content-Type", "text/xml")
				fmt.Fprintf(w, `<Envelope><Body><recepcionFacturaResponse><RespuestaServicioFacturacion><transaccion>%s</transaccion><codigoEstado>%d</codigoEstado><codigoRecepcion>E2E-LOCAL</codigoRecepcion><mensajesList><codigo>101</codigo><descripcion>SIMULATED</descripcion></mensajesList></RespuestaServicioFacturacion></recepcionFacturaResponse></Body></Envelope>`, ok, code)
			}))
			defer soap.Close()
			cfg := selfHostedConfig(t)
			cfg.SiatSandbox = false
			cfg.EncryptionKey = strings.Repeat("e", 32)
			cfg.SiatInfra.BaseURL = soap.URL
			cfg.SiatInfra.CodigoSistema = "SYS-123"
			cfg.SiatInfra.CodigoAmbiente = 2
			cfg.SiatInfra.Modalidad = mode
			a, err := NewSelfHostedApp(cfg, WithDatabase(tx))
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			token, err := a.cryptoSvc.EncryptString("local-fixture-token")
			if err != nil {
				t.Fatal(err)
			}
			activity := "101010"
			company := &domain.Company{CodigoActividad: &activity, Nit: "1020304050", BusinessName: "E2E SINTETICO", Ambiente: domain.EnvironmentPiloto, Modalidad: mode, Municipio: "La Paz", Direccion: "Prueba", EncryptedTokenDelegado: token}
			if err := a.companyRepo.Create(company); err != nil {
				t.Fatal(err)
			}
			uid := uuid.NewString()
			for _, v := range []any{&models.User{ID: uid, Email: uid + "@example.invalid", Name: "E2E", PasswordHash: "unused"}, &models.UserTenant{UserID: uid, TenantID: company.ID, Role: "owner", CreatedAt: time.Now()}} {
				if err := tx.Create(v).Error; err != nil {
					t.Fatal(err)
				}
			}
			jwt, _, err := authn.NewJWTManager(cfg.JWTSecret, cfg.JWTIssuer, time.Hour).IssueAccessToken(uid, uid+"@example.invalid")
			if err != nil {
				t.Fatal(err)
			}
			cuis := "CUIS-LOCAL"
			pos := &models.PointOfSale{ID: uuid.NewString(), CompanyId: company.ID, CodigoPuntoVenta: 0, Description: "E2E", Cuis: &cuis, IsActive: true, Status: "ACTIVE"}
			if err := tx.Create(pos).Error; err != nil {
				t.Fatal(err)
			}
			cf := &models.Cufd{ID: uuid.NewString(), PointOfSaleId: pos.ID, TenantId: company.ID, Cufd: "CUFD-LOCAL", CodigoControl: "ABCD", ValidFrom: time.Now().Add(-time.Hour), ValidTo: time.Now().Add(time.Hour), Active: true}
			if err := tx.Create(cf).Error; err != nil {
				t.Fatal(err)
			}
			key, err := rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				t.Fatal(err)
			}
			tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "E2E"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
			der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
			if err != nil {
				t.Fatal(err)
			}
			cert, err := x509.ParseCertificate(der)
			if err != nil {
				t.Fatal(err)
			}
			p12, err := pkcs12.Legacy.Encode(key, cert, nil, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.certificateUsecase.Create(company.ID, usecase.CertificateInput{Name: "E2E", P12Bytes: p12, P12Password: "fixture"}); err != nil {
				t.Fatal(err)
			}
			var links []domain.SiatActividadDocSector
			for code := 51; code <= 55; code++ {
				links = append(links, domain.SiatActividadDocSector{CodigoActividad: "101010", CodigoDocumentoSector: code, TipoDocumentoSector: "E2E"})
			}
			if err := a.siatActividadDocSectorRepo.Replace(company.ID, links, time.Now()); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			for _, op := range []string{"actividades", "productosServicios", "actividadesDocumentoSector", "unidadMedida", "tipoMoneda", "tipoMetodoPago", "leyendasFactura"} {
				if err := a.syncStateRepo.Upsert(domain.CatalogSyncState{CompanyID: company.ID, PointOfSaleID: pos.ID, Operation: op, Status: "SUCCESS", RowsSaved: 1, SyncedAt: &now}); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.siatActividadRepo.Replace(company.ID, []domain.SiatActividad{{CodigoCaeb: "101010", Descripcion: "E2E"}}, now); err != nil {
				t.Fatal(err)
			}
			if err := a.sinProductRepo.Replace(company.ID, []domain.SinProduct{{CodigoActividad: 101010, CodigoProductoSin: 5113100, Descripcion: "E2E", Active: true}}, now); err != nil {
				t.Fatal(err)
			}
			if err := a.siatLeyendaRepo.Replace(company.ID, []domain.SiatLeyenda{{CodigoActividad: "101010", DescripcionLeyenda: "Ley 453"}}, now); err != nil {
				t.Fatal(err)
			}
			for _, kind := range []string{"unidadMedida", "tipoMoneda", "tipoMetodoPago"} {
				if err := a.catalogRepo.Replace(company.ID, kind, []domain.CatalogItem{{Codigo: 1, Descripcion: "E2E"}}, now); err != nil {
					t.Fatal(err)
				}
			}
			server := httptest.NewServer(a.Server().Handler)
			defer server.Close()
			request := func(method, path string, body any) (int, []byte) {
				t.Helper()
				var reader io.Reader
				if body != nil {
					b, e := json.Marshal(body)
					if e != nil {
						t.Fatal(e)
					}
					reader = bytes.NewReader(b)
				}
				req, e := http.NewRequest(method, server.URL+path, reader)
				if e != nil {
					t.Fatal(e)
				}
				req.Header.Set("Authorization", "Bearer "+jwt)
				req.Header.Set("X-Company-ID", company.ID)
				req.Header.Set("Content-Type", "application/json")
				res, e := server.Client().Do(req)
				if e != nil {
					t.Fatal(e)
				}
				defer res.Body.Close()
				b, e := io.ReadAll(res.Body)
				if e != nil {
					t.Fatal(e)
				}
				return res.StatusCode, b
			}
			t.Run("next_day_renewal", func(t *testing.T) {
				old := time.Now().Add(-25 * time.Hour)
				if e := tx.Model(&models.PointOfSale{}).Where("id = ?", pos.ID).Updates(map[string]any{"cuis_expires_at": old, "cuis_created_at": old.Add(-365 * 24 * time.Hour)}).Error; e != nil {
					t.Fatal(e)
				}
				if e := tx.Model(&models.Cufd{}).Where("id = ?", cf.ID).Updates(map[string]any{"valid_from": old.Add(-time.Hour), "valid_to": old}).Error; e != nil {
					t.Fatal(e)
				}
				if e := tx.Model(&models.CatalogSyncState{}).Where("tenant_id = ? AND point_of_sale_id = ?", company.ID, pos.ID).Update("synced_at", old).Error; e != nil {
					t.Fatal(e)
				}
				body := map[string]any{"posId": pos.ID, "sector": "51", "customer": map[string]any{"documentType": "CI", "documentNumber": "1234567", "name": "CLIENTE E2E"}, "items": []any{map[string]any{"sku": "E2E", "description": "Producto sintetico", "codigoActividad": "101010", "codigoProductoSin": 5113100, "unidadMedida": 1, "quantity": 1, "price": 100}}}
				for sale := 0; sale < 2; sale++ {
					status, b := request("POST", "/v1/invoices/emit", body)
					if status != 200 || !bytes.Contains(b, []byte("ACCEPTED")) {
						t.Fatalf("next-day sale %d: %d %s", sale, status, b)
					}
					if renewal.count() != 9 {
						t.Fatalf("expected one CUIS, one CUFD and seven catalog calls, got %d: %+v", renewal.count(), renewal.calls)
					}
					var inv struct {
						CufdID string `json:"cufdId"`
					}
					_ = json.Unmarshal(b, &inv)
					if inv.CufdID == cf.ID || inv.CufdID == "" {
						t.Fatal("sale reused expired CUFD")
					}
					if sale == 0 {
						restarted, e := NewSelfHostedApp(cfg, WithDatabase(tx))
						if e != nil {
							t.Fatal(e)
						}
						defer restarted.Close()
						server.Close()
						server = httptest.NewServer(restarted.Server().Handler)
						defer server.Close()
					}
				}
				var archived models.Cufd
				if e := tx.First(&archived, "id = ?", cf.ID).Error; e != nil || archived.Active {
					t.Fatal("original CUFD history lost or not retired")
				}
				t.Log("PASS: next-day HTTP sale renewed CUIS/CUFD and seven catalogs, second sale after application restart reused persisted renewal")
			})

			for code := 51; code <= 55; code++ {
				t.Run(fmt.Sprintf("sector_%d", code), func(t *testing.T) {
					p, e := fiscal.PerfilSector(code)
					if e != nil {
						t.Fatal(e)
					}
					fields := func(fs []fiscal.CampoSector) map[string]any {
						m := map[string]any{}
						for _, f := range fs {
							if !f.Requerido {
								continue
							}
							switch f.Tipo {
							case "int":
								m[f.JSON] = 1
							case "float":
								m[f.JSON] = 1.0
							default:
								m[f.JSON] = "PRUEBA"
							}
						}
						return m
					}
					data, detail := fields(p.Campos), fields(p.CamposDetalle)
					if code == 53 {
						data["monto_deduccion_iehd_ds25530"] = 2.0
						detail["cantidad_litros"] = 4.0
					}
					if code == 55 {
						data["placa_vehiculo"] = "E2E-123"
						data["codigo_pais"] = 1
						data["codigo_autorizacion_sc"] = "SC-LOCAL"
					}
					body := map[string]any{"posId": pos.ID, "sector": strconv.Itoa(code), "customer": map[string]any{"documentType": "CI", "documentNumber": "1234567", "name": "CLIENTE E2E"}, "items": []any{map[string]any{"sku": "E2E", "description": "Producto sintetico", "codigoActividad": "101010", "codigoProductoSin": 5113100, "unidadMedida": 1, "quantity": 1, "price": 100, "data": detail}}, "data": data}
					mu.Lock()
					before := len(documents)
					mu.Unlock()
					status, b := request("POST", "/v1/invoices/emit", body)
					if code == 52 && mode == 2 {
						if status != 400 || !bytes.Contains(b, []byte("modalidad")) {
							t.Fatalf("expected modality rejection: %d %s", status, b)
						}
						mu.Lock()
						defer mu.Unlock()
						if len(documents) != before {
							t.Fatal("invalid modality dispatched")
						}
						return
					}
					if status != 200 {
						t.Fatalf("emit %d: %s", status, b)
					}
					var inv struct {
						ID     string `json:"id"`
						Status string `json:"status"`
					}
					if err := json.Unmarshal(b, &inv); err != nil {
						t.Fatal(err)
					}
					if inv.Status != "ACCEPTED" {
						t.Fatalf("not accepted: %s", b)
					}
					status, b = request("GET", "/v1/invoices/"+inv.ID, nil)
					if status != 200 || !bytes.Contains(b, []byte("ACCEPTED")) {
						t.Fatalf("persisted status %d %s", status, b)
					}
					stored, e := a.invoiceRepo.GetByID(company.ID, inv.ID)
					if e != nil {
						t.Fatal(e)
					}
					if stored.CodigoDocumentoSector != code || stored.Total != 100 || stored.Cuf == nil {
						t.Fatalf("lost fiscal snapshot: %+v", stored)
					}
					doc, _, e := a.invoiceFileService.ReadAll(t.Context(), company.ID, inv.ID, "xml")
					if e != nil {
						t.Fatal(e)
					}
					mu.Lock()
					sent := documents[len(documents)-1]
					count := len(documents)
					mu.Unlock()
					downloadStatus, download := request("GET", "/v1/invoices/"+inv.ID+"/xml", nil)
					if downloadStatus != 200 || !bytes.Equal(download, doc) {
						t.Fatal("public XML download differs from stored XML")
					}
					pdfStatus, pdf := request("GET", "/v1/invoices/"+inv.ID+"/pdf", nil)
					if pdfStatus != 200 || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
						t.Fatalf("PDF download %d", pdfStatus)
					}
					if count != before+1 || sent != string(doc) {
						t.Fatal("persisted XML differs from SOAP document")
					}
					if !strings.Contains(sent, fmt.Sprintf("<codigoDocumentoSector>%d</codigoDocumentoSector>", code)) {
						t.Fatal("wrong XML sector")
					}
					if mode == 1 && !strings.Contains(sent, "SignatureValue") {
						t.Fatal("missing electronic signature")
					}
					if code == 53 && (!strings.Contains(sent, "<cantidadLitros>4</cantidadLitros>") || !strings.Contains(sent, "<montoDeduccionIehdDS25530>2</montoDeduccionIehdDS25530>")) {
						t.Fatal("lost IEHD fields")
					}
					if code == 55 && !strings.Contains(sent, "<placaVehiculo>E2E-123</placaVehiculo>") {
						t.Fatal("lost vehicle field")
					}
					mu.Lock()
					reject = true
					mu.Unlock()
					status, b = request("POST", "/v1/invoices/emit", body)
					mu.Lock()
					reject = false
					mu.Unlock()
					if status != 422 {
						t.Fatalf("expected fiscal rejection HTTP 422: %d %s", status, b)
					}
					var rejectedResponse struct {
						Error struct {
							InvoiceID string `json:"invoiceId"`
						} `json:"error"`
					}
					if err := json.Unmarshal(b, &rejectedResponse); err != nil {
						t.Fatal(err)
					}
					inv.ID = rejectedResponse.Error.InvoiceID
					if inv.ID == "" {
						t.Fatalf("missing rejected invoice ID: %s", b)
					}
					stored, e = a.invoiceRepo.GetByID(company.ID, inv.ID)
					if e != nil || stored.Status != domain.InvoiceRejected {
						t.Fatalf("rejected state not persisted: %v", e)
					}
					t.Logf("PASS sector=%d mode=%d: accepted/rejected states, signed XML, SOAP and XML/PDF downloads", code, mode)
					t.Run("tenant_sector_permission", func(t *testing.T) {
						// A sector registered by the software must still require tenant authorization.
						if err := a.siatActividadDocSectorRepo.Replace(company.ID, []domain.SiatActividadDocSector{{CodigoActividad: "101010", CodigoDocumentoSector: 1, TipoDocumentoSector: "FCV"}}, time.Now()); err != nil {
							t.Fatal(err)
						}
						mu.Lock()
						beforeDenied := len(documents)
						mu.Unlock()
						deniedStatus, denied := request("POST", "/v1/invoices/emit", body)
						if err := a.siatActividadDocSectorRepo.Replace(company.ID, links, time.Now()); err != nil {
							t.Fatal(err)
						}
						if deniedStatus != 400 {
							t.Fatalf("unauthorized sector %d %s", deniedStatus, denied)
						}
						mu.Lock()
						afterDenied := len(documents)
						mu.Unlock()
						if afterDenied != beforeDenied {
							t.Fatal("unauthorized sector dispatched")
						}
					})
				})
			}
		})
	}
}
