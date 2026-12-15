package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
)

// MinimalInvoiceRequest is the public camelCase contract for direct emission.
type MinimalInvoiceRequest struct {
	Offline            bool                   `json:"offline,omitempty"`
	PointOfSaleID      string                 `json:"posId"`
	Customer           MinimalInvoiceCustomer `json:"customer"`
	Items              []MinimalInvoiceItem   `json:"items"`
	InvoiceType        string                 `json:"invoiceType,omitempty"`
	Sector             string                 `json:"sector,omitempty"`
	Data               json.RawMessage        `json:"data,omitempty"`
	Layout             string                 `json:"layout,omitempty"`
	ReferenceInvoiceID *string                `json:"referenceInvoiceId,omitempty"`
	Payment            *MinimalInvoicePayment `json:"payment,omitempty"`
	Total              *float64               `json:"total,omitempty"`
}

type MinimalInvoicePayment struct {
	MethodCode   int     `json:"methodCode"`
	CurrencyCode int     `json:"currencyCode"`
	ExchangeRate float64 `json:"exchangeRate"`
}

type MinimalInvoiceCustomer struct {
	ID             string  `json:"id,omitempty"`
	DocumentType   string  `json:"documentType,omitempty"`
	DocumentNumber string  `json:"documentNumber,omitempty"`
	Complement     *string `json:"complement,omitempty"`
	Name           string  `json:"name,omitempty"`
	Email          string  `json:"email,omitempty"`
}

type MinimalInvoiceItem struct {
	SKU               string          `json:"sku"`
	Description       string          `json:"description"`
	CodigoActividad   string          `json:"codigoActividad"`
	CodigoProductoSin int64           `json:"codigoProductoSin"`
	UnidadMedida      int             `json:"unidadMedida"`
	Quantity          float64         `json:"quantity"`
	Price             float64         `json:"price"`
	Discount          float64         `json:"discount,omitempty"`
	Data              json.RawMessage `json:"data,omitempty"`
}

// InvoicePreview exposes the fields inferred by the API without persisting a
// customer or an invoice.
type InvoicePreview struct {
	PointOfSaleID         string                 `json:"posId"`
	Customer              InvoicePreviewCustomer `json:"customer"`
	Items                 []InvoicePreviewItem   `json:"items"`
	InvoiceType           string                 `json:"invoiceType"`
	CodigoDocumentoSector int                    `json:"codigoDocumentoSector"`
	CodigoMetodoPago      int                    `json:"codigoMetodoPago"`
	CodigoMoneda          int                    `json:"codigoMoneda"`
	TipoCambio            float64                `json:"tipoCambio"`
	Subtotal              float64                `json:"subtotal"`
	Total                 float64                `json:"total"`
	Layout                string                 `json:"layout,omitempty"`
	ReferenceInvoiceID    *string                `json:"referenceInvoiceId,omitempty"`
	Data                  json.RawMessage        `json:"data,omitempty"`
}

type InvoicePreviewCustomer struct {
	ID             string  `json:"id,omitempty"`
	DocumentType   string  `json:"documentType"`
	DocumentNumber string  `json:"documentNumber"`
	Complement     *string `json:"complement,omitempty"`
	Name           string  `json:"name"`
	Email          string  `json:"email,omitempty"`
}

type InvoicePreviewItem struct {
	SKU                   string  `json:"sku"`
	Description           string  `json:"description"`
	Quantity              float64 `json:"quantity"`
	UnitPrice             float64 `json:"unitPrice"`
	Discount              float64 `json:"discount"`
	Subtotal              float64 `json:"subtotal"`
	CodigoActividad       string  `json:"codigoActividad"`
	CodigoProductoSin     int64   `json:"codigoProductoSin"`
	UnidadMedida          int     `json:"unidadMedida"`
	CodigoDocumentoSector int     `json:"codigoDocumentoSector"`
}

type SimplifiedInvoice struct {
	Request CreateInvoiceRequest
	Preview InvoicePreview
}

// InvoiceRequestSimplifier translates the public six-field request into the
// complete internal request used by the existing invoice use case.
type InvoiceRequestSimplifier struct {
	uc *InvoiceUsecase
}

func NewInvoiceRequestSimplifier(uc *InvoiceUsecase) *InvoiceRequestSimplifier {
	return &InvoiceRequestSimplifier{uc: uc}
}

func (s *InvoiceRequestSimplifier) Simplify(ctx context.Context, input MinimalInvoiceRequest) (*SimplifiedInvoice, error) {
	if s == nil || s.uc == nil {
		return nil, domain.NewConflictError("el simplificador de facturas no está configurado")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	pointOfSaleID := strings.TrimSpace(input.PointOfSaleID)
	if pointOfSaleID == "" {
		return nil, domain.NewBadRequestError("posId es obligatorio")
	}
	slog.Debug("preparar solicitud de factura", "pos_id", pointOfSaleID)
	pos, err := s.uc.posRepo.GetByID(pointOfSaleID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.NewNotFoundError("punto de venta no encontrado")
		}
		return nil, err
	}
	if tenantID, ok := fiscal.CompanyIDFromContext(ctx); ok && pos.CompanyId != tenantID {
		return nil, domain.NewNotFoundError("punto de venta no encontrado")
	}
	if !pos.IsActive {
		return nil, domain.NewBadRequestError("el punto de venta está inactivo")
	}
	company, err := s.uc.companyRepo.GetByID(pos.CompanyId)
	if err != nil {
		return nil, domain.NewNotFoundError("empresa no encontrada")
	}
	if err := s.uc.prepareFiscalReadiness(ctx, company.ID, pos.ID); err != nil {
		return nil, err
	}

	invoiceType, err := normalizeInvoiceType(input.InvoiceType)
	if err != nil {
		return nil, err
	}
	sector, err := resolveSectorAlias(input.Sector)
	if err != nil {
		return nil, err
	}

	request := CreateInvoiceRequest{
		CompanyId:             company.ID,
		PointOfSaleId:         pos.ID,
		InvoiceType:           invoiceType,
		CodigoDocumentoSector: sector,
		CodigoMetodoPago:      1,
		CodigoMoneda:          1,
		TipoCambio:            1,
		DatosSector:           input.Data,
		Layout:                strings.TrimSpace(input.Layout),
		ReferenciaFacturaId:   input.ReferenceInvoiceID,
		Modalidad:             s.uc.effectiveModalidadForCompany(company),
		Total:                 input.Total,
	}
	if input.Payment != nil {
		if input.Payment.MethodCode <= 0 || input.Payment.CurrencyCode <= 0 || input.Payment.ExchangeRate <= 0 {
			return nil, domain.NewBadRequestError("payment requiere methodCode, currencyCode y exchangeRate mayores a cero")
		}
		request.CodigoMetodoPago = input.Payment.MethodCode
		request.CodigoMoneda = input.Payment.CurrencyCode
		request.TipoCambio = input.Payment.ExchangeRate
	}
	if sector == 0 && (invoiceType == "credit_note" || invoiceType == "debit_note") {
		request.CodigoDocumentoSector = fiscal.SectorNotaCreditoDebito
	}

	customer, err := s.resolveCustomer(company.ID, input.Customer, &request)
	if err != nil {
		return nil, err
	}
	if len(input.Items) == 0 && input.ReferenceInvoiceID == nil && input.Total == nil {
		return nil, domain.NewBadRequestError("items debe contener al menos un producto")
	}
	request.Items = make([]CreateInvoiceItemRequest, 0, len(input.Items))
	adjustmentSnapshot := esSectorAjuste(request.CodigoDocumentoSector) && input.ReferenceInvoiceID != nil
	for index, item := range input.Items {
		if strings.TrimSpace(item.SKU) == "" {
			return nil, domain.NewBadRequestError(fmt.Sprintf("items[%d].sku es obligatorio", index))
		}
		if item.Quantity <= 0 {
			return nil, domain.NewBadRequestError(fmt.Sprintf("items[%d].quantity debe ser mayor a cero", index))
		}
		if item.Price < 0 || item.Discount < 0 || item.Discount > item.Quantity*item.Price {
			return nil, domain.NewBadRequestError(fmt.Sprintf("items[%d] tiene precio o descuento inválido", index))
		}
		description := strings.TrimSpace(item.Description)
		if description == "" && !adjustmentSnapshot {
			return nil, domain.NewBadRequestError(fmt.Sprintf("items[%d].description es obligatorio", index))
		}
		activity := strings.TrimSpace(item.CodigoActividad)
		if activity == "" && company.CodigoActividad != nil {
			activity = strings.TrimSpace(*company.CodigoActividad)
		}
		if (activity == "" || item.CodigoProductoSin <= 0 || item.UnidadMedida <= 0) && !adjustmentSnapshot {
			return nil, domain.NewBadRequestError(fmt.Sprintf("items[%d] requiere codigoActividad, codigoProductoSin y unidadMedida válidos", index))
		}
		var sinCode string
		var unit int
		if item.CodigoProductoSin > 0 {
			sinCode = strconv.FormatInt(item.CodigoProductoSin, 10)
		}
		if item.UnidadMedida > 0 {
			unit = item.UnidadMedida
		}
		var activityPtr, sinCodePtr *string
		var unitPtr *int
		if activity != "" {
			activityPtr = &activity
		}
		if sinCode != "" {
			sinCodePtr = &sinCode
		}
		if unit > 0 {
			unitPtr = &unit
		}
		request.Items = append(request.Items, CreateInvoiceItemRequest{
			SKU:               strings.TrimSpace(item.SKU),
			Description:       description,
			CodigoActividad:   activityPtr,
			CodigoProductoSin: sinCodePtr,
			UnitCode:          unitPtr,
			Quantity:          item.Quantity,
			UnitPrice:         item.Price,
			Discount:          item.Discount,
			SectorData:        item.Data,
		})
	}

	if request.CodigoDocumentoSector > 0 {
		p, err := fiscal.PerfilSectorLayout(request.CodigoDocumentoSector, request.Layout)
		if err != nil {
			return nil, domain.NewBadRequestError(err.Error())
		}
		if !p.HasBuilder() {
			return nil, domain.NewBadRequestError("sector 33 no tiene constructor en go-siat; use /invoices con archivo, hash_archivo y cuf")
		}
		if err := p.ValidarModalidad(request.Modalidad); err != nil {
			return nil, domain.NewBadRequestError(err.Error())
		}
		if p.EsAjuste() && (request.ReferenciaFacturaId == nil || strings.TrimSpace(*request.ReferenciaFacturaId) == "") {
			return nil, domain.NewBadRequestError("referenceInvoiceId es obligatorio para documentos de ajuste")
		}
	}
	reference, err := s.uc.autofillDocumentoAjusteDescuento(&request, company.ID)
	if err != nil {
		return nil, err
	}
	if reference != nil && !sameCustomerSnapshot(reference.Customer, domain.Customer{
		DocumentType: request.ClientDocumentType, DocumentNumber: request.ClientDocumentNumber,
		Complement: request.ClientComplement, Name: request.ClientName,
	}) {
		return nil, domain.NewBadRequestError("el receptor debe coincidir con el snapshot de la factura referenciada")
	}
	if request.CodigoDocumentoSector == 0 {
		request.CodigoDocumentoSector, err = s.uc.resolveInvoiceSector(request.InvoiceType, company, request.Items)
		if err != nil {
			return nil, err
		}
	}

	profile, err := fiscal.PerfilSectorLayout(request.CodigoDocumentoSector, request.Layout)
	if err != nil {
		return nil, domain.NewBadRequestError(fmt.Sprintf("documento-sector %d no soportado: %v", request.CodigoDocumentoSector, err))
	}
	if err := profile.ValidarModalidad(s.uc.effectiveModalidadForCompany(company)); err != nil {
		return nil, domain.NewBadRequestError(err.Error())
	}
	if !profile.HasBuilder() {
		return nil, domain.NewBadRequestError("sector 33 no tiene constructor en go-siat; use /invoices con archivo, hash_archivo y cuf")
	}
	if profile.DetalleUnico && len(request.Items) != 1 {
		return nil, domain.NewBadRequestError(fmt.Sprintf("el sector %d requiere exactamente un ítem", profile.Codigo))
	}
	if len(request.Items) == 0 && profile.ConDetalle {
		return nil, domain.NewBadRequestError("items debe contener al menos un producto")
	}
	if input.Total != nil && (profile.ConDetalle || len(request.Items) > 0 || *input.Total < 0) {
		return nil, domain.NewBadRequestError("total solo se admite sin items en sectores sin detalle y debe ser no negativo")
	}
	if !profile.ConDetalle && len(request.Items) == 0 && input.Total == nil {
		return nil, domain.NewBadRequestError("total es obligatorio para documentos sin detalle")
	}
	if profile.EsAjuste() && (request.ReferenciaFacturaId == nil || strings.TrimSpace(*request.ReferenciaFacturaId) == "") {
		return nil, domain.NewBadRequestError("referenceInvoiceId es obligatorio para documentos de ajuste")
	}
	if !profile.EsAjuste() && request.ReferenciaFacturaId != nil {
		return nil, domain.NewBadRequestError("referenceInvoiceId solo corresponde a documentos de ajuste")
	}
	if !profile.EsAjuste() && (request.InvoiceType == "credit_note" || request.InvoiceType == "debit_note") {
		return nil, domain.NewBadRequestError("invoiceType de nota requiere un sector de documento de ajuste")
	}
	values, err := profile.PrepararDatosSector(fiscal.SolicitudFactura{DatosSector: request.DatosSector})
	if err != nil {
		return nil, domain.NewBadRequestError(err.Error())
	}
	request.DatosSector, err = json.Marshal(values)
	if err != nil {
		return nil, err
	}

	preview := InvoicePreview{
		PointOfSaleID:         pos.ID,
		Customer:              customer,
		InvoiceType:           request.InvoiceType,
		CodigoDocumentoSector: request.CodigoDocumentoSector,
		CodigoMetodoPago:      request.CodigoMetodoPago,
		CodigoMoneda:          request.CodigoMoneda,
		TipoCambio:            request.TipoCambio,
		Items:                 make([]InvoicePreviewItem, 0, len(request.Items)),
		Layout:                request.Layout,
		ReferenceInvoiceID:    request.ReferenciaFacturaId,
		Data:                  request.DatosSector,
	}
	for index := range request.Items {
		item := &request.Items[index]
		item.Quantity, item.UnitPrice, item.Discount = fiscal.NormalizarImportesItem(profile.Codigo, item.Quantity, item.UnitPrice, item.Discount)
		if item.Quantity <= 0 {
			return nil, domain.NewBadRequestError("quantity debe ser mayor a cero con la precisión del sector")
		}
		if _, err := profile.ValidarDatosDetalle(request.Items[index].SectorData); err != nil {
			return nil, domain.NewBadRequestError(fmt.Sprintf("ítem %d: %v", index+1, err))
		}
		request.Items[index].Code = request.Items[index].SKU
		subtotal := round2(request.Items[index].Quantity*request.Items[index].UnitPrice - request.Items[index].Discount)
		preview.Subtotal += subtotal
		preview.Items = append(preview.Items, InvoicePreviewItem{
			SKU:                   request.Items[index].Code,
			Description:           request.Items[index].Description,
			Quantity:              request.Items[index].Quantity,
			UnitPrice:             request.Items[index].UnitPrice,
			Discount:              request.Items[index].Discount,
			Subtotal:              subtotal,
			CodigoActividad:       cadenaOpcional(request.Items[index].CodigoActividad),
			CodigoProductoSin:     mustParseInt64(cadenaOpcional(request.Items[index].CodigoProductoSin)),
			UnidadMedida:          valueOrZero(request.Items[index].UnitCode),
			CodigoDocumentoSector: request.CodigoDocumentoSector,
		})
	}
	preview.Subtotal = round2(preview.Subtotal)
	preview.Total = preview.Subtotal
	if input.Total != nil {
		preview.Subtotal = round2(*input.Total)
		preview.Total = preview.Subtotal
	}
	preview.Total, err = fiscal.TotalDocumento(preview.Subtotal, request.DatosSector)
	if err != nil {
		return nil, domain.NewBadRequestError(err.Error())
	}

	return &SimplifiedInvoice{Request: request, Preview: preview}, nil
}

func (s *InvoiceRequestSimplifier) resolveCustomer(_ string, input MinimalInvoiceCustomer, request *CreateInvoiceRequest) (InvoicePreviewCustomer, error) {
	if strings.TrimSpace(input.ID) != "" {
		return InvoicePreviewCustomer{}, domain.NewBadRequestError("customer.id no está permitido; envíe el snapshot completo del receptor")
	}
	documentType, err := normalizeDocumentType(input.DocumentType)
	if err != nil {
		return InvoicePreviewCustomer{}, err
	}
	documentNumber := strings.TrimSpace(input.DocumentNumber)
	name := strings.TrimSpace(input.Name)
	if documentNumber == "" || name == "" {
		return InvoicePreviewCustomer{}, domain.NewBadRequestError("customer.documentNumber y customer.name son obligatorios")
	}
	email := strings.TrimSpace(input.Email)
	request.ClientDocumentType = documentType
	request.ClientDocumentNumber = documentNumber
	request.ClientComplement = input.Complement
	request.ClientName = name
	request.ClientEmail = email
	return InvoicePreviewCustomer{
		DocumentType: documentType, DocumentNumber: documentNumber,
		Complement: input.Complement, Name: name, Email: email,
	}, nil
}

func mustParseInt64(value string) int64 {
	parsed, _ := strconv.ParseInt(value, 10, 64)
	return parsed
}

func valueOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func normalizeDocumentType(value string) (string, error) {
	alias := normalizeAlias(value)
	if alias == "" {
		return "CI", nil
	}
	types := map[string]string{
		"1": "CI", "ci": "CI", "cedula": "CI", "cedula_identidad": "CI",
		"2": "CEX", "cex": "CEX", "extranjero": "CEX",
		"3": "PAS", "pas": "PAS", "pasaporte": "PAS",
		"4": "NIT", "nit": "NIT",
		"5": "OD", "od": "OD", "otro": "OD",
	}
	if result, ok := types[alias]; ok {
		return result, nil
	}
	return "", domain.NewBadRequestError(fmt.Sprintf("customer.documentType %q no soportado", value))
}

func normalizeInvoiceType(value string) (string, error) {
	alias := normalizeAlias(value)
	switch alias {
	case "", "sale", "venta", "compraventa", "compra_venta":
		return "sale", nil
	case "education", "educacion", "educativo":
		return "education", nil
	case "credit_note", "nota_credito":
		return "credit_note", nil
	case "debit_note", "nota_debito":
		return "debit_note", nil
	default:
		return "", domain.NewBadRequestError(fmt.Sprintf("invoiceType %q no soportado por el contrato mínimo", value))
	}
}

func resolveSectorAlias(value string) (int, error) {
	alias := normalizeAlias(value)
	if alias == "" || alias == "auto" {
		return 0, nil
	}
	if code, err := strconv.Atoi(alias); err == nil && code > 0 {
		return code, nil
	}
	aliases := map[string]int{
		"sale": 1, "venta": 1, "compraventa": 1, "compra_venta": 1,
		"education": 11, "educacion": 11, "educativo": 11,
	}
	if code, ok := aliases[alias]; ok {
		return code, nil
	}
	return 0, domain.NewBadRequestError(fmt.Sprintf("sector %q no reconocido; use auto, un código SIAT o un alias documentado", value))
}

func normalizeAlias(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n",
		"-", "_", " ", "_",
	)
	return replacer.Replace(value)
}

func (uc *InvoiceUsecase) PreviewSimplified(ctx context.Context, request MinimalInvoiceRequest) (*InvoicePreview, error) {
	result, err := NewInvoiceRequestSimplifier(uc).Simplify(ctx, request)
	if err != nil {
		return nil, err
	}
	return &result.Preview, nil
}

func (uc *InvoiceUsecase) CreateSimplified(ctx context.Context, request MinimalInvoiceRequest) (*domain.Invoice, error) {
	result, err := NewInvoiceRequestSimplifier(uc).Simplify(ctx, request)
	if err != nil {
		return nil, err
	}
	invoice, err := uc.Create(ctx, result.Request)
	if err != nil || !request.Offline {
		return invoice, err
	}
	prepared, err := uc.prepareDeclaredOffline(ctx, invoice)
	if err != nil {
		return invoice, err
	}
	return prepared, nil
}

func (uc *InvoiceUsecase) EmitSimplified(ctx context.Context, request MinimalInvoiceRequest) (*domain.Invoice, error) {
	sector, err := resolveSectorAlias(request.Sector)
	if err != nil {
		return nil, err
	}
	if sector == 30 {
		return nil, domain.NewBadRequestError("el sector 30 requiere emisión masiva; use /v1/siat/bulk/{posId}")
	}
	invoice, err := uc.CreateSimplified(ctx, request)
	if err != nil {
		return invoice, err
	}
	if invoice.Status != domain.InvoicePending {
		return invoice, nil
	}
	emitted, err := uc.Emit(ctx, invoice.ID)
	if err != nil {
		// Preserve the ID of the persisted invoice so callers can reconcile it.
		return invoice, err
	}
	return emitted, nil
}
