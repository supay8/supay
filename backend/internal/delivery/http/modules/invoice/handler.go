package invoice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	deliveryHttp "github.com/brandsrx/supay/internal/delivery/http"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/go-chi/chi/v5"
)

// invoiceService es el contrato de operaciones de facturas expuesto por el
// usecase. El handler depende de la interfaz para facilitar tests con mocks.
type invoiceService interface {
	Create(ctx context.Context, req usecase.CreateInvoiceRequest) (*domain.Invoice, error)
	CreateSimplified(ctx context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error)
	EmitSimplified(ctx context.Context, req usecase.MinimalInvoiceRequest) (*domain.Invoice, error)
	GetByID(ctx context.Context, id string) (*domain.Invoice, error)
	ListInvoices(filter domain.InvoiceListFilter) ([]*domain.Invoice, int64, error)
	ports.InvoiceEmitter
	VerifyStatus(ctx context.Context, id string) (*domain.Invoice, error)
	Annul(ctx context.Context, id string, codigoMotivo int) (*domain.Invoice, error)
	RevertAnnul(ctx context.Context, id string) (*domain.Invoice, error)
	SectoresHabilitados(companyID string) (map[int]bool, error)
}

func decodeMinimalInvoice(r *http.Request) (usecase.MinimalInvoiceRequest, error) {
	var req usecase.MinimalInvoiceRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return req, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return req, errors.New("solo se permite un objeto JSON")
		}
		return req, err
	}
	return req, nil
}

// createV1 persists a draft without submitting the invoice to the SIN.
func (h *handler) createV1(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return
	}
	req, err := decodeMinimalInvoice(r)
	if err != nil {
		deliveryHttp.RespondValidation(w, "payload JSON inválido: "+err.Error())
		return
	}
	inv, err := h.uc.CreateSimplified(r.Context(), req)
	if err != nil {
		if inv != nil && inv.ID != "" {
			w.Header().Set("Location", "/v1/invoices/"+inv.ID)
			deliveryHttp.RespondErrorWithInvoiceID(w, err, inv.ID)
		} else {
			deliveryHttp.RespondError(w, err)
		}
		return
	}
	if !h.respondIfOwned(w, inv, tenantID) {
		return
	}
	w.Header().Set("Location", "/v1/invoices/"+inv.ID)
	deliveryHttp.WriteJSON(w, http.StatusCreated, toInvoiceDTO(inv, parseIncludes(r.URL.Query().Get("include"))))
}

func (h *handler) emitV1(w http.ResponseWriter, r *http.Request) {
	if _, ok := deliveryHttp.RequireTenant(w, r); !ok {
		return
	}
	req, err := decodeMinimalInvoice(r)
	if err != nil {
		deliveryHttp.RespondValidation(w, "payload JSON inválido: "+err.Error())
		return
	}
	inv, err := h.uc.EmitSimplified(r.Context(), req)
	if err != nil {
		log.Println("---------")
		log.Println(err)
		if inv != nil && inv.ID != "" {
			w.Header().Set("Location", "/v1/invoices/"+inv.ID)
			deliveryHttp.RespondErrorWithInvoiceID(w, err, inv.ID)
		} else {
			deliveryHttp.RespondError(w, err)
		}
		return
	}
	w.Header().Set("Location", "/v1/invoices/"+inv.ID)
	deliveryHttp.WriteJSON(w, http.StatusOK, toInvoiceDTO(inv, parseIncludes(r.URL.Query().Get("include"))))
}

type handler struct {
	uc           invoiceService
	files        *usecase.InvoiceFileService
	pdfGenerator interface {
		GenerateInvoicePDFWithContext(context.Context, string) ([]byte, error)
	}
}

func newHandler(uc invoiceService) *handler {
	return &handler{uc: uc}
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	if _, ok := deliveryHttp.RequireTenant(w, r); !ok {
		return
	}
	var req usecase.CreateInvoiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		deliveryHttp.RespondValidation(w, "payload JSON inválido: "+err.Error())
		return
	}

	inv, err := h.uc.Create(r.Context(), req)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}

	status := http.StatusCreated

	if req.Emit && inv.Status == domain.InvoicePending {
		inv, err = h.uc.Emit(r.Context(), inv.ID)
		if err != nil {
			deliveryHttp.RespondErrorWithInvoiceID(w, err, inv.ID)
			return
		}
		status = http.StatusOK
		w.Header().Set("Location", "/invoices/"+inv.ID)
	}

	includes := parseIncludes(r.URL.Query().Get("include"))
	deliveryHttp.WriteJSON(w, status, toInvoiceDTO(inv, includes))
}

func (h *handler) getByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	_, inv, ok := h.requireOwnedInvoice(w, r, id)
	if !ok {
		return
	}
	includes := parseIncludes(r.URL.Query().Get("include"))
	if err := h.attachRequestedXML(r.Context(), inv, includes); err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, toInvoiceDTO(inv, includes))
}

func (h *handler) attachRequestedXML(ctx context.Context, inv *domain.Invoice, includes map[string]bool) error {
	if inv == nil || !includes["xml"] || inv.Xml != nil || inv.Cuf == nil || strings.TrimSpace(*inv.Cuf) == "" {
		return nil
	}
	if h.files == nil {
		return domain.NewConflictError("el storage de documentos fiscales no está configurado")
	}
	data, file, err := h.files.ReadAll(ctx, inv.CompanyId, inv.ID, "xml")
	if err != nil {
		return err
	}
	xml := string(data)
	inv.Xml = &xml
	inv.XmlHash = &file.SHA256
	return nil
}

// list expone GET /invoices: listado paginado del tenant con POS y filtros
// opcionales de estado y rango de emisión. Nunca devuelve xml/archivo; para
// el XML usá GET /invoices/{id}.
func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	pointOfSaleID := query.Get("posId")
	filter := domain.InvoiceListFilter{TenantID: tenantID, PointOfSaleID: pointOfSaleID, Limit: usecase.InvoiceListDefaultLimit, Query: query.Get("q")}
	var statuses []domain.InvoiceStatus
	for _, raw := range query["status"] {
		if raw == "" {
			continue
		}
		for _, value := range strings.Split(raw, ",") {
			statuses = append(statuses, domain.InvoiceStatus(strings.TrimSpace(value)))
		}
	}
	if len(statuses) == 1 {
		filter.Status = &statuses[0]
	} else {
		filter.Statuses = statuses
	}
	if from := query.Get("from"); from != "" {
		t, err := time.Parse(time.RFC3339, from)
		if err != nil {
			deliveryHttp.RespondValidation(w, "from inválido: usar formato RFC3339 (ej: 2026-08-24T00:00:00-04:00)")
			return
		}
		filter.From = &t
	}
	if to := query.Get("to"); to != "" {
		t, err := time.Parse(time.RFC3339, to)
		if err != nil {
			deliveryHttp.RespondValidation(w, "to inválido: usar formato RFC3339 (ej: 2026-08-24T23:59:59-04:00)")
			return
		}
		filter.To = &t
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 {
			deliveryHttp.RespondValidation(w, "limit debe ser un entero mayor a cero")
			return
		}
		if limit > usecase.InvoiceListMaxLimit {
			limit = usecase.InvoiceListMaxLimit
		}
		filter.Limit = limit
	}
	if raw := query.Get("offset"); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 {
			deliveryHttp.RespondValidation(w, "offset debe ser un entero mayor o igual a cero")
			return
		}
		filter.Offset = offset
	}

	list, total, err := h.uc.ListInvoices(filter)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}

	dtos := make([]invoiceDTO, 0, len(list))
	for _, inv := range list {
		if inv == nil || inv.CompanyId != tenantID {
			deliveryHttp.RespondError(w, domain.NewNotFoundError("factura no encontrada"))
			return
		}
		dtos = append(dtos, toInvoiceDTO(inv, nil))
	}
	deliveryHttp.RespondList(w, dtos, int(total), filter.Limit, filter.Offset)
}

func (h *handler) emit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	tenantID, _, ok := h.requireOwnedInvoice(w, r, id)
	if !ok {
		return
	}
	inv, err := h.uc.Emit(r.Context(), id)
	if err != nil {
		deliveryHttp.RespondErrorWithInvoiceID(w, err, id)
		return
	}
	if !h.respondIfOwned(w, inv, tenantID) {
		return
	}
	includes := parseIncludes(r.URL.Query().Get("include"))
	w.Header().Set("Location", "/invoices/"+inv.ID)
	deliveryHttp.WriteJSON(w, http.StatusOK, toInvoiceDTO(inv, includes))
}

func (h *handler) siatStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	tenantID, _, ok := h.requireOwnedInvoice(w, r, id)
	if !ok {
		return
	}
	inv, err := h.uc.VerifyStatus(r.Context(), id)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	if !h.respondIfOwned(w, inv, tenantID) {
		return
	}
	includes := parseIncludes(r.URL.Query().Get("include"))
	deliveryHttp.WriteJSON(w, http.StatusOK, toInvoiceDTO(inv, includes))
}

func (h *handler) annul(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	tenantID, _, ok := h.requireOwnedInvoice(w, r, id)
	if !ok {
		return
	}
	var req struct {
		CodigoMotivo int `json:"codigoMotivo"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		deliveryHttp.RespondValidation(w, "payload JSON inválido: "+err.Error())
		return
	}
	inv, err := h.uc.Annul(r.Context(), id, req.CodigoMotivo)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	if !h.respondIfOwned(w, inv, tenantID) {
		return
	}
	includes := parseIncludes(r.URL.Query().Get("include"))
	deliveryHttp.WriteJSON(w, http.StatusOK, toInvoiceDTO(inv, includes))
}

func (h *handler) revertAnnul(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	tenantID, _, ok := h.requireOwnedInvoice(w, r, id)
	if !ok {
		return
	}
	inv, err := h.uc.RevertAnnul(r.Context(), id)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}
	if !h.respondIfOwned(w, inv, tenantID) {
		return
	}
	includes := parseIncludes(r.URL.Query().Get("include"))
	deliveryHttp.WriteJSON(w, http.StatusOK, toInvoiceDTO(inv, includes))
}

// downloadXML expone GET /invoices/{id}/xml: devuelve el XML firmado generado
// por el SIAT. Solo disponible para facturas ya emitidas.
func (h *handler) downloadXML(w http.ResponseWriter, r *http.Request) {
	h.downloadFile(w, r, "xml")
}

func (h *handler) downloadPDF(w http.ResponseWriter, r *http.Request) {
	h.downloadFile(w, r, "pdf")
}

func (h *handler) downloadFile(w http.ResponseWriter, r *http.Request, kind string) {
	id := chi.URLParam(r, "id")
	if id == "" {
		deliveryHttp.RespondValidation(w, "el id es obligatorio")
		return
	}
	companyID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return
	}
	if h.files != nil {
		// Refresh a PDF whose SIAT status changed before streaming its current
		// immutable version. Check ownership before calling the PDF service.
		if kind == "pdf" && h.uc != nil && h.pdfGenerator != nil {
			inv, lookupErr := h.uc.GetByID(r.Context(), id)
			if lookupErr != nil {
				deliveryHttp.RespondError(w, lookupErr)
				return
			}
			if inv == nil || inv.CompanyId != companyID {
				http.NotFound(w, r)
				return
			}
			if _, err := h.pdfGenerator.GenerateInvoicePDFWithContext(r.Context(), id); err != nil {
				deliveryHttp.RespondError(w, err)
				return
			}
		}
		body, info, err := h.files.Open(r.Context(), companyID, id, kind)
		if errors.Is(err, domain.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			deliveryHttp.RespondError(w, err)
			return
		}
		streamInvoiceObject(w, body, info, id, kind)
		return
	}
	http.NotFound(w, r)
}

func streamInvoiceObject(w http.ResponseWriter, body io.ReadCloser, info domain.ObjectInfo, id, kind string) {
	defer body.Close()
	w.Header().Set("Content-Type", info.ContentType)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "factura-" + id + "." + kind}))
	_, _ = io.Copy(w, body)
}

// sectores expone el catálogo de documentos-sector soportados con la
// declaración de sus campos datos_sector, para que los clientes construyan
// formularios dinámicos y validen en el frontend. La habilitación se resuelve
// exclusivamente para el tenant autenticado.
func (h *handler) sectores(w http.ResponseWriter, r *http.Request) {
	companyID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return
	}
	if h.uc == nil {
		deliveryHttp.RespondError(w, domain.NewConflictError("servicio de sectores no disponible"))
		return
	}
	habilitados, err := h.uc.SectoresHabilitados(companyID)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return
	}

	perfiles := fiscal.PerfilesSector()
	salida := make([]sectorDTO, 0, len(perfiles))
	for _, p := range perfiles {
		campos := make([]sectorCampoDTO, 0, len(p.Campos))
		for _, c := range p.Campos {
			campos = append(campos, aSectorCampoDTO(c))
		}
		camposDetalle := make([]sectorCampoDTO, 0, len(p.CamposDetalle))
		for _, c := range p.CamposDetalle {
			camposDetalle = append(camposDetalle, aSectorCampoDTO(c))
		}

		dto := sectorDTO{
			Codigo:             p.Codigo,
			Nombre:             p.Nombre,
			Estado:             estadoSectorMVP(p),
			Experimental:       p.Experimental,
			TipoDocumento:      p.TipoDocumentoResuelto(0),
			Operacion:          p.Operacion.String(),
			Fachada:            p.Facade.String(),
			Layout:             p.Layout,
			Modalidades:        append([]int(nil), p.Modalidades...),
			Soportado:          p.Soportado,
			TieneBuilder:       p.HasBuilder(),
			EmisionIndividual:  p.Codigo != 30,
			EmisionMasiva:      !p.EsAjuste(),
			RequiereArchivo:    !p.HasBuilder(),
			ConDetalle:         p.ConDetalle,
			DetalleUnico:       p.DetalleUnico,
			MontoSujetoIvaCero: p.MontoSujetoIvaCero,
			Ajuste:             p.EsAjuste(),
			Campos:             campos,
			CamposDetalle:      camposDetalle,
		}
		if habilitados != nil {
			habilitado := habilitados[p.Codigo]
			dto.Habilitado = &habilitado
		}
		salida = append(salida, dto)
	}
	deliveryHttp.WriteJSON(w, http.StatusOK, salida)
}

func (h *handler) requireOwnedInvoice(w http.ResponseWriter, r *http.Request, id string) (string, *domain.Invoice, bool) {
	tenantID, ok := deliveryHttp.RequireTenant(w, r)
	if !ok {
		return "", nil, false
	}
	if h.uc == nil {
		deliveryHttp.RespondError(w, domain.NewNotFoundError("factura no encontrada"))
		return "", nil, false
	}
	inv, err := h.uc.GetByID(r.Context(), id)
	if err != nil {
		deliveryHttp.RespondError(w, err)
		return "", nil, false
	}
	if inv == nil || inv.CompanyId != tenantID {
		deliveryHttp.RespondError(w, domain.NewNotFoundError("factura no encontrada"))
		return "", nil, false
	}
	return tenantID, inv, true
}

func (h *handler) respondIfOwned(w http.ResponseWriter, inv *domain.Invoice, tenantID string) bool {
	if inv != nil && inv.CompanyId == tenantID {
		return true
	}
	deliveryHttp.RespondError(w, domain.NewNotFoundError("factura no encontrada"))
	return false
}
