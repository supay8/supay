package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	authn "github.com/brandsrx/supay/internal/auth"
	"github.com/brandsrx/supay/internal/config"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/testutil"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/google/uuid"
	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// TestContingencyAutomaticEndToEnd prueba la promesa central de Supay: pase lo
// que pase con el SIN, el punto de venta sigue facturando sin esperar y sin
// tocar el panel; cuando el SIN vuelve, todo se regulariza solo.
//
// Tres cajas (A, B, C) de la misma empresa, con los timeouts de producción:
//
//  1. SIN arriba                → A online ACCEPTED
//  2. SIN inalcanzable          → A: la conexión se rechaza; la venta sale OFFLINE
//     al instante con su CUF definitivo (no queda incierta)
//  3. SIN inalcanzable          → B: el detector de caídas la manda directo a OFFLINE
//  4. SIN vuelve + worker       → A y B regularizadas; el detector se cierra
//  5. SIN cae en la preparación → C con catálogos vencidos: no falla, sale OFFLINE
//  6. SIN vuelve + worker       → C regularizada; C vuelve a vender online
//  7. SIN lento                 → A queda esperando ≤ SIAT_EMISSION_TIMEOUT y vuelve
//     con PDF (SENDING); B, mientras A espera, sale OFFLINE
//     al instante; C, después, también
//  8. SIN corta conexiones      → A, B, C siguen OFFLINE al instante
//  9. worker con SIN caído      → no registra ni envía nada; reintenta
//  10. SIN vuelve + worker       → espera la ventana de la venta incierta, la concilia
//     (924 → firma offline), registra cada evento y envía paquetes
//  11. verificación fiscal       → 1 registro por evento (motivo 2, CUFD del evento),
//     cada CUF viaja una sola vez, ninguno duplicado online
//  12. después                   → A, B y C vuelven a vender online
//
// Se ejercita el router HTTP de producción, PostgreSQL, firma PKCS12, storage y
// el transporte SOAP real del SDK. Solo la frontera del SIN está simulada.
//
// Requiere CONTINGENCY_E2E_DATABASE_URL: base desechable supay_contingency_e2e_*
// (ver scripts/e2e-contingency.sh). CONTINGENCY_E2E_EMISSION_TIMEOUT (opcional,
// por defecto 6s como SIAT_EMISSION_TIMEOUT) acota la espera de una venta.
func TestContingencyAutomaticEndToEnd(t *testing.T) {
	dsn := os.Getenv("CONTINGENCY_E2E_DATABASE_URL")
	if dsn == "" {
		t.Skip("CONTINGENCY_E2E_DATABASE_URL requiere una base desechable supay_contingency_e2e_*")
	}
	emissionTimeout := 6 * time.Second
	if raw := os.Getenv("CONTINGENCY_E2E_EMISSION_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			t.Fatal(err)
		}
		emissionTimeout = d
	}
	slowThreshold := emissionTimeout / 2
	// Lo que percibe el cajero.
	const instantBudget = 1500 * time.Millisecond
	firstSlowBudget := emissionTimeout + 2*time.Second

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
	var dbName string
	db.Raw("SELECT current_database()").Scan(&dbName)
	if !strings.HasPrefix(dbName, "supay_contingency_e2e_") {
		t.Fatal("requiere una base desechable supay_contingency_e2e_*")
	}
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}

	sin := newContingencySIN(t)
	link := newSINLink(t, sin)
	defer link.close()

	cfg := selfHostedConfig(t)
	cfg.EncryptionKey = strings.Repeat("c", 32)
	cfg.SiatInfra.BaseURL = link.url
	cfg.SiatInfra.CodigoSistema = "SYS-CONT"
	cfg.SiatInfra.CodigoAmbiente = 2
	cfg.SiatInfra.Modalidad = 1
	cfg.SiatInfra.Timeout = 45 * time.Second // SIAT_TIMEOUT por defecto
	cfg.SiatInfra.EmissionTimeout = emissionTimeout
	cfg.SiatInfra.SlowThreshold = slowThreshold
	cfg.SiatInfra.OutageCooldown = time.Minute
	cfg.SiatModalidad = 1
	a, err := NewSelfHostedApp(cfg, WithDatabase(db))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.contingencyRecovery == nil {
		t.Fatal("la app no compuso el worker de recuperación de contingencias")
	}

	company, points, jwt := seedContingencyCompany(t, a, db, cfg, "A", "B", "C")
	posA, posB, posC := points[0], points[1], points[2]
	server := httptest.NewServer(a.Server().Handler)
	defer server.Close()

	type invoiceDTO struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Cuf    string `json:"cuf"`
	}
	request := func(method, path string, body any) (int, []byte, time.Duration) {
		var reader io.Reader
		if body != nil {
			data, err := json.Marshal(body)
			if err != nil {
				t.Error(err)
				return 0, nil, 0
			}
			reader = bytes.NewReader(data)
		}
		req, err := http.NewRequest(method, server.URL+path, reader)
		if err != nil {
			t.Error(err)
			return 0, nil, 0
		}
		req.Header.Set("Authorization", "Bearer "+jwt)
		req.Header.Set("X-Company-ID", company.ID)
		req.Header.Set("Content-Type", "application/json")
		started := time.Now()
		res, err := server.Client().Do(req)
		if err != nil {
			t.Error(err)
			return 0, nil, time.Since(started)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		return res.StatusCode, data, time.Since(started)
	}
	var saleSeq atomic.Int32
	type saleResult struct {
		inv  invoiceDTO
		took time.Duration
	}
	sellAsync := func(label string, pos *models.PointOfSale) <-chan saleResult {
		out := make(chan saleResult, 1)
		n := saleSeq.Add(1)
		go func() {
			body := map[string]any{
				"posId":    pos.ID,
				"customer": map[string]any{"documentType": "CI", "documentNumber": "1234567", "name": "CLIENTE CONTINGENCIA"},
				"items": []any{map[string]any{
					"sku": fmt.Sprintf("E2E-%d", n), "description": "Producto sintético", "quantity": 1, "price": 10 * int(n),
					"codigoActividad": "101010", "codigoProductoSin": 5113100, "unidadMedida": 1,
				}},
			}
			status, data, took := request("POST", "/v1/invoices/emit", body)
			var inv invoiceDTO
			if status != http.StatusOK {
				t.Errorf("%s: el cajero recibió %d en %s: %s", label, status, took, data)
			} else if err := json.Unmarshal(data, &inv); err != nil || inv.ID == "" {
				t.Errorf("%s: respuesta inválida: %s", label, data)
			}
			t.Logf("   %-44s → %-8s en %7s", label, inv.Status, took.Round(time.Millisecond))
			out <- saleResult{inv, took}
		}()
		return out
	}
	var all []invoiceDTO
	sell := func(label string, pos *models.PointOfSale, wantStatus string, budget time.Duration) invoiceDTO {
		t.Helper()
		r := <-sellAsync(label, pos)
		if t.Failed() {
			t.FailNow()
		}
		if r.inv.Status != wantStatus {
			t.Fatalf("%s: estado %q, se esperaba %q", label, r.inv.Status, wantStatus)
		}
		if budget > 0 && r.took > budget {
			t.Fatalf("%s: el cajero esperó %s (presupuesto %s): el usuario lo siente", label, r.took, budget)
		}
		all = append(all, r.inv)
		return r.inv
	}
	pdfReady := func(inv invoiceDTO) {
		t.Helper()
		status, data, _ := request("GET", "/v1/invoices/"+inv.ID+"/pdf", nil)
		if status != http.StatusOK || !bytes.HasPrefix(data, []byte("%PDF")) {
			t.Fatalf("la factura %s (%s) no tiene PDF entregable al cliente: %d", inv.ID, inv.Status, status)
		}
	}
	openEvent := func(pos *models.PointOfSale) *models.ContingencyEvent {
		t.Helper()
		var events []models.ContingencyEvent
		db.Where("point_of_sale_id = ? AND NOT is_synced AND end_date IS NULL", pos.ID).Find(&events)
		if len(events) != 1 {
			t.Fatalf("se esperaba 1 contingencia abierta en %s, hay %d", pos.Description, len(events))
		}
		if events[0].Reason != "FALLA_SERVIDOR_SIN" || events[0].CufdId == nil {
			t.Fatalf("contingencia mal abierta: %+v", events[0])
		}
		return &events[0]
	}
	// El worker corre RunOnce cada 30s; aquí cada tick se dispara a mano y se
	// adelanta el reloj de reintentos para no esperar el backoff real.
	tick := func(label string) error {
		t.Helper()
		db.Exec("UPDATE siat_recovery_tasks SET next_attempt_at = now() - interval '1 second', locked_until = NULL WHERE tenant_id = ?", company.ID)
		started := time.Now()
		err := a.contingencyRecovery.RunOnce(t.Context())
		t.Logf("   worker (%s) en %s: err=%v", label, time.Since(started).Round(time.Millisecond), err)
		return err
	}
	regularize := func(label string) {
		t.Helper()
		for attempt := 1; attempt <= 5; attempt++ {
			_ = tick(fmt.Sprintf("%s #%d", label, attempt))
			var pending int64
			db.Model(&models.Invoice{}).Where("tenant_id = ? AND status <> 'ACCEPTED'", company.ID).Count(&pending)
			var openEvents int64
			db.Model(&models.ContingencyEvent{}).Where("tenant_id = ? AND NOT is_synced", company.ID).Count(&openEvents)
			if pending == 0 && openEvents == 0 {
				return
			}
		}
		var rows []struct{ ID, Status string }
		db.Raw("SELECT id, status FROM invoices WHERE tenant_id = ? ORDER BY created_at", company.ID).Scan(&rows)
		var tasks []struct {
			Attempts  int
			LastError string
		}
		db.Raw("SELECT attempts, last_error FROM siat_recovery_tasks WHERE tenant_id = ?", company.ID).Scan(&tasks)
		t.Fatalf("no se regularizó solo: %+v; worker: %+v", rows, tasks)
	}
	step := func(name string) { t.Logf("── %s", name) }

	step("1. SIN arriba: venta online")
	sin.setMode(sinUp)
	pdfReady(sell("A online", posA, "ACCEPTED", 0))

	step("2. SIN inalcanzable: la conexión se rechaza y la venta sale OFFLINE definitiva")
	link.unplug()
	receptions := sin.count("recepcionFactura")
	unsent := sell("A con SIN inalcanzable", posA, "OFFLINE", instantBudget)
	pdfReady(unsent)
	if unsent.Cuf == "" {
		t.Fatal("la venta en contingencia debe llevar su CUF definitivo")
	}
	var archived int64
	db.Table("invoice_events").Where("invoice_id = ? AND type = 'SIAT_UNREACHABLE'", unsent.ID).Count(&archived)
	if archived != 1 {
		t.Fatal("el intento online no enviado debe quedar archivado y trazado")
	}
	openEvent(posA)

	step("3. SIN inalcanzable: otra caja ni siquiera lo intenta")
	pdfReady(sell("B con SIN inalcanzable", posB, "OFFLINE", instantBudget))
	openEvent(posB)
	if sin.count("recepcionFactura") != receptions {
		t.Fatal("ninguna recepción debió llegar al SIN")
	}

	step("4. SIN vuelve: el worker regulariza A y B solo")
	link.plug()
	regularize("SIN arriba")
	pdfReady(sell("A tras regularizar", posA, "ACCEPTED", 0))

	step("5. SIN cae durante la preparación fiscal (catálogos vencidos): no falla")
	db.Exec("UPDATE catalog_sync_states SET synced_at = now() - interval '30 days' WHERE point_of_sale_id = ?", posC.ID)
	link.unplug()
	pdfReady(sell("C preparación con SIN inalcanzable", posC, "OFFLINE", instantBudget))
	openEvent(posC)

	step("6. SIN vuelve: C regularizada y de vuelta online (renueva catálogos)")
	link.plug()
	regularize("SIN arriba")
	pdfReady(sell("C tras regularizar", posC, "ACCEPTED", 0))

	step("7. SIN lento: nadie hace fila detrás de una venta colgada")
	sin.setMode(sinSlow)
	slowA := sellAsync("A con SIN lento (1ª)", posA)
	time.Sleep(slowThreshold + 300*time.Millisecond)
	pdfReady(sell("B mientras A espera al SIN", posB, "OFFLINE", instantBudget))
	first := <-slowA
	if t.Failed() {
		t.FailNow()
	}
	if first.took > firstSlowBudget {
		t.Fatalf("la 1ª venta con SIN lento esperó %s (presupuesto %s)", first.took, firstSlowBudget)
	}
	if first.inv.Status != "SENDING" {
		t.Fatalf("una venta sin respuesta del SIN queda incierta (SENDING), quedó %q", first.inv.Status)
	}
	all = append(all, first.inv)
	pdfReady(first.inv)
	pdfReady(sell("C después, SIN lento", posC, "OFFLINE", instantBudget))
	for _, pos := range points {
		openEvent(pos)
	}

	step("8. SIN corta las conexiones: sigue siendo instantáneo")
	sin.setMode(sinDown)
	for _, pos := range points {
		pdfReady(sell(pos.Description+" con SIN cortando", pos, "OFFLINE", instantBudget))
	}

	step("9. Worker con SIN caído: no regulariza a ciegas")
	registered, packaged := sin.count("registroEventoSignificativo"), sin.count("recepcionPaqueteFactura")
	if err := tick("SIN caído"); err == nil {
		t.Fatal("con el SIN caído la recuperación debe reportar error y reintentar")
	}
	if sin.count("registroEventoSignificativo") != registered || sin.count("recepcionPaqueteFactura") != packaged {
		t.Fatal("no se debe registrar evento ni enviar paquete sin confirmar comunicación")
	}

	step("10. SIN vuelve: el worker espera la venta incierta y luego regulariza todo")
	sin.setMode(sinUp)
	_ = tick("venta incierta reciente")
	if sin.count("registroEventoSignificativo") != registered {
		var n int64
		db.Model(&models.ContingencyEvent{}).Where("point_of_sale_id = ? AND is_synced", posA.ID).Where("id IN (SELECT contingency_event_id FROM invoices WHERE id = ?)", first.inv.ID).Count(&n)
		if n != 0 {
			t.Fatal("no se debe registrar el evento de una venta todavía incierta")
		}
	}
	// La venta incierta solo se concilia tras 2 minutos sin cambios (por si llega
	// tarde la respuesta del SIN). Se simula ese tiempo saltando el trigger.
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL session_replication_role = replica").Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE invoices SET updated_at = updated_at - interval '3 minutes' WHERE tenant_id = ? AND status = 'SENDING'", company.ID).Error
	}); err != nil {
		t.Fatalf("simular el paso de 2 minutos: %v", err)
	}
	regularize("SIN arriba")

	step("11. Verificación fiscal")
	var events []models.ContingencyEvent
	db.Where("tenant_id = ?", company.ID).Order("start_date").Find(&events)
	if len(events) != 6 {
		t.Fatalf("se esperaban 6 contingencias (A, B, C y luego A, B, C), hubo %d", len(events))
	}
	regs := sin.events()
	if len(regs) != len(events) {
		t.Fatalf("cada contingencia se registra exactamente una vez: %d registros para %d eventos", len(regs), len(events))
	}
	regByCode := map[string]sinEventRegistration{}
	for _, r := range regs {
		regByCode[fmt.Sprint(r.Codigo)] = r
	}
	eventCode := map[string]int64{}
	for _, e := range events {
		if !e.IsSynced || e.EndDate == nil || e.SiatEventCode == nil {
			t.Fatalf("evento %s sin regularizar: %+v", e.ID, e)
		}
		reg, ok := regByCode[*e.SiatEventCode]
		if !ok {
			t.Fatalf("evento %s con código %s que el SIN no emitió", e.ID, *e.SiatEventCode)
		}
		var cufd models.Cufd
		db.First(&cufd, "id = ?", *e.CufdId)
		if reg.Motivo != 2 || reg.CufdEvento != cufd.Cufd || reg.Cufd == cufd.Cufd {
			t.Fatalf("evento %s registrado con datos incorrectos: %+v (CUFD del evento %s)", e.ID, reg, cufd.Cufd)
		}
		eventCode[e.ID] = reg.Codigo
	}
	sentCUFs := map[string]int64{}
	for _, p := range sin.packages() {
		for _, cuf := range p.CUFs {
			if _, dup := sentCUFs[cuf]; dup {
				t.Fatalf("el CUF %s viajó en más de un paquete", cuf)
			}
			sentCUFs[cuf] = p.Evento
		}
	}
	var offline int
	for _, inv := range all {
		var stored models.Invoice
		if err := db.First(&stored, "id = ?", inv.ID).Error; err != nil {
			t.Fatal(err)
		}
		if string(stored.Status) != string(domain.InvoiceAccepted) || stored.Cuf == nil {
			t.Fatalf("factura %s quedó %s", inv.ID, stored.Status)
		}
		if stored.EmissionType != "OFFLINE" {
			if !sin.onlineAccepted(*stored.Cuf) {
				t.Fatalf("factura online %s sin recepción en el SIN", inv.ID)
			}
			continue
		}
		offline++
		if sin.onlineAccepted(*stored.Cuf) {
			t.Fatalf("el CUF %s quedó aceptado online y también en paquete: duplicado fiscal", *stored.Cuf)
		}
		evento, ok := sentCUFs[*stored.Cuf]
		if !ok || stored.ContingencyEventId == nil || evento != eventCode[*stored.ContingencyEventId] {
			t.Fatalf("la factura offline %s no viajó en el paquete de su evento", inv.ID)
		}
	}
	if offline != len(sentCUFs) || offline != 9 {
		t.Fatalf("se esperaban 9 facturas offline todas empaquetadas: offline=%d empaquetadas=%d", offline, len(sentCUFs))
	}

	step("12. Después de todo, las tres cajas vuelven a vender online")
	for _, pos := range points {
		sell(pos.Description+" al final", pos, "ACCEPTED", instantBudget)
	}

	t.Logf("RESUMEN: %d ventas, %d en contingencia, 0 errores al cajero, 0 acciones en el panel", len(all), offline)
	t.Logf("RESUMEN: peor espera = 1ª venta con SIN lento %s (SIAT_EMISSION_TIMEOUT=%s); resto en contingencia ≤ %s",
		first.took.Round(time.Millisecond), emissionTimeout, instantBudget)
	t.Logf("RESUMEN SIN: recepcionFactura=%d registroEvento=%d paquetes=%d validaciones=%d",
		sin.count("recepcionFactura"), sin.count("registroEventoSignificativo"), sin.count("recepcionPaqueteFactura"), sin.count("validacionRecepcionPaqueteFactura"))
}

// sinLink conecta Supay con el SIN simulado y permite desenchufarlo: con el
// listener cerrado, cada conexión nueva se rechaza (la petición nunca sale).
type sinLink struct {
	t      *testing.T
	url    string
	addr   string
	server *http.Server
	mu     sync.Mutex
	ln     net.Listener
}

func newSINLink(t *testing.T, handler http.Handler) *sinLink {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &sinLink{t: t, addr: ln.Addr().String(), url: "http://" + ln.Addr().String(), server: &http.Server{Handler: handler}}
	l.server.SetKeepAlivesEnabled(false)
	l.ln = ln
	go l.server.Serve(ln)
	return l
}

func (l *sinLink) unplug() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ln != nil {
		l.ln.Close()
		l.ln = nil
	}
}

func (l *sinLink) plug() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ln != nil {
		return
	}
	ln, err := net.Listen("tcp", l.addr)
	if err != nil {
		l.t.Fatalf("reconectar SIN simulado: %v", err)
	}
	l.ln = ln
	go l.server.Serve(ln)
}

func (l *sinLink) close() {
	l.unplug()
	l.server.Close()
}

type sinMode int32

const (
	sinUp sinMode = iota
	sinSlow
	sinDown
)

type sinEventRegistration struct {
	Motivo           int
	Cufd, CufdEvento string
	Codigo           int64
}

type sinPackage struct {
	Evento int64
	CUFs   []string
}

// contingencySIN simula los servicios SOAP del SIN que intervienen en la
// contingencia. El resto (CUIS, CUFD, catálogos) lo atiende renewalSOAPFixture.
type contingencySIN struct {
	t       *testing.T
	mode    atomic.Int32
	renewal renewalSOAPFixture

	mu       sync.Mutex
	calls    map[string]int
	accepted map[string]bool
	cufds    int
	regs     []sinEventRegistration
	pkgs     []sinPackage
}

func newContingencySIN(t *testing.T) *contingencySIN {
	return &contingencySIN{t: t, calls: map[string]int{}, accepted: map[string]bool{}}
}

func (s *contingencySIN) setMode(m sinMode) { s.mode.Store(int32(m)) }

func (s *contingencySIN) count(method string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls[method]
}

func (s *contingencySIN) onlineAccepted(cuf string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accepted[cuf]
}

func (s *contingencySIN) events() []sinEventRegistration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sinEventRegistration(nil), s.regs...)
}

func (s *contingencySIN) packages() []sinPackage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sinPackage(nil), s.pkgs...)
}

var cufInXML = regexp.MustCompile(`<cuf>([^<]+)</cuf>`)

func (s *contingencySIN) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	method, fields := soapCall(raw)
	s.mu.Lock()
	s.calls[method]++
	s.mu.Unlock()

	switch sinMode(s.mode.Load()) {
	case sinSlow:
		// Un SIN que acepta la conexión pero nunca responde.
		<-r.Context().Done()
		return
	case sinDown:
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				conn.Close()
				return
			}
		}
		http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
		return
	}

	reply := func(inner string) {
		w.Header().Set("Content-Type", "text/xml")
		fmt.Fprintf(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><%sResponse>%s</%sResponse></soap:Body></soap:Envelope>`, method, inner, method)
	}
	facturacion := func(ok bool, code int, reception string) string {
		return fmt.Sprintf(`<RespuestaServicioFacturacion><transaccion>%t</transaccion><codigoEstado>%d</codigoEstado><codigoRecepcion>%s</codigoRecepcion></RespuestaServicioFacturacion>`, ok, code, reception)
	}

	switch method {
	case "verificarComunicacion":
		reply(`<return><transaccion>true</transaccion><mensajesList><codigo>926</codigo><descripcion>COMUNICACION EXITOSA</descripcion></mensajesList></return><RespuestaComunicacion><transaccion>true</transaccion><mensajesList><codigo>926</codigo><descripcion>COMUNICACION EXITOSA</descripcion></mensajesList></RespuestaComunicacion>`)
	case "recepcionFactura":
		cuf := firstCUF(decodeArchive(s.t, fields["archivo"], false))
		s.mu.Lock()
		s.accepted[cuf] = true
		s.mu.Unlock()
		reply(facturacion(true, 908, "REC-ONLINE"))
	case "verificacionEstadoFactura":
		if s.onlineAccepted(fields["cuf"]) {
			reply(facturacion(true, 690, "REC-ONLINE"))
			return
		}
		reply(`<RespuestaServicioFacturacion><transaccion>false</transaccion><codigoEstado>924</codigoEstado><mensajesList><codigo>924</codigo><descripcion>FACTURA NO REGISTRADA</descripcion></mensajesList></RespuestaServicioFacturacion>`)
	case "sincronizarListaActividadesDocumentoSector":
		reply(`<RespuestaListaActividadesDocumentoSector><transaccion>true</transaccion><listaActividadesDocumentoSector><codigoActividad>101010</codigoActividad><codigoDocumentoSector>1</codigoDocumentoSector><tipoDocumentoSector>FCV</tipoDocumentoSector></listaActividadesDocumentoSector></RespuestaListaActividadesDocumentoSector>`)
	case "cufd":
		s.mu.Lock()
		s.cufds++
		code := fmt.Sprintf("CUFD-RENOVADO-%d", s.cufds)
		s.mu.Unlock()
		reply(fmt.Sprintf(`<RespuestaCufd><transaccion>true</transaccion><codigo>%s</codigo><codigoControl>CTRL%d</codigoControl><direccion>Prueba</direccion><fechaVigencia>%s</fechaVigencia></RespuestaCufd>`, code, s.cufds, time.Now().Add(24*time.Hour).Format(time.RFC3339)))
	case "consultaEventoSignificativo":
		reply(`<RespuestaListaEventos><transaccion>false</transaccion><mensajesList><codigo>957</codigo><descripcion>NO EXISTEN EVENTOS</descripcion></mensajesList></RespuestaListaEventos>`)
	case "registroEventoSignificativo":
		var motivo int
		fmt.Sscan(fields["codigoMotivoEvento"], &motivo)
		s.mu.Lock()
		code := int64(777000 + len(s.regs) + 1)
		s.regs = append(s.regs, sinEventRegistration{Motivo: motivo, Cufd: fields["cufd"], CufdEvento: fields["cufdEvento"], Codigo: code})
		s.mu.Unlock()
		reply(fmt.Sprintf(`<RespuestaListaEventos><transaccion>true</transaccion><codigoRecepcionEventoSignificativo>%d</codigoRecepcionEventoSignificativo></RespuestaListaEventos>`, code))
	case "recepcionPaqueteFactura":
		var evento int64
		fmt.Sscan(fields["codigoEvento"], &evento)
		var cufs []string
		for _, doc := range decodeArchive(s.t, fields["archivo"], true) {
			cufs = append(cufs, firstCUF([]string{doc}))
		}
		s.mu.Lock()
		s.pkgs = append(s.pkgs, sinPackage{Evento: evento, CUFs: cufs})
		reception := fmt.Sprintf("PAQ-%d", len(s.pkgs))
		s.mu.Unlock()
		reply(facturacion(true, 901, reception))
	case "validacionRecepcionPaqueteFactura":
		reply(facturacion(true, 908, fields["codigoRecepcion"]))
	default:
		if !s.renewal.serve(w, raw) {
			s.t.Errorf("SIN simulado: método inesperado %q", method)
			http.Error(w, "unexpected", 500)
		}
	}
}

// soapCall devuelve el método del Body y sus campos hoja (primer valor).
func soapCall(raw []byte) (string, map[string]string) {
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	fields := map[string]string{}
	method, inBody, current := "", false, ""
	for {
		tok, err := decoder.Token()
		if err != nil {
			break
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if inBody && method == "" {
				method = el.Name.Local
			}
			if el.Name.Local == "Body" {
				inBody = true
			}
			current = el.Name.Local
		case xml.CharData:
			if v := strings.TrimSpace(string(el)); v != "" && current != "" {
				if _, seen := fields[current]; !seen {
					fields[current] = v
				}
			}
		case xml.EndElement:
			current = ""
		}
	}
	return method, fields
}

// decodeArchive abre el archivo base64+gzip; en paquetes además es un tar.
func decodeArchive(t *testing.T, archive string, tarball bool) []string {
	packed, err := base64.StdEncoding.DecodeString(archive)
	if err != nil {
		t.Errorf("archivo no es base64: %v", err)
		return nil
	}
	gz, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Errorf("archivo no es gzip: %v", err)
		return nil
	}
	defer gz.Close()
	if !tarball {
		doc, _ := io.ReadAll(gz)
		return []string{string(doc)}
	}
	var docs []string
	tr := tar.NewReader(gz)
	for {
		if _, err := tr.Next(); err != nil {
			if !errors.Is(err, io.EOF) {
				t.Errorf("tar inválido: %v", err)
			}
			break
		}
		doc, _ := io.ReadAll(tr)
		docs = append(docs, string(doc))
	}
	return docs
}

func firstCUF(docs []string) string {
	for _, doc := range docs {
		if m := cufInXML.FindStringSubmatch(doc); m != nil {
			return m[1]
		}
	}
	return ""
}

// seedContingencyCompany deja una empresa electrónica lista para vender: CUIS,
// CUFD vigente, certificado, catálogos sincronizados y un usuario owner.
func seedContingencyCompany(t *testing.T, a *App, db *gorm.DB, cfg config.Config, names ...string) (*domain.Company, []*models.PointOfSale, string) {
	t.Helper()
	token, err := a.cryptoSvc.EncryptString("local-fixture-token")
	if err != nil {
		t.Fatal(err)
	}
	activity := "101010"
	company := &domain.Company{CodigoActividad: &activity, Nit: fmt.Sprintf("77%08d", time.Now().UnixNano()%1e8), BusinessName: "CONTINGENCIA E2E", Ambiente: domain.EnvironmentPiloto, Modalidad: 1, Municipio: "La Paz", Direccion: "Prueba", EncryptedTokenDelegado: token}
	if err := a.companyRepo.Create(company); err != nil {
		t.Fatal(err)
	}
	uid := uuid.NewString()
	for _, v := range []any{&models.User{ID: uid, Email: uid + "@example.invalid", Name: "E2E", PasswordHash: "unused"}, &models.UserTenant{UserID: uid, TenantID: company.ID, Role: "owner", CreatedAt: time.Now()}} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	jwt, _, err := authn.NewJWTManager(cfg.JWTSecret, cfg.JWTIssuer, time.Hour).IssueAccessToken(uid, uid+"@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	cuisExpires := time.Now().Add(300 * 24 * time.Hour)
	var points []*models.PointOfSale
	for i, name := range names {
		cuis := "CUIS-" + name
		pos := &models.PointOfSale{ID: uuid.NewString(), CompanyId: company.ID, CodigoPuntoVenta: i, Description: name, Cuis: &cuis, CuisExpiresAt: &cuisExpires, IsActive: true, Status: "ACTIVE"}
		if err := db.Create(pos).Error; err != nil {
			t.Fatal(err)
		}
		cufd := &models.Cufd{ID: uuid.NewString(), PointOfSaleId: pos.ID, TenantId: company.ID, Cufd: "CUFD-ORIGINAL-" + name, CodigoControl: "ABCD", ValidFrom: time.Now().Add(-time.Hour), ValidTo: time.Now().Add(20 * time.Hour), Active: true}
		if err := db.Create(cufd).Error; err != nil {
			t.Fatal(err)
		}
		points = append(points, pos)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "E2E"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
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
	now := time.Now()
	if err := a.siatActividadDocSectorRepo.Replace(company.ID, []domain.SiatActividadDocSector{{CodigoActividad: "101010", CodigoDocumentoSector: 1, TipoDocumentoSector: "FCV"}}, now); err != nil {
		t.Fatal(err)
	}
	for _, pos := range points {
		for _, op := range []string{"actividades", "productosServicios", "actividadesDocumentoSector", "unidadMedida", "tipoMoneda", "tipoMetodoPago", "leyendasFactura"} {
			if err := a.syncStateRepo.Upsert(domain.CatalogSyncState{CompanyID: company.ID, PointOfSaleID: pos.ID, Operation: op, Status: "SUCCESS", RowsSaved: 1, SyncedAt: &now}); err != nil {
				t.Fatal(err)
			}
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
	return company, points, jwt
}
