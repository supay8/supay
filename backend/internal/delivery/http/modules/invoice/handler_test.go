package invoice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/adapters/siat"
	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/storage"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
)

type fileRepoForHandler struct{ file *domain.InvoiceFile }

func withTenant(req *http.Request, tenantID string) *http.Request {
	return req.WithContext(deliveryHttp.WithCompanyID(req.Context(), tenantID))
}

func (r *fileRepoForHandler) BelongsToCompany(_ context.Context, companyID, invoiceID string) (bool, error) {
	return companyID == "company1" && invoiceID == "invoice1", nil
}
func (r *fileRepoForHandler) CreateFile(_ context.Context, file *domain.InvoiceFile) error {
	r.file = file
	return nil
}
func (r *fileRepoForHandler) FindFile(_ context.Context, _, _, _ string) (*domain.InvoiceFile, error) {
	if r.file == nil {
		return nil, domain.ErrNotFound
	}
	return r.file, nil
}
func (r *fileRepoForHandler) DeleteFile(_ context.Context, _, _, _, storageKey string) error {
	if r.file != nil && r.file.StorageKey == storageKey {
		r.file = nil
	}
	return nil
}

func TestDownloadXMLStreamsOnlyOwnCompany(t *testing.T) {
	objects := storage.NewMemoryObjectStorage()
	files := usecase.NewInvoiceFileService(objects, &fileRepoForHandler{}, time.Minute)
	_, err := files.Save(context.Background(), "company1", "invoice1", "CUF", "xml", strings.NewReader("<signed/>"), 9)
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(&mockInvoiceService{})
	h.files = files
	router := chi.NewRouter()
	router.Get("/invoices/{id}/xml", h.downloadXML)
	for _, tc := range []struct {
		company string
		status  int
		body    string
	}{{"other", http.StatusNotFound, ""}, {"company1", http.StatusOK, "<signed/>"}} {
		req := httptest.NewRequest(http.MethodGet, "/invoices/invoice1/xml", nil)
		req = req.WithContext(deliveryHttp.WithCompanyID(req.Context(), tc.company))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s: status %d", tc.company, w.Code)
		}
		if tc.body != "" && w.Body.String() != tc.body {
			t.Fatalf("%s: body %q", tc.company, w.Body.String())
		}
	}
}

func TestMissingXMLDoesNotFallbackToDatabase(t *testing.T) {
	xml := "<legacy-database-copy/>"
	h := newHandler(&mockInvoiceService{getByIDFunc: func(string) (*domain.Invoice, error) { return &domain.Invoice{CompanyId: "company1", Xml: &xml}, nil }})
	h.files = usecase.NewInvoiceFileService(storage.NewMemoryObjectStorage(), &fileRepoForHandler{}, time.Minute)
	router := chi.NewRouter()
	router.Get("/invoices/{id}/xml", h.downloadXML)
	for _, tc := range []struct {
		company string
		status  int
	}{{"company1", http.StatusNotFound}, {"other", http.StatusNotFound}} {
		req := httptest.NewRequest(http.MethodGet, "/invoices/invoice1/xml", nil)
		req = req.WithContext(deliveryHttp.WithCompanyID(req.Context(), tc.company))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s: status %d", tc.company, w.Code)
		}
	}
}

type pdfGeneratorForHandler struct {
	files *usecase.InvoiceFileService
	calls int
}

func (g *pdfGeneratorForHandler) GenerateInvoicePDFWithContext(ctx context.Context, id string) ([]byte, error) {
	g.calls++
	_, err := g.files.Save(ctx, "company1", id, "CUF", "pdf", strings.NewReader("%PDF"), 4)
	return []byte("%PDF"), err
}

func TestPDFGenerationFallbackChecksCompany(t *testing.T) {
	files := usecase.NewInvoiceFileService(storage.NewMemoryObjectStorage(), &fileRepoForHandler{}, time.Minute)
	cuf := "CUF"
	h := newHandler(&mockInvoiceService{getByIDFunc: func(string) (*domain.Invoice, error) { return &domain.Invoice{CompanyId: "company1", Cuf: &cuf}, nil }})
	h.files = files
	generator := &pdfGeneratorForHandler{files: files}
	h.pdfGenerator = generator
	router := chi.NewRouter()
	router.Get("/invoices/{id}/pdf", h.downloadPDF)
	for _, tc := range []struct {
		company string
		status  int
	}{{"other", http.StatusNotFound}, {"company1", http.StatusOK}} {
		req := httptest.NewRequest(http.MethodGet, "/invoices/invoice1/pdf", nil)
		req = req.WithContext(deliveryHttp.WithCompanyID(req.Context(), tc.company))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s: status %d", tc.company, w.Code)
		}
		if tc.status == http.StatusOK && w.Body.String() != "%PDF" {
			t.Fatalf("pdf body: %q", w.Body.String())
		}
	}
	if generator.calls != 1 {
		t.Fatalf("generation called %d times", generator.calls)
	}
}

func TestSectoresEndpointDevuelveCatalogo(t *testing.T) {
	h := newHandler(&mockInvoiceService{})
	r := chi.NewRouter()
	r.Get("/invoices/sectores", h.sectores)

	req := withTenant(httptest.NewRequest(http.MethodGet, "/invoices/sectores", nil), "comp-1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, se esperaba 200", rec.Code)
	}
	var sectores []sectorDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &sectores); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(sectores) != len(siat.PerfilesSector()) {
		t.Fatalf("sectores=%d, se esperaban %d", len(sectores), len(siat.PerfilesSector()))
	}

	porCodigo := map[int]sectorDTO{}
	for _, s := range sectores {
		porCodigo[s.Codigo] = s
	}
	cv, ok := porCodigo[1]
	if !ok || cv.Ajuste || cv.TipoDocumento != 1 {
		t.Errorf("sector 1 mal serializado: %+v", cv)
	}
	nota, ok := porCodigo[24]
	if !ok || !nota.Ajuste || nota.TipoDocumento != 3 {
		t.Errorf("sector 24 mal serializado: %+v", nota)
	}
	conNombreEstudiante := false
	for _, c := range nota.Campos {
		if c.JSON == "numero_autorizacion_cuf" && c.Requerido {
			conNombreEstudiante = true
		}
	}
	if !conNombreEstudiante {
		t.Errorf("el sector 24 debe declarar numero_autorizacion_cuf requerido")
	}
}

func TestSectoresExponeSoportadoYEtiquetas(t *testing.T) {
	h := newHandler(&mockInvoiceService{})
	r := chi.NewRouter()
	r.Get("/invoices/sectores", h.sectores)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, withTenant(httptest.NewRequest(http.MethodGet, "/invoices/sectores", nil), "comp-1"))

	var sectores []sectorDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &sectores); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	for _, s := range sectores {
		estadoEsperado := "experimental"
		if s.Soportado && !s.Experimental {
			estadoEsperado = "soportado"
		}
		if s.Estado != estadoEsperado {
			t.Fatalf("sector %d: estado=%q, se esperaba %q", s.Codigo, s.Estado, estadoEsperado)
		}
		if s.Habilitado == nil {
			t.Fatalf("sector %d: falta habilitación del tenant autenticado", s.Codigo)
		}
		for _, c := range s.Campos {
			if c.Etiqueta == "" {
				t.Fatalf("sector %d: campo %s sin etiqueta", s.Codigo, c.JSON)
			}
		}
	}
	// el sector 1 debe venir soportado
	porCodigo := map[int]sectorDTO{}
	for _, s := range sectores {
		porCodigo[s.Codigo] = s
	}
	if s := porCodigo[1]; !s.Soportado {
		t.Fatal("sector 1 debe estar soportado")
	}
	// un campo curado debe traer ejemplo
	if s := porCodigo[24]; len(s.Campos) > 0 && s.Campos[0].Ejemplo == "" {
		t.Fatal("los campos curados del sector 24 deben traer ejemplo")
	}
}

func TestInvoiceHandlersOcultanFacturasDeOtroTenant(t *testing.T) {
	foreign := sampleInvoice()
	foreign.CompanyId = "tenant-b"
	sideEffects := 0
	svc := &mockInvoiceService{
		getByIDFunc: func(string) (*domain.Invoice, error) { return foreign, nil },
		emitFunc: func(context.Context, string) (*domain.Invoice, error) {
			sideEffects++
			return foreign, nil
		},
		verifyStatusFunc: func(context.Context, string) (*domain.Invoice, error) {
			sideEffects++
			return foreign, nil
		},
		annulFunc: func(context.Context, string, int) (*domain.Invoice, error) {
			sideEffects++
			return foreign, nil
		},
		revertAnnulFunc: func(context.Context, string) (*domain.Invoice, error) {
			sideEffects++
			return foreign, nil
		},
	}
	h := newHandler(svc)
	tests := []struct {
		name, method, route, target, body string
		handler                           http.HandlerFunc
	}{
		{"leer", http.MethodGet, "/invoices/{id}", "/invoices/inv-1", "", h.getByID},
		{"emitir", http.MethodPost, "/invoices/{id}/emit", "/invoices/inv-1/emit", "", h.emit},
		{"estado", http.MethodGet, "/invoices/{id}/siat-status", "/invoices/inv-1/siat-status", "", h.siatStatus},
		{"anular", http.MethodPost, "/invoices/{id}/annul", "/invoices/inv-1/annul", `{"codigoMotivo":1}`, h.annul},
		{"revertir", http.MethodPost, "/invoices/{id}/annul/revert", "/invoices/inv-1/annul/revert", "", h.revertAnnul},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := chi.NewRouter()
			r.Method(tc.method, tc.route, tc.handler)
			req := withTenant(httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body)), "tenant-a")
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
	if sideEffects != 0 {
		t.Fatalf("se ejecutaron %d operaciones sobre una factura ajena", sideEffects)
	}
}

func TestInvoiceListYSectoresUsanTenantAutenticado(t *testing.T) {
	var listedTenant, sectorsTenant string
	svc := &mockInvoiceService{
		listInvoicesFunc: func(filter domain.InvoiceListFilter) ([]*domain.Invoice, int64, error) {
			listedTenant = filter.TenantID
			return nil, 0, nil
		},
		sectoresFunc: func(companyID string) (map[int]bool, error) {
			sectorsTenant = companyID
			return map[int]bool{1: true}, nil
		},
	}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Get("/invoices", h.list)
	r.Get("/invoices/sectores", h.sectores)

	for _, target := range []string{
		"/invoices?posId=pos-b",
		"/invoices/sectores?companyId=tenant-b",
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, withTenant(httptest.NewRequest(http.MethodGet, target, nil), "tenant-a"))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d body=%s", target, rec.Code, rec.Body.String())
		}
	}
	if listedTenant != "tenant-a" || sectorsTenant != "tenant-a" {
		t.Fatalf("listado=%q sectores=%q", listedTenant, sectorsTenant)
	}
}

func TestInvoiceHandlerRequiereTenant(t *testing.T) {
	h := newHandler(&mockInvoiceService{})
	r := chi.NewRouter()
	r.Get("/invoices/{id}", h.getByID)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/invoices/inv-1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// ---- Mocks ----

type mockInvoiceService struct {
	createFunc        func(context.Context, usecase.CreateInvoiceRequest) (*domain.Invoice, error)
	createSimpleFunc  func(context.Context, usecase.MinimalInvoiceRequest) (*domain.Invoice, error)
	previewSimpleFunc func(context.Context, usecase.MinimalInvoiceRequest) (*usecase.InvoicePreview, error)
	emitSimpleFunc    func(context.Context, usecase.MinimalInvoiceRequest) (*domain.Invoice, error)
	getByIDFunc       func(string) (*domain.Invoice, error)
	listInvoicesFunc  func(domain.InvoiceListFilter) ([]*domain.Invoice, int64, error)
	emitFunc          func(context.Context, string) (*domain.Invoice, error)
	verifyStatusFunc  func(context.Context, string) (*domain.Invoice, error)
	annulFunc         func(context.Context, string, int) (*domain.Invoice, error)
	revertAnnulFunc   func(context.Context, string) (*domain.Invoice, error)
	sectoresFunc      func(string) (map[int]bool, error)
}

func (m *mockInvoiceService) Create(ctx context.Context, req usecase.CreateInvoiceRequest) (*domain.Invoice, error) {
	if m.createFunc != nil {
		return m.createFunc(ctx, req)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) CreateSimplified(ctx context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
	if m.createSimpleFunc != nil {
		return m.createSimpleFunc(ctx, req)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) PreviewSimplified(ctx context.Context, req usecase.MinimalInvoiceRequest) (*usecase.InvoicePreview, error) {
	if m.previewSimpleFunc != nil {
		return m.previewSimpleFunc(ctx, req)
	}
	return &usecase.InvoicePreview{PointOfSaleID: req.PointOfSaleID, Total: 100}, nil
}
func (m *mockInvoiceService) EmitSimplified(ctx context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
	if m.emitSimpleFunc != nil {
		return m.emitSimpleFunc(ctx, req)
	}
	inv := sampleInvoice()
	inv.Status = domain.InvoicePending
	return inv, nil
}
func (m *mockInvoiceService) GetByID(_ context.Context, id string) (*domain.Invoice, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(id)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) ListInvoices(filter domain.InvoiceListFilter) ([]*domain.Invoice, int64, error) {
	if m.listInvoicesFunc != nil {
		return m.listInvoicesFunc(filter)
	}
	return []*domain.Invoice{sampleInvoice()}, 1, nil
}
func (m *mockInvoiceService) Emit(ctx context.Context, id string) (*domain.Invoice, error) {
	if m.emitFunc != nil {
		return m.emitFunc(ctx, id)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) VerifyStatus(ctx context.Context, id string) (*domain.Invoice, error) {
	if m.verifyStatusFunc != nil {
		return m.verifyStatusFunc(ctx, id)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) Annul(ctx context.Context, id string, codigoMotivo int) (*domain.Invoice, error) {
	if m.annulFunc != nil {
		return m.annulFunc(ctx, id, codigoMotivo)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) RevertAnnul(ctx context.Context, id string) (*domain.Invoice, error) {
	if m.revertAnnulFunc != nil {
		return m.revertAnnulFunc(ctx, id)
	}
	return sampleInvoice(), nil
}
func (m *mockInvoiceService) SectoresHabilitados(companyID string) (map[int]bool, error) {
	if m.sectoresFunc != nil {
		return m.sectoresFunc(companyID)
	}
	return map[int]bool{1: true}, nil
}

func sampleInvoice() *domain.Invoice {
	now := time.Now()
	siatMensajes := "[{\"codigo\":1007,\"descripcion\":\"DIRECCION NO CORRESPONDE A PADRON\"}]"
	cuf := "CUF-123"
	xml := "<xml/>"
	return &domain.Invoice{
		ID:            "inv-1",
		CompanyId:     "comp-1",
		CustomerId:    "cust-1",
		PointOfSaleId: "pos-1",
		CufdId:        "cufd-1",
		InvoiceNumber: 42,
		Status:        domain.InvoiceAccepted,
		Cuf:           &cuf,
		Subtotal:      100,
		Total:         100,
		IssueDate:     now,
		CreatedAt:     now,
		Customer: domain.Customer{
			ID:             "cust-1",
			DocumentType:   "CI",
			DocumentNumber: "1234567",
			Name:           "Juan Perez",
		},
		Company: domain.Company{
			ID:           "comp-1",
			Nit:          "9971522011",
			BusinessName: "EMPRESA PILOTO SRL",
		},
		PointOfSale: domain.PointOfSale{
			ID:               "pos-1",
			CodigoSucursal:   0,
			CodigoPuntoVenta: 3,
		},
		CufdRecord: domain.Cufd{
			ID:   "cufd-1",
			Cufd: "CUFD-XYZ",
		},
		Xml:          &xml,
		XmlHash:      strPtr("hash-1"),
		SiatMensajes: &siatMensajes,
		Items: []domain.InvoiceItem{{
			ID:          "item-1",
			Code:        "P001",
			Description: "Producto",
			Quantity:    1,
			UnitPrice:   100,
			Subtotal:    100,
		}},
	}
}

func strPtr(s string) *string { return &s }

// ---- Tests ----

func TestCreateReturnsSlimDTO(t *testing.T) {
	svc := &mockInvoiceService{}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices", h.create)

	body := `{"posId":"pos-1","customerId":"cust-1","items":[{"code":"P001","description":"Producto","quantity":1,"unitPrice":100}]}`
	req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices", strings.NewReader(body)), "comp-1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, se esperaba 201", rec.Code)
	}
	var dto invoiceDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if dto.ID != "inv-1" {
		t.Errorf("id=%q", dto.ID)
	}
	if dto.Xml != nil {
		t.Error("respuesta slim no debe incluir xml por defecto")
	}
	if dto.Company != nil {
		t.Error("respuesta slim no debe incluir company por defecto")
	}
	if dto.Customer.Name == "" {
		t.Error("customer mínimo debe incluir name")
	}
	if len(dto.SiatMensajes) == 0 || dto.SiatMensajes[0].Codigo != 1007 {
		t.Error("siat_mensajes debe venir parseado como array")
	}
}

func TestCreateWithInclude(t *testing.T) {
	svc := &mockInvoiceService{}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices", h.create)

	body := `{"posId":"pos-1","customerId":"cust-1","items":[{"code":"P001","description":"Producto","quantity":1,"unitPrice":100}]}`
	req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices?include=xml,company", strings.NewReader(body)), "comp-1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, se esperaba 201", rec.Code)
	}
	var dto invoiceDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if dto.Xml == nil || *dto.Xml != "<xml/>" {
		t.Error("?include=xml no expuso el xml")
	}
	if dto.Company == nil || dto.Company.ID != "comp-1" {
		t.Error("?include=company no expuso la empresa")
	}
}

func TestCreateIgnoresLegacyRequestKey(t *testing.T) {
	svc := &mockInvoiceService{}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices", h.create)

	body := `{"posId":"pos-1","customerId":"cust-1","items":[{"code":"P001","description":"Producto","quantity":1,"unitPrice":100}]}`
	req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices", strings.NewReader(body)), "comp-1")
	req.Header.Set("Idempotency-Key", "orden-123")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, se esperaba 201 independientemente del header retirado", rec.Code)
	}
}

func TestCreateEmitTrue(t *testing.T) {
	emitted := sampleInvoice()
	emitted.Status = domain.InvoiceAccepted
	var emitCalled bool
	svc := &mockInvoiceService{
		createFunc: func(_ context.Context, _ usecase.CreateInvoiceRequest) (*domain.Invoice, error) {
			created := sampleInvoice()
			created.Status = domain.InvoicePending
			return created, nil
		},
		emitFunc: func(_ context.Context, id string) (*domain.Invoice, error) {
			emitCalled = true
			if id != "inv-1" {
				t.Errorf("emit id=%q, se esperaba inv-1", id)
			}
			return emitted, nil
		},
	}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices", h.create)

	body := `{"posId":"pos-1","customerId":"cust-1","emit":true,"items":[{"code":"P001","description":"Producto","quantity":1,"unitPrice":100}]}`
	req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices", strings.NewReader(body)), "comp-1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, se esperaba 200", rec.Code)
	}
	if !emitCalled {
		t.Fatal("Emit no fue invocado")
	}
	var dto invoiceDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if dto.Status != domain.InvoiceAccepted {
		t.Errorf("status=%s", dto.Status)
	}
	if location := rec.Header().Get("Location"); location != "/invoices/inv-1" {
		t.Errorf("Location=%q", location)
	}
}

func TestEmitRechazoIncluyeInvoiceID(t *testing.T) {
	svc := &mockInvoiceService{
		emitFunc: func(_ context.Context, id string) (*domain.Invoice, error) {
			return nil, &usecase.EmissionRejectedError{
				CodigoEstado: 902,
				Mensajes:     []ports.FiscalMessage{{Codigo: 123, Descripcion: "rechazo"}},
			}
		},
	}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices/{id}/emit", h.emit)

	req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices/inv-42/emit", nil), "comp-1")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d, se esperaba 422", rec.Code)
	}
	type errorEnvelope struct {
		Error struct {
			Code      string `json:"code"`
			Message   string `json:"message"`
			InvoiceID string `json:"invoiceId"`
		} `json:"error"`
	}
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if env.Error.InvoiceID != "inv-42" {
		t.Errorf("invoiceId=%q, se esperaba inv-42", env.Error.InvoiceID)
	}
}

func TestEmitDevuelveResultadoSincrono(t *testing.T) {
	emitted := sampleInvoice()
	emitted.Status = domain.InvoiceAccepted
	h := newHandler(&mockInvoiceService{emitFunc: func(context.Context, string) (*domain.Invoice, error) {
		return emitted, nil
	}})
	r := chi.NewRouter()
	r.Post("/invoices/{id}/emit", h.emit)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, withTenant(httptest.NewRequest(http.MethodPost, "/invoices/inv-1/emit", nil), "comp-1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, se esperaba 200", rec.Code)
	}
	if location := rec.Header().Get("Location"); location != "/invoices/inv-1" {
		t.Fatalf("Location=%q", location)
	}
}

func TestDownloadXML(t *testing.T) {
	svc := &mockInvoiceService{}
	h := newHandler(svc)
	objects := storage.NewMemoryObjectStorage()
	h.files = usecase.NewInvoiceFileService(objects, &fileRepoForHandler{}, time.Minute)
	if _, err := h.files.Save(context.Background(), "company1", "invoice1", "CUF", "xml", strings.NewReader("<xml/>"), 6); err != nil {
		t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Get("/invoices/{id}/xml", h.downloadXML)

	req := httptest.NewRequest(http.MethodGet, "/invoices/invoice1/xml", nil)
	req = req.WithContext(deliveryHttp.WithCompanyID(req.Context(), "company1"))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, se esperaba 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/xml" {
		t.Errorf("Content-Type=%q", ct)
	}
	if !strings.Contains(rec.Body.String(), "<xml/>") {
		t.Errorf("body=%q", rec.Body.String())
	}
}

func TestCreateEmitCreatesNewInvoiceForEachRequest(t *testing.T) {
	var emitCalls int
	svc := &mockInvoiceService{
		createFunc: func(_ context.Context, _ usecase.CreateInvoiceRequest) (*domain.Invoice, error) {
			inv := sampleInvoice()
			inv.Status = domain.InvoicePending
			return inv, nil
		},
		emitFunc: func(_ context.Context, id string) (*domain.Invoice, error) {
			emitCalls++
			emitted := sampleInvoice()
			emitted.Status = domain.InvoiceAccepted
			return emitted, nil
		},
	}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices", h.create)

	body := `{"posId":"pos-1","customerId":"cust-1","emit":true,"items":[{"code":"P001","description":"Producto","quantity":1,"unitPrice":100}]}`
	expectedStatuses := []int{http.StatusOK, http.StatusOK}
	for i := 0; i < 2; i++ {
		req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices", strings.NewReader(body)), "comp-1")
		req.Header.Set("Idempotency-Key", "orden-emit-1")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != expectedStatuses[i] {
			t.Fatalf("request %d: status=%d, se esperaba %d", i+1, rec.Code, expectedStatuses[i])
		}
	}
	if emitCalls != 2 {
		t.Errorf("emitCalls=%d, se esperaba 2 creaciones independientes", emitCalls)
	}
}

func TestGetByIDExponeCamposSectoriales(t *testing.T) {
	inv := sampleInvoice()
	nombre := "María Fernanda Quispe"
	periodo := "GESTION 1/2026"
	sectorData := json.RawMessage(`{"nombreEstudiante":"María"}`)
	modalidad := 2
	refID := "inv-original-1"
	eventID := "evt-1"
	cufdID := "cufd-9"
	inv.CodigoDocumentoSector = 11
	inv.NombreEstudiante = &nombre
	inv.PeriodoFacturado = &periodo
	inv.SectorData = sectorData
	inv.Modalidad = modalidad
	inv.AjustaFacturaId = &refID
	inv.ContingencyEventId = &eventID
	inv.CufdId = cufdID

	svc := &mockInvoiceService{
		getByIDFunc: func(id string) (*domain.Invoice, error) {
			return inv, nil
		},
	}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Get("/invoices/{id}", h.getByID)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, withTenant(httptest.NewRequest(http.MethodGet, "/invoices/inv-1", nil), "comp-1"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, se esperaba 200", rec.Code)
	}
	var dto invoiceDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &dto); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if dto.NombreEstudiante == nil || *dto.NombreEstudiante != nombre {
		t.Error("nombre_estudiante no expuesto")
	}
	if dto.PeriodoFacturado == nil || *dto.PeriodoFacturado != periodo {
		t.Error("periodo_facturado no expuesto")
	}
	if len(dto.SectorData) == 0 {
		t.Error("sector_data no expuesto")
	}
	if dto.Modalidad != modalidad {
		t.Errorf("modalidad=%d", dto.Modalidad)
	}
	if dto.AjustaFacturaId == nil || *dto.AjustaFacturaId != refID {
		t.Error("ajusta_factura_id no expuesto")
	}
	if dto.ContingencyEventId == nil || *dto.ContingencyEventId != eventID {
		t.Error("contingency_event_id no expuesto")
	}
	custVal := dto.CustomerId
	if dto.CufdId != cufdID || dto.CompanyId != "comp-1" || dto.PointOfSaleId != "pos-1" || custVal != "cust-1" {
		t.Errorf("referencias incompletas: company=%q pos=%q customer=%q cufd=%q",
			dto.CompanyId, dto.PointOfSaleId, custVal, dto.CufdId)
	}
}

func TestCreateIgnoresOversizedLegacyRequestKey(t *testing.T) {
	svc := &mockInvoiceService{}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/invoices", h.create)

	body := bytes.NewBufferString(`{"posId":"pos-1","customerId":"cust-1","items":[]}`)
	req := withTenant(httptest.NewRequest(http.MethodPost, "/invoices", body), "comp-1")
	req.Header.Set("Idempotency-Key", strings.Repeat("x", 101))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d, se esperaba 201", rec.Code)
	}
}

func TestV1DecodesAdjustmentOptionsAndRejectsPaymentTypos(t *testing.T) {
	body := `{"posId":"pos-1","customer":{"id":"cust-1"},"items":[{"sku":"SKU-1","quantity":1,"price":100,"data":{"marca_ice":1}}],"sector":"24","layout":"nota_credito_debito","referenceInvoiceId":"original-1","payment":{"methodCode":1,"currencyCode":2,"exchangeRate":6.96}}`
	req, err := decodeMinimalInvoice(httptest.NewRequest(http.MethodPost, "/v1/invoices", strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	if req.ReferenceInvoiceID == nil || *req.ReferenceInvoiceID != "original-1" || req.Layout != "nota_credito_debito" || req.Payment == nil || req.Payment.ExchangeRate != 6.96 {
		t.Fatalf("lost options: %+v", req)
	}
	typo := strings.Replace(body, "exchangeRate", "exhangeRate", 1)
	if _, err := decodeMinimalInvoice(httptest.NewRequest(http.MethodPost, "/v1/invoices", strings.NewReader(typo))); err == nil {
		t.Fatal("unknown payment field accepted")
	}
}

func TestV1EmitDevuelveResultadoSincrono(t *testing.T) {
	svc := &mockInvoiceService{emitSimpleFunc: func(_ context.Context, _ usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
		inv := sampleInvoice()
		inv.Status = domain.InvoiceAccepted
		return inv, nil
	}}
	h := newHandler(svc)
	r := chi.NewRouter()
	r.Post("/v1/invoices/emit", h.emitV1)

	body := `{"posId":"pos-1","customer":{"id":"cust-1"},"items":[{"sku":"SKU-1","quantity":1,"price":100}]}`
	req := withTenant(httptest.NewRequest(http.MethodPost, "/v1/invoices/emit", strings.NewReader(body)), "comp-1")
	req.Header.Set("Idempotency-Key", "sale-42")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Location"); got != "/v1/invoices/inv-1" {
		t.Fatalf("Location=%q", got)
	}
}

func TestV1RechazaCamposFueraDelContrato(t *testing.T) {
	h := newHandler(&mockInvoiceService{})
	r := chi.NewRouter()
	r.Post("/v1/invoices/emit", h.emitV1)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, withTenant(httptest.NewRequest(http.MethodPost, "/v1/invoices/emit", strings.NewReader(`{"posId":"pos-1","customer":{},"items":[],"codigoMoneda":1}`)), "comp-1"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, se esperaba 400", rec.Code)
	}
}

func TestInvoiceRoutesKeepDirectEmissionAndExcludePreview(t *testing.T) {
	for _, versioned := range []bool{false, true} {
		calls := 0
		svc := &mockInvoiceService{emitSimpleFunc: func(_ context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
			calls++
			if req.PointOfSaleID != "pos-1" || req.Customer.DocumentNumber != "123" {
				t.Fatalf("unexpected request: %+v", req)
			}
			return sampleInvoice(), nil
		}}
		module := &Module{h: newHandler(svc)}
		router := chi.NewRouter()
		register := module.RegisterRoutes
		if versioned {
			register = module.RegisterV1Routes
		}
		router.Route("/invoices", register)
		for _, path := range []string{"/invoices/preview"} {
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, withTenant(httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`)), "comp-1"))
			if recorder.Code != http.StatusNotFound && recorder.Code != http.StatusMethodNotAllowed {
				t.Fatalf("removed route %s returned %d", path, recorder.Code)
			}
		}
		if calls != 0 {
			t.Fatal("removed routes invoked emission")
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, withTenant(httptest.NewRequest(http.MethodPost, "/invoices/emit", strings.NewReader(`{"posId":"pos-1","customer":{"documentNumber":"123"},"items":[]}`)), "comp-1"))
		if recorder.Code != http.StatusOK || calls != 1 {
			t.Fatalf("emit status=%d calls=%d", recorder.Code, calls)
		}
		var response map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response["posId"] == nil || response["invoiceNumber"] == nil || response["point_of_sale_id"] != nil {
			t.Fatalf("unexpected response contract: %s", recorder.Body.String())
		}
	}
}

func TestDirectEmissionErrorPreservesCreatedInvoiceID(t *testing.T) {
	svc := &mockInvoiceService{emitSimpleFunc: func(context.Context, usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
		return sampleInvoice(), errors.New("SIAT unavailable")
	}}
	recorder := httptest.NewRecorder()
	newHandler(svc).emitV1(recorder, withTenant(httptest.NewRequest(http.MethodPost, "/v1/invoices/emit", strings.NewReader(`{"posId":"pos-1","customer":{},"items":[]}`)), "comp-1"))
	if recorder.Code != http.StatusInternalServerError || recorder.Header().Get("Location") != "/v1/invoices/inv-1" {
		t.Fatalf("missing reconciliation URL: %d %v", recorder.Code, recorder.Header())
	}
	var body struct {
		Error struct {
			InvoiceID string `json:"invoiceId"`
		} `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.InvoiceID != "inv-1" {
		t.Fatalf("missing invoice ID: %s", recorder.Body.String())
	}
}

func TestInvoiceListSupportsBoundedTenantWideFilters(t *testing.T) {
	var received domain.InvoiceListFilter
	svc := &mockInvoiceService{listInvoicesFunc: func(filter domain.InvoiceListFilter) ([]*domain.Invoice, int64, error) {
		received = filter
		return nil, 500000, nil
	}}
	request := withTenant(httptest.NewRequest(http.MethodGet, "/invoices?companyId=other&status=PENDING,SENDING&q=Cliente&limit=5&offset=40", nil), "tenant-authenticated")
	recorder := httptest.NewRecorder()
	newHandler(svc).list(recorder, request)
	if recorder.Code != 200 {
		t.Fatalf("%d: %s", recorder.Code, recorder.Body.String())
	}
	if received.TenantID != "tenant-authenticated" || received.PointOfSaleID != "" || received.Query != "Cliente" || received.Limit != 5 || received.Offset != 40 || len(received.Statuses) != 2 {
		t.Fatalf("filter: %+v", received)
	}
	var page struct {
		Total  int
		Limit  int
		Offset int
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 500000 || page.Limit != 5 || page.Offset != 40 {
		t.Fatalf("page: %+v", page)
	}
}

func TestDraftRoutesPersistWithoutEmission(t *testing.T) {
	for _, versioned := range []bool{false, true} {
		calls := 0
		svc := &mockInvoiceService{
			createSimpleFunc: func(ctx context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
				calls++
				if req.PointOfSaleID != "pos-1" || req.Customer.DocumentNumber != "1234567" || len(req.Items) != 1 || req.Items[0].Price != 100 {
					t.Fatalf("wrong draft request: %+v", req)
				}
				inv := sampleInvoice()
				inv.Status = domain.InvoicePending
				return inv, nil
			},
			emitSimpleFunc: func(context.Context, usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
				t.Fatal("draft invoked direct emission")
				return nil, nil
			},
			emitFunc: func(context.Context, string) (*domain.Invoice, error) {
				t.Fatal("draft invoked emission")
				return nil, nil
			},
		}
		module := &Module{h: newHandler(svc)}
		router := chi.NewRouter()
		register := module.RegisterRoutes
		if versioned {
			register = module.RegisterV1Routes
		}
		router.Route("/invoices", register)
		body := `{"posId":"pos-1","customer":{"documentType":"CI","documentNumber":"1234567","name":"Cliente"},"items":[{"sku":"TEST","description":"Prueba","codigoActividad":"8550100","codigoProductoSin":1004411,"unidadMedida":57,"quantity":1,"price":100}],"sector":"1"}`
		for _, path := range []string{"/invoices", "/invoices/"} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, withTenant(httptest.NewRequest("POST", path, strings.NewReader(body)), "comp-1"))
			if rec.Code != 201 || rec.Header().Get("Location") != "/v1/invoices/inv-1" {
				t.Fatalf("path=%s status=%d body=%s", path, rec.Code, rec.Body)
			}
			var out struct {
				Status string `json:"status"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Status != "PENDING" {
				t.Fatalf("draft status=%s err=%v", out.Status, err)
			}
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, withTenant(httptest.NewRequest("POST", "/invoices", strings.NewReader(strings.TrimSuffix(body, "}")+`,"emit":true}`)), "comp-1"))
		if rec.Code != 400 || calls != 2 {
			t.Fatalf("unexpected creation/emission: calls=%d status=%d", calls, rec.Code)
		}
		emissions := 0
		svc.emitFunc = func(ctx context.Context, id string) (*domain.Invoice, error) {
			emissions++
			if id != "inv-1" {
				t.Fatalf("wrong draft ID: %s", id)
			}
			return sampleInvoice(), nil
		}
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, withTenant(httptest.NewRequest("POST", "/invoices/inv-1/emit", nil), "comp-1"))
		if rec.Code != 200 || emissions != 1 || calls != 2 {
			t.Fatalf("draft emit route: status=%d emissions=%d creations=%d", rec.Code, emissions, calls)
		}
	}
}

func TestCreateV1AcceptsOfflineFlagAndReturnsSignedOfflineInvoice(t *testing.T) {
	svc := &mockInvoiceService{createSimpleFunc: func(ctx context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
		if !req.Offline {
			t.Fatal("offline flag was dropped")
		}
		inv := sampleInvoice()
		inv.Status = domain.InvoiceOffline
		inv.EmissionType = "OFFLINE"
		return inv, nil
	}, emitSimpleFunc: func(context.Context, usecase.MinimalInvoiceRequest) (*domain.Invoice, error) {
		t.Fatal("unexpected online emission")
		return nil, nil
	}}
	router := chi.NewRouter()
	module := &Module{h: newHandler(svc)}
	router.Route("/v1/invoices", module.RegisterV1Routes)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, withTenant(httptest.NewRequest("POST", "/v1/invoices?include=xml", strings.NewReader(`{"posId":"pos-1","offline":true,"customer":{"documentNumber":"1234567"},"items":[]}`)), "comp-1"))
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"status":"OFFLINE"`) || !strings.Contains(rec.Body.String(), `"xml":`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body)
	}
}
