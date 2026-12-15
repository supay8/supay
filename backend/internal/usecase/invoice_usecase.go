package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

type InvoiceUsecase struct {
	fiscalReadiness      ports.FiscalReadiness
	invoiceRepo          ports.InvoiceRepository
	syncStateRepo        ports.CatalogSyncStateRepository
	customerRepo         ports.CustomerRepository
	companyRepo          ports.CompanyRepository
	posRepo              ports.PointOfSaleRepository
	catalogRepo          ports.CatalogRepository
	cufdRepo             ports.CufdRepository
	leyendaRepo          ports.SiatLeyendaRepository
	docSectorRepo        ports.SiatActividadDocSectorRepository
	siatService          ports.FiscalSingle
	siatProvider         ports.FiscalServiceProvider
	credentials          ports.CredentialProvider
	contingencyRepo      ports.ContingencyEventRepository
	modalidad            int
	pdfService           ports.PdfGenerator
	fileService          *InvoiceFileService
	emailDispatcher      ports.InvoiceEmailTaskDispatcher
	allowCustomIssueDate bool
	siatHealth           *SiatHealth
	emissionTimeout      time.Duration
}

// SetContingencyPolicy configura cuánto puede esperar una venta al SIN antes
// de pasar a contingencia y el detector de caídas compartido por la empresa.
// emissionTimeout <= 0 deja la emisión con el timeout general del cliente SIAT.
func (uc *InvoiceUsecase) SetContingencyPolicy(health *SiatHealth, emissionTimeout time.Duration) {
	uc.siatHealth = health
	uc.emissionTimeout = emissionTimeout
}

// SiatHealth expone el detector de caídas para que la recuperación lo cierre.
func (uc *InvoiceUsecase) SiatHealth() *SiatHealth { return uc.siatHealth }

func (uc *InvoiceUsecase) SetFiscalReadiness(r ports.FiscalReadiness) { uc.fiscalReadiness = r }

func (uc *InvoiceUsecase) SetFileService(files *InvoiceFileService) { uc.fileService = files }

func (uc *InvoiceUsecase) SetEmailDispatcher(dispatcher ports.InvoiceEmailTaskDispatcher) {
	uc.emailDispatcher = dispatcher
}

// SetContingencyRepository enables the official offline contingency fallback
// without expanding the constructor used by embedded consumers and tests.
func (uc *InvoiceUsecase) SetContingencyRepository(repo ports.ContingencyEventRepository) {
	uc.contingencyRepo = repo
}

func (uc *InvoiceUsecase) resolveEmissionService(ctx context.Context, companyID string) (ports.FiscalSingle, error) {
	if uc.siatProvider != nil && companyID != "" {
		if svc, err := uc.siatProvider.GetForCompany(ctx, companyID); err == nil {
			return svc, nil
		} else {
			return nil, err
		}
	}
	if uc.siatService == nil {
		return nil, ErrSiatNoDisponible
	}
	return uc.siatService, nil
}

func (uc *InvoiceUsecase) effectiveModalidadForCompany(company *domain.Company) int {
	if company != nil && company.Modalidad != 0 {
		return company.Modalidad
	}
	if uc.modalidad != 0 {
		return uc.modalidad
	}
	return fiscal.ModalidadElectronica
}

// ports.PdfGenerator genera y persiste PDFs (interfaz para evitar import cycle con internal/pdf).

func NewInvoiceUsecase(
	invoiceRepo ports.InvoiceRepository,
	customerRepo ports.CustomerRepository,
	companyRepo ports.CompanyRepository,
	posRepo ports.PointOfSaleRepository,
	catalogRepo ports.CatalogRepository,
	cufdRepo ports.CufdRepository,
	siatService ports.FiscalSingle,
	modalidad int,
	syncStateRepo ports.CatalogSyncStateRepository,
	leyendaRepo ports.SiatLeyendaRepository,
	docSectorRepo ports.SiatActividadDocSectorRepository,
	credentials ports.CredentialProvider,
	pdfService ports.PdfGenerator,
	allowCustomIssueDate bool,
	siatProvider ports.FiscalServiceProvider,
) *InvoiceUsecase {
	return &InvoiceUsecase{
		invoiceRepo:          invoiceRepo,
		customerRepo:         customerRepo,
		companyRepo:          companyRepo,
		posRepo:              posRepo,
		catalogRepo:          catalogRepo,
		cufdRepo:             cufdRepo,
		siatService:          siatService,
		modalidad:            modalidad,
		syncStateRepo:        syncStateRepo,
		leyendaRepo:          leyendaRepo,
		docSectorRepo:        docSectorRepo,
		credentials:          credentials,
		pdfService:           pdfService,
		allowCustomIssueDate: allowCustomIssueDate,
		siatProvider:         siatProvider,
	}
}

type CreateInvoiceItemRequest struct {
	// SKU es un alias de compatibilidad para Code. No consulta ningún catálogo
	// interno: todos los datos del producto se congelan en InvoiceItem.
	SKU               string  `json:"sku,omitempty"`
	Code              string  `json:"code,omitempty"`
	Description       string  `json:"description,omitempty"`
	CodigoActividad   *string `json:"codigoActividad,omitempty"`
	CodigoProductoSin *string `json:"codigoProductoSin,omitempty"`
	UnitCode          *int    `json:"unitCode,omitempty"`
	Quantity          float64 `json:"quantity"`
	UnitPrice         float64 `json:"unitPrice"`
	Discount          float64 `json:"discount,omitempty"`
	// SectorData contiene los campos sectoriales del ítem (datos_sector_detalle)
	// validados contra CamposDetalle del perfil del documento-sector. Opcional.
	SectorData json.RawMessage `json:"datosSector,omitempty"`
}

type CreateInvoiceInlineCustomer struct {
	DocumentType   string  `json:"documentType"`
	DocumentNumber string  `json:"documentNumber"`
	Name           string  `json:"name"`
	Complement     *string `json:"complement,omitempty"`
}

type FlexibleTime time.Time

func (ft FlexibleTime) MarshalJSON() ([]byte, error) {
	t := time.Time(ft)
	return json.Marshal(t.Format(time.RFC3339Nano))
}

func (ft *FlexibleTime) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		return nil
	}
	// quoted string
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		// maybe number or RFC3339 without quotes? try raw time
		var t time.Time
		if err2 := json.Unmarshal(data, &t); err2 == nil {
			*ft = FlexibleTime(t)
			return nil
		}
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	t, err := parseFlexibleTime(s)
	if err != nil {
		return err
	}
	*ft = FlexibleTime(t)
	return nil
}

func (ft FlexibleTime) Time() time.Time { return time.Time(ft) }

func parseFlexibleTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.000",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.000",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.000Z07:00",
		"2006-01-02T15:04:05Z07:00",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, fiscal.LaPaz); err == nil {
			return t, nil
		}
	}
	// fallback with SIAT helper (LaPaz .000)
	if t, err := time.ParseInLocation("2006-01-02T15:04:05.000", s, fiscal.LaPaz); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("formato de fecha no soportado %q: use RFC3339 o YYYY-MM-DDTHH:mm:ss.SSS", s)
}

type CreateInvoiceRequest struct {
	Total *float64 `json:"total,omitempty"`
	// CompanyId es opcional: si se omite se deriva del point_of_sale_id.
	CompanyId     string `json:"companyId,omitempty"`
	PointOfSaleId string `json:"posId"`
	// CustomerId se conserva solo para llamadas internas antiguas. La API no
	// puede usar customers como fuente de datos fiscales.
	CustomerId string `json:"-"`
	// Customer inline legacy (tests): preferir ClientDocument*.
	Customer *CreateInvoiceInlineCustomer `json:"customer,omitempty"`
	// Receiver deprecated: compatibilidad con tests viejos (mapear a ClientDocument*).
	Receiver *CreateInvoiceReceiver `json:"receiver,omitempty"`
	// CustomerId / Customer: toda factura referencia un Customer (única
	// fuente de verdad de los datos fiscales del receptor). El modo receiver
	// (receptor directo sin cliente) fue eliminado.
	ClientDocumentType   string  `json:"clientDocumentType,omitempty"`
	ClientDocumentNumber string  `json:"clientDocumentNumber,omitempty"`
	ClientName           string  `json:"clientName,omitempty"`
	ClientEmail          string  `json:"clientEmail,omitempty"`
	ClientComplement     *string `json:"clientComplement,omitempty"`
	InvoiceType          string  `json:"invoiceType,omitempty"`
	CodigoMetodoPago     int     `json:"codigoMetodoPago,omitempty"`
	CodigoMoneda         int     `json:"codigoMoneda,omitempty"`
	TipoCambio           float64 `json:"tipoCambio,omitempty"`
	// CodigoDocumentoSector: documento-sector del SIAT (1 compraventa, 11
	// educativo, 24 nota crédito/débito, ...). Si se omite se resuelve desde la
	// actividad económica de la empresa.
	CodigoDocumentoSector int                        `json:"codigoDocumentoSector,omitempty"`
	Layout                string                     `json:"layout,omitempty"`
	Modalidad             int                        `json:"modalidad,omitempty"`
	Archivo               string                     `json:"archivo,omitempty"`
	HashArchivo           string                     `json:"hashArchivo,omitempty"`
	Cuf                   string                     `json:"cuf,omitempty"`
	CodigoTipoFactura     int                        `json:"codigoTipoFactura,omitempty"`
	NombreEstudiante      *string                    `json:"nombreEstudiante,omitempty"`
	PeriodoFacturado      *string                    `json:"periodoFacturado,omitempty"`
	DatosSector           json.RawMessage            `json:"datosSector,omitempty"`
	ReferenciaFacturaId   *string                    `json:"referenciaFacturaId,omitempty"`
	IssueDate             *FlexibleTime              `json:"issueDate,omitempty"`
	Items                 []CreateInvoiceItemRequest `json:"items"`
	// Emit en true crea la factura y la emite al SIAT en una sola llamada.
	Emit bool `json:"emit,omitempty"`
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func cadenaOpcional(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

// CreateInvoiceReceiver deprecated: kept for test compatibility. Maps int code to string type.
type CreateInvoiceReceiver struct {
	DocumentType   int     `json:"documentType"`
	DocumentNumber string  `json:"documentNumber"`
	Complement     *string `json:"complement,omitempty"`
	Name           string  `json:"name"`
	Email          *string `json:"email,omitempty"`
}

func documentTypeCodeToString(code int) string {
	switch code {
	case 1:
		return "CI"
	case 2:
		return "CEX"
	case 3:
		return "PAS"
	case 4:
		return "NIT"
	case 5:
		return "OD"
	default:
		return "CI"
	}
}

func documentTypeStringToCode(docType string) int {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case "CI":
		return 1
	case "CEX":
		return 2
	case "PAS":
		return 3
	case "NIT":
		return 4
	case "OD":
		return 5
	default:
		return 0
	}
}

func generateCodigoCliente(docType, docNumber string) string {
	return strings.ToUpper(strings.TrimSpace(docType)) + strings.TrimSpace(docNumber)
}

// resolveCustomer construye el snapshot recibido y reutiliza una fila histórica
// solo cuando toda la identidad coincide. Nunca reemplaza el nombre asociado a
// un CI/NIT ni usa customers para completar campos omitidos.
func (uc *InvoiceUsecase) resolveCustomer(companyID string, req CreateInvoiceRequest) (*domain.Customer, error) {
	documentNumber := strings.TrimSpace(req.ClientDocumentNumber)
	name := strings.TrimSpace(req.ClientName)
	if documentNumber == "" || name == "" {
		return nil, domain.NewBadRequestError("cliente requerido: client_document_number y client_name son obligatorios")
	}
	documentType := strings.ToUpper(strings.TrimSpace(req.ClientDocumentType))
	if documentType == "" {
		documentType = "CI"
	}
	if documentTypeCodeToString(documentTypeStringToCode(documentType)) != documentType {
		return nil, domain.NewBadRequestError("tipo de documento inválido (CI, CEX, PAS, NIT, OD)")
	}
	email := strings.TrimSpace(req.ClientEmail)
	existingCustomer, err := uc.customerRepo.GetByCompanyAndFiscalIdentity(companyID, documentType, documentNumber, req.ClientComplement, name, email)
	if err == nil && existingCustomer != nil {
		return existingCustomer, nil
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	var emailPtr *string
	if email != "" {
		emailPtr = &email
	}
	newCustomer := &domain.Customer{
		CompanyId:      companyID,
		DocumentType:   documentType,
		DocumentNumber: documentNumber,
		Name:           name,
		Complement:     req.ClientComplement,
		Email:          emailPtr,
		CodigoCliente:  generateCodigoCliente(documentType, documentNumber),
	}
	return newCustomer, nil
}
func (uc *InvoiceUsecase) Create(ctx context.Context, req CreateInvoiceRequest) (*domain.Invoice, error) {
	if req.PointOfSaleId == "" {
		return nil, domain.NewBadRequestError("el point_of_sale_id es obligatorio")
	}

	pos, err := uc.posRepo.GetByID(req.PointOfSaleId)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewNotFoundError("punto de venta no encontrado")
		}
		return nil, err
	}
	if tenantID, ok := fiscal.CompanyIDFromContext(ctx); ok && pos.CompanyId != tenantID {
		return nil, domain.NewNotFoundError("punto de venta no encontrado")
	}
	if req.CompanyId == "" {
		req.CompanyId = pos.CompanyId
	}
	if tenantID, ok := fiscal.CompanyIDFromContext(ctx); ok && req.CompanyId != tenantID {
		return nil, domain.NewNotFoundError("punto de venta no encontrado")
	}
	if pos.CompanyId != req.CompanyId {
		return nil, domain.NewBadRequestError("el punto de venta no pertenece a la empresa")
	}
	if !pos.IsActive {
		return nil, domain.NewBadRequestError("el punto de venta está inactivo")
	}

	refFactura, err := uc.autofillDocumentoAjusteDescuento(&req, req.CompanyId)
	if err != nil {
		return nil, err
	}

	if len(req.Items) == 0 && req.CodigoDocumentoSector != 30 {
		return nil, domain.NewBadRequestError("la factura debe tener al menos un ítem")
	}

	company, err := uc.companyRepo.GetByID(req.CompanyId)
	if err != nil {
		return nil, domain.NewNotFoundError("empresa no encontrada")
	}

	if err := uc.prepareFiscalReadiness(ctx, req.CompanyId, req.PointOfSaleId); err != nil {
		return nil, err
	}

	// Alias legacy: si viene Customer inline, mapear a ClientDocument*
	if req.Customer != nil {
		if strings.TrimSpace(req.ClientDocumentType) == "" {
			req.ClientDocumentType = req.Customer.DocumentType
		}
		if strings.TrimSpace(req.ClientDocumentNumber) == "" {
			req.ClientDocumentNumber = req.Customer.DocumentNumber
		}
		if strings.TrimSpace(req.ClientName) == "" {
			req.ClientName = req.Customer.Name
		}
		if req.ClientComplement == nil {
			req.ClientComplement = req.Customer.Complement
		}
	}
	if req.Receiver != nil {
		if strings.TrimSpace(req.ClientDocumentType) == "" {
			req.ClientDocumentType = documentTypeCodeToString(req.Receiver.DocumentType)
		}
		if strings.TrimSpace(req.ClientDocumentNumber) == "" {
			req.ClientDocumentNumber = req.Receiver.DocumentNumber
		}
		if strings.TrimSpace(req.ClientName) == "" {
			req.ClientName = req.Receiver.Name
		}
		if req.ClientComplement == nil {
			req.ClientComplement = req.Receiver.Complement
		}
		if strings.TrimSpace(req.ClientEmail) == "" && req.Receiver.Email != nil {
			req.ClientEmail = *req.Receiver.Email
		}
	}
	if strings.TrimSpace(req.CustomerId) != "" && strings.TrimSpace(req.ClientDocumentNumber) == "" {
		return nil, domain.NewBadRequestError("customer_id no puede usarse como fuente fiscal; envíe los datos completos del receptor")
	}
	customer, err := uc.resolveCustomer(req.CompanyId, req)
	if err != nil {
		return nil, err
	}

	// Todo borrador requiere un CUFD vigente para el punto de venta; la
	// emisión usará ese mismo CUFD (codigoControl incluido en el CUF). Con el
	// servicio de credenciales configurado el CUFD se resuelve lazy
	// (solicitándolo al SIAT si no existe); sin él se exige uno previo.
	now := time.Now()
	var activeCufd *domain.Cufd
	if uc.credentials != nil {
		activeCufd, err = uc.credentials.EnsureCufd(ctx, company, pos)
		if err != nil {
			return nil, err
		}
	} else {
		activeCufd, err = uc.invoiceRepo.FindActiveCufdForPointOfSale(req.PointOfSaleId, now)
		if err != nil {
			return nil, domain.NewConflictError("no hay un cufd vigente para el punto de venta; solicítelo primero")
		}
	}

	metodoPago := req.CodigoMetodoPago
	if metodoPago <= 0 {
		metodoPago = 1
	}
	moneda := req.CodigoMoneda
	if moneda <= 0 {
		moneda = 1
	}
	tipoCambio := req.TipoCambio
	if tipoCambio <= 0 {
		tipoCambio = 1
	}

	// Documento-sector: explícito o resuelto desde la actividad económica de la
	// empresa (catálogo actividadesDocumentoSector). Las actividades de
	// enseñanza (p.ej. 8549100) requieren el sector 11 FSEDU.
	sector := req.CodigoDocumentoSector
	if sector <= 0 {
		sector, err = uc.resolveInvoiceSector(req.InvoiceType, company, req.Items)
		if err != nil {
			return nil, err
		}
	}

	// El perfil del documento-sector valida datos_sector (fail-fast, antes de
	// tocar la base) y deriva el tipoFacturaDocumento real (1 con crédito, 2 sin
	// crédito, 3 nota crédito/débito).
	perfil, err := fiscal.PerfilSectorLayout(sector, req.Layout)
	if err != nil {
		return nil, domain.NewBadRequestError(fmt.Sprintf("documento-sector %d no soportado: %v", sector, err))
	}
	modalidad := req.Modalidad
	if modalidad <= 0 {
		modalidad = uc.modalidad
	}
	if modalidad <= 0 {
		modalidad = fiscal.ModalidadElectronica
	}
	if err := perfil.ValidarModalidad(modalidad); err != nil {
		return nil, domain.NewBadRequestError(err.Error())
	}
	if req.Total != nil && (perfil.ConDetalle || len(req.Items) > 0 || *req.Total < 0) {
		return nil, domain.NewBadRequestError("total solo se admite sin items en sectores sin detalle y debe ser no negativo")
	}
	if !perfil.ConDetalle && len(req.Items) == 0 && req.Total == nil {
		return nil, domain.NewBadRequestError("total es obligatorio para documentos sin detalle")
	}
	if perfil.DetalleUnico && len(req.Items) != 1 {
		return nil, domain.NewBadRequestError(fmt.Sprintf("el sector %d requiere exactamente un ítem", sector))
	}
	if !perfil.HasBuilder() && (strings.TrimSpace(req.Archivo) == "" || strings.TrimSpace(req.HashArchivo) == "" || strings.TrimSpace(req.Cuf) == "") {
		return nil, domain.NewBadRequestError(fmt.Sprintf("el sector %d requiere archivo, hash_archivo y cuf", sector))
	}
	valoresSector, err := perfil.PrepararDatosSector(fiscal.SolicitudFactura{
		DatosSector:      req.DatosSector,
		NombreEstudiante: cadenaOpcional(req.NombreEstudiante),
		PeriodoFacturado: cadenaOpcional(req.PeriodoFacturado),
	})
	if err != nil {
		return nil, domain.NewBadRequestError(err.Error())
	}
	sectorDataJSON, err := json.Marshal(valoresSector)
	if err != nil {
		return nil, fmt.Errorf("no se pudo serializar datos_sector: %w", err)
	}
	tipoFactura := perfil.TipoDocumentoResuelto(req.CodigoTipoFactura)

	// Los documentos de ajuste (24/29/47/48) deben referenciar la factura
	// original que corrigen.
	var ajustaFacturaId *string
	if perfil.EsAjuste() {
		if req.ReferenciaFacturaId == nil || strings.TrimSpace(*req.ReferenciaFacturaId) == "" {
			return nil, domain.NewBadRequestError("los documentos de ajuste requieren referencia_factura_id (factura original)")
		}
		ref := refFactura
		if ref == nil {
			var loadErr error
			ref, loadErr = uc.invoiceRepo.GetByID(req.CompanyId, strings.TrimSpace(*req.ReferenciaFacturaId))
			if loadErr != nil {
				return nil, domain.NewNotFoundError("la factura referenciada no existe")
			}
		}
		if ref.CompanyId != req.CompanyId {
			return nil, domain.NewBadRequestError("la factura referenciada pertenece a otra empresa")
		}
		if !sameCustomerSnapshot(ref.Customer, *customer) {
			return nil, domain.NewBadRequestError("el receptor debe coincidir con el snapshot de la factura referenciada")
		}
		if ref.Cuf == nil || *ref.Cuf == "" {
			return nil, domain.NewConflictError("la factura referenciada aún no tiene cuf; emítala antes de ajustarla")
		}
		if ref.InvoiceNumber <= 0 {
			return nil, domain.NewConflictError("la factura referenciada no tiene número correlativo válido; no se puede crear el ajuste")
		}
		ajustaFacturaId = &ref.ID
	}

	// La fecha de emisión debe expresarse en hora local de Bolivia (UTC-4).
	// En desarrollo (ALLOW_CUSTOM_ISSUE_DATE=true, ambientes PILOTO) se permite
	// fijar issue_date arbitrario para simular ventas offline durante contingencia.
	// En producción este flag debe ser false y se usa now.
	issueDate := now.In(fiscal.LaPaz)
	if req.IssueDate != nil {
		if !uc.allowCustomIssueDate {
			slog.Warn("issue_date custom rechazado; ALLOW_CUSTOM_ISSUE_DATE=false", "requested", req.IssueDate.Time())
			return nil, domain.NewBadRequestError("issue_date personalizado solo permitido en entorno de desarrollo (ALLOW_CUSTOM_ISSUE_DATE=true)")
		}
		t := req.IssueDate.Time()
		issueDate = t.In(fiscal.LaPaz)
		slog.Info("issue_date custom aplicado (dev/contingencia)", "requested", t, "effective", issueDate)
	}

	inv := &domain.Invoice{
		CompanyId:             req.CompanyId,
		PointOfSaleId:         req.PointOfSaleId,
		CufdId:                activeCufd.ID,
		EmissionType:          "EN_LINEA",
		CodigoMetodoPago:      metodoPago,
		CodigoMoneda:          moneda,
		TipoCambio:            tipoCambio,
		CodigoDocumentoSector: sector,
		Layout:                req.Layout,
		Modalidad:             modalidad,
		Archivo:               strings.TrimSpace(req.Archivo),
		HashArchivo:           strings.TrimSpace(req.HashArchivo),
		CodigoTipoFactura:     tipoFactura,
		NombreEstudiante:      req.NombreEstudiante,
		PeriodoFacturado:      req.PeriodoFacturado,
		SectorData:            sectorDataJSON,
		AjustaFacturaId:       ajustaFacturaId,
		IssueDate:             issueDate,
		Status:                domain.InvoicePending,
		Customer:              *customer,
	}
	if strings.TrimSpace(req.Cuf) != "" {
		cuf := strings.TrimSpace(req.Cuf)
		inv.Cuf = &cuf
	}

	var subtotal float64
	for index, it := range req.Items {
		it.Quantity, it.UnitPrice, it.Discount = fiscal.NormalizarImportesItem(sector, it.Quantity, it.UnitPrice, it.Discount)
		code := strings.TrimSpace(it.Code)
		if code == "" {
			code = strings.TrimSpace(it.SKU)
		}
		if code == "" {
			return nil, domain.NewBadRequestError("el código del ítem es obligatorio")
		}
		description := strings.TrimSpace(it.Description)
		if description == "" {
			return nil, domain.NewBadRequestError("la descripción del ítem es obligatoria")
		}
		if it.Quantity <= 0 {
			return nil, domain.NewBadRequestError("la cantidad del ítem debe ser mayor a cero")
		}
		if it.UnitPrice < 0 {
			return nil, domain.NewBadRequestError("el precio unitario no puede ser negativo")
		}
		if it.Discount < 0 {
			return nil, domain.NewBadRequestError("el descuento del ítem no puede ser negativo")
		}
		// Validación fail-fast de los datos sectoriales del ítem contra
		// CamposDetalle del perfil. Si el perfil declara campos requeridos, la
		// ausencia de datos_sector en el ítem también debe fallar aquí.
		if _, err := perfil.ValidarDatosDetalle(it.SectorData); err != nil {
			return nil, domain.NewBadRequestError(fmt.Sprintf("ítem %d: %v", index+1, err))
		}
		itemSubtotal := round2(it.Quantity*it.UnitPrice - it.Discount)
		if itemSubtotal < 0 {
			return nil, domain.NewBadRequestError("el descuento del ítem no puede superar el monto")
		}
		item := domain.InvoiceItem{
			Code:              code,
			Description:       description,
			CodigoActividad:   it.CodigoActividad,
			CodigoProductoSin: it.CodigoProductoSin,
			UnitCode:          it.UnitCode,
			Quantity:          it.Quantity,
			UnitPrice:         it.UnitPrice,
			Discount:          it.Discount,
			Subtotal:          itemSubtotal,
			SectorData:        it.SectorData,
		}
		// Multiactividad controlada: valida herencia o existencia en habilitadas (no bloqueante)
		actForItem := ""
		if item.CodigoActividad != nil {
			actForItem = *item.CodigoActividad
		}
		actValidada := uc.validarActividadItem(company, actForItem, index)
		if actValidada != "" {
			item.CodigoActividad = &actValidada
		} else if item.CodigoActividad != nil && strings.TrimSpace(*item.CodigoActividad) == "" {
			// Si validación retornó vacío (empresa sin principal), limpiar
			item.CodigoActividad = nil
		}
		if item.CodigoActividad == nil || strings.TrimSpace(*item.CodigoActividad) == "" ||
			item.CodigoProductoSin == nil || strings.TrimSpace(*item.CodigoProductoSin) == "" ||
			item.UnitCode == nil || *item.UnitCode <= 0 {
			return nil, domain.NewBadRequestError(fmt.Sprintf("ítem %d requiere codigo_actividad, codigo_producto_sin y unit_code; estos valores se guardan como snapshot fiscal", index+1))
		}
		inv.Items = append(inv.Items, item)
		subtotal += itemSubtotal
	}
	inv.Subtotal = round2(subtotal)
	inv.Total = inv.Subtotal
	if req.Total != nil {
		inv.Subtotal = round2(*req.Total)
		inv.Total = inv.Subtotal
	}
	inv.Total, err = fiscal.TotalDocumento(inv.Subtotal, inv.SectorData)
	if err != nil {
		return nil, domain.NewBadRequestError(err.Error())
	}

	// La dimensión histórica se inserta exclusivamente como parte de este flujo,
	// una vez validado el snapshot completo. La factura copia esos datos y no
	// vuelve a leerlos desde customers.
	if customer.ID == "" {
		if err := uc.customerRepo.Create(customer); err != nil {
			return nil, err
		}
	}
	inv.CustomerId = customer.ID
	inv.Customer = *customer
	if err := uc.invoiceRepo.Create(inv); err != nil {
		return nil, err
	}

	// Preserve the already resolved fiscal context for immediate offline signing.
	// These transient associations are not written by toModelInvoice.
	inv.Company, inv.PointOfSale, inv.CufdRecord = *company, *pos, *activeCufd
	return inv, nil
}

// ensureCatalogReadiness exige los catálogos críticos sincronizados. Con
// allowStale (SIN caído) basta con una sincronización exitosa previa: un
// catálogo de hace más de 24h es mejor que no poder vender.
func (uc *InvoiceUsecase) ensureCatalogReadiness(companyID, pointOfSaleID string, allowStale bool) error {
	if uc.syncStateRepo == nil {
		return nil
	}
	states, err := uc.syncStateRepo.List(companyID, pointOfSaleID)
	if err != nil {
		return fmt.Errorf("no se pudo verificar readiness de catálogos: %w", err)
	}
	ready := make(map[string]bool, len(states))
	diagnostic := make(map[string]string, len(states))
	for _, state := range states {
		ready[state.Operation] = catalogStateUsable(state, time.Now(), catalogSyncMaxAge) ||
			// FAILED conserva synced_at del último éxito: los datos locales siguen ahí.
			(allowStale && (state.Status == "SUCCESS" || state.Status == "FAILED") && state.SyncedAt != nil)
		switch {
		case state.Status == "EMPTY":
			diagnostic[state.Operation] = "la sincronización no obtuvo registros"
		case state.Status != "SUCCESS":
			diagnostic[state.Operation] = "el último intento de sincronización no fue exitoso"
		case state.SyncedAt == nil:
			diagnostic[state.Operation] = "no tiene fecha de sincronización confirmada"
		case time.Since(*state.SyncedAt) > catalogSyncMaxAge:
			diagnostic[state.Operation] = "su última sincronización exitosa tiene más de 24 horas"
		}
	}
	for _, required := range emissionCatalogOperations {
		if !ready[required] {
			explanation := diagnostic[required]
			if explanation == "" {
				explanation = "no se ha sincronizado para este punto de venta"
			}
			return &domain.OperationError{Cause: domain.NewConflictError("catálogos SIAT incompletos"), Reason: "CATALOG_NOT_READY", Operation: "invoice.create", Field: "catalogs." + required, Message: fmt.Sprintf("No se puede crear la factura: el catálogo %s no está listo porque %s.", required, explanation), Action: "Sincronice el catálogo indicado para este punto de venta y revise sus observaciones si el SIAT lo rechaza."}
		}
	}
	return nil
}

func (uc *InvoiceUsecase) GetByID(ctx context.Context, id string) (*domain.Invoice, error) {
	tenantID, ok := fiscal.CompanyIDFromContext(ctx)
	if !ok {
		return nil, domain.ErrMissingCompanyID
	}
	inv, err := uc.invoiceRepo.GetByID(tenantID, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewNotFoundError("factura no encontrada")
		}
		return nil, err
	}
	return inv, nil
}

func (uc *InvoiceUsecase) resolveInvoiceSector(invoiceType string, company *domain.Company, items []CreateInvoiceItemRequest) (int, error) {
	typeName := strings.ToLower(strings.TrimSpace(invoiceType))
	switch typeName {
	case "credit_note", "debit_note":
		return fiscal.SectorNotaCreditoDebito, nil
	case "education":
		return fiscal.SectorEducativo, nil
	case "sale", "":
		actividad := ""
		if company != nil && company.CodigoActividad != nil {
			actividad = strings.TrimSpace(*company.CodigoActividad)
		}
		// Sin actividad principal configurada, el sector sale de la actividad
		// del primer ítem (obligatoria y validada contra el padrón).
		if actividad == "" {
			for _, it := range items {
				if it.CodigoActividad != nil && strings.TrimSpace(*it.CodigoActividad) != "" {
					actividad = strings.TrimSpace(*it.CodigoActividad)
					break
				}
			}
		}
		return uc.resolveDocumentoSector(company.ID, actividad)
	default:
		return 0, domain.NewBadRequestError(fmt.Sprintf("invoice_type %q no soportado", invoiceType))
	}
}

func sameCustomerSnapshot(a, b domain.Customer) bool {
	return strings.EqualFold(strings.TrimSpace(a.DocumentType), strings.TrimSpace(b.DocumentType)) &&
		strings.TrimSpace(a.DocumentNumber) == strings.TrimSpace(b.DocumentNumber) &&
		cadenaOpcional(a.Complement) == cadenaOpcional(b.Complement) &&
		strings.TrimSpace(a.Name) == strings.TrimSpace(b.Name)
}

func (uc *InvoiceUsecase) ListByPointOfSale(tenantID, pointOfSaleID string) ([]*domain.Invoice, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, domain.ErrMissingCompanyID
	}
	return uc.invoiceRepo.ListByPointOfSale(tenantID, pointOfSaleID)
}

// Limites de paginación del listado de facturas.
const (
	InvoiceListDefaultLimit = 50
	InvoiceListMaxLimit     = 200
)

// ListInvoices devuelve el listado paginado del tenant, con POS opcional
// (sin xml/archivo), con filtro opcional por estado y rango de emisión.
func (uc *InvoiceUsecase) ListInvoices(filter domain.InvoiceListFilter) ([]*domain.Invoice, int64, error) {
	if strings.TrimSpace(filter.TenantID) == "" {
		return nil, 0, domain.ErrMissingCompanyID
	}
	if filter.Status != nil && !filter.Status.Valid() {
		return nil, 0, domain.NewBadRequestError(fmt.Sprintf("estado %q no es válido; valores: %s", *filter.Status, domain.InvoiceStatuses()))
	}
	for _, status := range filter.Statuses {
		if !status.Valid() {
			return nil, 0, domain.NewBadRequestError(fmt.Sprintf("estado %q no es válido", status))
		}
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if len(filter.Query) > 200 {
		return nil, 0, domain.NewBadRequestError("q debe tener hasta 200 caracteres")
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		return nil, 0, domain.NewBadRequestError("from no puede ser posterior a to")
	}
	if filter.Limit <= 0 {
		filter.Limit = InvoiceListDefaultLimit
	}
	if filter.Limit > InvoiceListMaxLimit {
		filter.Limit = InvoiceListMaxLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return uc.invoiceRepo.ListFiltered(filter)
}

// SectoresHabilitados devuelve qué códigos de documento-sector puede emitir
// la empresa según el catálogo sincronizado actividadesDocumentoSector.
func (uc *InvoiceUsecase) SectoresHabilitados(companyID string) (map[int]bool, error) {
	if strings.TrimSpace(companyID) == "" {
		return nil, domain.NewBadRequestError("company_id es obligatorio")
	}
	if uc.docSectorRepo == nil {
		return nil, domain.NewConflictError("no se pudo consultar actividadesDocumentoSector; sincronice los catálogos")
	}
	items, err := uc.docSectorRepo.List(companyID)
	if err != nil {
		return nil, err
	}
	habilitados := make(map[int]bool, len(items))
	for _, item := range items {
		habilitados[item.CodigoDocumentoSector] = true
	}
	return habilitados, nil
}

// actividadesHabilitadas devuelve el conjunto de códigos de actividad
// habilitados para la empresa según el catálogo sincronizado
// actividadesDocumentoSector. Si el repo no está configurado o está vacío,
// retorna al menos la actividad principal de la empresa para no bloquear
// emisión en entornos sin sincronización completa. Usado para validación
// controlada de multiactividad (8549910 principal, 8550100 secundaria, etc.)
// evitando el rechazo 1017.
func (uc *InvoiceUsecase) actividadesHabilitadas(company *domain.Company) map[string]bool {
	habilitadas := make(map[string]bool)
	if uc.docSectorRepo != nil && company != nil {
		if items, err := uc.docSectorRepo.List(company.ID); err == nil {
			for _, it := range items {
				code := strings.TrimSpace(it.CodigoActividad)
				if code != "" {
					habilitadas[code] = true
				}
			}
		}
	}
	// Siempre incluir la actividad principal como fallback (padrón SIN)
	if company != nil && company.CodigoActividad != nil {
		principal := strings.TrimSpace(*company.CodigoActividad)
		if principal != "" {
			habilitadas[principal] = true
		}
	}
	return habilitadas
}

// validarActividadItem verifica que la actividad del ítem esté habilitada;
// si no viene definida hereda la principal. No bloquea (Warn) para permitir
// multiactividad controlada registrada en padrón.
func (uc *InvoiceUsecase) validarActividadItem(company *domain.Company, itemActividad string, idx int) string {
	actividadPrincipal := ""
	if company != nil && company.CodigoActividad != nil {
		actividadPrincipal = strings.TrimSpace(*company.CodigoActividad)
	}
	act := strings.TrimSpace(itemActividad)
	if act == "" {
		// Hereda por defecto la actividad principal
		return actividadPrincipal
	}
	habilitadas := uc.actividadesHabilitadas(company)
	if len(habilitadas) > 0 && !habilitadas[act] {
		slog.Warn("multiactividad: actividad del ítem no está en habilitadas del padrón, se permite con advertencia (evitar 1017)",
			"item", idx+1, "actividad_item", act, "actividad_principal", actividadPrincipal,
			"habilitadas", habilitadas)
		// No se bloquea: empresa puede tener actividad secundaria registrada fuera de docSector (ej. 8550100 consultoría)
		// pero se deja traza para sincronizar catálogos.
	}
	return act
}

// resolveDocumentoSector determina el documento-sector del SIAT para la
// actividad económica de la empresa consultando el catálogo sincronizado
// actividadesDocumentoSector (tabla siat_actividades_doc_sector). Prefiere la
// factura de compraventa (FCV); si la actividad solo está asociada a sectores
// educativos (p.ej. 8549100 -> FSEDU), usa ese sector.
func (uc *InvoiceUsecase) resolveDocumentoSector(companyID, actividad string) (int, error) {
	actividad = strings.TrimSpace(actividad)
	if actividad == "" {
		return 0, domain.NewConflictError("no se puede resolver documento-sector: falta el código de actividad económica (configure la actividad principal de la empresa o envíe codigoActividad en los ítems)")
	}
	if uc.docSectorRepo == nil {
		return 0, domain.NewConflictError("no se puede resolver documento-sector: sincronice actividadesDocumentoSector")
	}
	items, err := uc.docSectorRepo.ListByActividad(companyID, actividad)
	if err != nil {
		return 0, fmt.Errorf("no se pudo consultar actividadesDocumentoSector: %w", err)
	}
	found := 0
	for _, item := range items {
		switch strings.TrimSpace(item.TipoDocumentoSector) {
		case "FCV":
			return item.CodigoDocumentoSector, nil
		case "FSEDU":
			found = item.CodigoDocumentoSector
		}
	}
	if found > 0 {
		return found, nil
	}
	return 0, domain.NewConflictError(fmt.Sprintf("la actividad %s no tiene documento-sector sincronizado; sincronice actividadesDocumentoSector", actividad))
}

func (uc *InvoiceUsecase) prepareFiscalReadiness(ctx context.Context, companyID, posID string) error {
	// En una caída del SIN la venta se arma con lo que el punto de venta ya
	// tiene: no se espera al SIN y se aceptan catálogos locales con más de 24h.
	outage := false
	if uc.fiscalReadiness != nil {
		active, err := uc.activeContingency(ctx, posID)
		if err != nil {
			return err
		}
		degraded, _ := uc.siatHealth.Degraded(companyID)
		outage = uc.contingencyRepo != nil && (active != nil || degraded)
		if !outage {
			prepCtx, cancel := uc.withEmissionTimeout(ctx)
			done := uc.siatHealth.Begin(companyID)
			err := uc.fiscalReadiness.EnsureReady(prepCtx, companyID, posID)
			done()
			cancel()
			if err != nil {
				if !isSIATOutage(err) || uc.contingencyRepo == nil {
					return err
				}
				uc.siatHealth.Fail(companyID, "preparación fiscal: "+err.Error())
				slog.Warn("preparación fiscal: SIN no disponible; la venta seguirá en contingencia", "tenant_id", companyID, "point_of_sale_id", posID, "error", err)
				outage = true
			}
		}
	}
	return uc.ensureCatalogReadiness(companyID, posID, outage)
}
