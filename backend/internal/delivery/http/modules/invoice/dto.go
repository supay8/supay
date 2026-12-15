package invoice

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/domain/fiscal"
	"github.com/brandsrx/supay/internal/ports"
)

// invoiceCustomerDTO es la representación mínima del cliente en una factura.
type invoiceCustomerDTO struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	DocumentType   string  `json:"documentType"`
	DocumentNumber string  `json:"documentNumber"`
	Complement     *string `json:"complement,omitempty"`
}

// invoiceItemDTO es la representación de un ítem de factura.
type invoiceItemDTO struct {
	ID                string          `json:"id"`
	Code              string          `json:"code"`
	Description       string          `json:"description"`
	CodigoActividad   *string         `json:"codigoActividad,omitempty"`
	CodigoProductoSin *int64          `json:"codigoProductoSin,omitempty"`
	UnitCode          *int            `json:"unidadMedida,omitempty"`
	Quantity          float64         `json:"quantity"`
	UnitPrice         float64         `json:"unitPrice"`
	Discount          float64         `json:"discount"`
	Subtotal          float64         `json:"subtotal"`
	SectorData        json.RawMessage `json:"sectorData,omitempty"`
}

// invoiceDTO es la respuesta pública por defecto de los endpoints de facturas.
// Omite campos pesados (XML, entidades completas) a menos que se pidan con
// ?include=xml,company,pos,cufd,customer,archivo.
type invoiceDTO struct {
	ID                    string                `json:"id"`
	CompanyId             string                `json:"companyId"`
	CustomerId            string                `json:"customerId"`
	PointOfSaleId         string                `json:"posId"`
	CufdId                string                `json:"cufdId,omitempty"`
	ContingencyEventId    *string               `json:"contingencyEventId,omitempty"`
	AjustaFacturaId       *string               `json:"ajustaFacturaId,omitempty"`
	InvoiceNumber         int                   `json:"invoiceNumber"`
	Status                domain.InvoiceStatus  `json:"status"`
	Cuf                   *string               `json:"cuf,omitempty"`
	Subtotal              float64               `json:"subtotal"`
	Discount              float64               `json:"discount"`
	Total                 float64               `json:"total"`
	CodigoMetodoPago      int                   `json:"codigoMetodoPago"`
	CodigoMoneda          int                   `json:"codigoMoneda"`
	TipoCambio            float64               `json:"tipoCambio"`
	CodigoDocumentoSector int                   `json:"codigoDocumentoSector"`
	CodigoTipoFactura     int                   `json:"codigoTipoFactura"`
	Layout                string                `json:"layout,omitempty"`
	Modalidad             int                   `json:"modalidad"`
	NombreEstudiante      *string               `json:"nombreEstudiante,omitempty"`
	PeriodoFacturado      *string               `json:"periodoFacturado,omitempty"`
	SectorData            json.RawMessage       `json:"sectorData,omitempty"`
	EmissionType          string                `json:"emissionType"`
	IssueDate             time.Time             `json:"issueDate"`
	MotivoAnulacion       *int                  `json:"motivoAnulacion,omitempty"`
	FechaAnulacion        *time.Time            `json:"fechaAnulacion,omitempty"`
	SiatReceptionCode     *string               `json:"siatReceptionCode,omitempty"`
	SiatMensajes          []ports.FiscalMessage `json:"siatMensajes,omitempty"`
	Customer              *invoiceCustomerDTO   `json:"customer"`
	Items                 []invoiceItemDTO      `json:"items"`
	CreatedAt             time.Time             `json:"createdAt"`

	// Campos opt-in por ?include=
	Company     *domain.Company     `json:"company,omitempty"`
	PointOfSale *domain.PointOfSale `json:"pos,omitempty"`
	CufdRecord  *domain.Cufd        `json:"cufdRecord,omitempty"`
	Xml         *string             `json:"xml,omitempty"`
	XmlHash     *string             `json:"xmlHash,omitempty"`
	Archivo     string              `json:"archivo,omitempty"`
	HashArchivo string              `json:"hashArchivo,omitempty"`
}

// parseIncludes convierte "xml,company" en un set de includes.
func parseIncludes(raw string) map[string]bool {
	includes := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(strings.ToLower(part))
		if part == "" {
			continue
		}
		includes[part] = true
		if part == "all" {
			includes["xml"] = true
			includes["archivo"] = true
			includes["company"] = true
			includes["pos"] = true
			includes["cufd"] = true
		}
	}
	return includes
}

func toInvoiceItemDTO(it domain.InvoiceItem) invoiceItemDTO {
	return invoiceItemDTO{
		ID:                it.ID,
		Code:              it.Code,
		Description:       it.Description,
		CodigoActividad:   it.CodigoActividad,
		CodigoProductoSin: optionalInt64(it.CodigoProductoSin),
		UnitCode:          it.UnitCode,
		Quantity:          it.Quantity,
		UnitPrice:         it.UnitPrice,
		Discount:          it.Discount,
		Subtotal:          it.Subtotal,
		SectorData:        it.SectorData,
	}
}

func optionalInt64(value *string) *int64 {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func toInvoiceDTO(inv *domain.Invoice, includes map[string]bool) invoiceDTO {
	if includes == nil {
		includes = map[string]bool{}
	}

	// El cliente embebido proviene del snapshot de invoices, nunca de una
	// consulta mutable a customers.
	customerDTO := &invoiceCustomerDTO{
		ID:             inv.Customer.ID,
		Name:           inv.Customer.Name,
		DocumentType:   inv.Customer.DocumentType,
		DocumentNumber: inv.Customer.DocumentNumber,
		Complement:     inv.Customer.Complement,
	}

	dto := invoiceDTO{
		ID:                    inv.ID,
		CompanyId:             inv.CompanyId,
		CustomerId:            inv.CustomerId,
		PointOfSaleId:         inv.PointOfSaleId,
		CufdId:                inv.CufdId,
		ContingencyEventId:    inv.ContingencyEventId,
		AjustaFacturaId:       inv.AjustaFacturaId,
		InvoiceNumber:         inv.InvoiceNumber,
		Status:                inv.Status,
		Cuf:                   inv.Cuf,
		Subtotal:              inv.Subtotal,
		Discount:              inv.Discount,
		Total:                 inv.Total,
		CodigoMetodoPago:      inv.CodigoMetodoPago,
		CodigoMoneda:          inv.CodigoMoneda,
		TipoCambio:            inv.TipoCambio,
		CodigoDocumentoSector: inv.CodigoDocumentoSector,
		CodigoTipoFactura:     inv.CodigoTipoFactura,
		Layout:                inv.Layout,
		Modalidad:             inv.Modalidad,
		NombreEstudiante:      inv.NombreEstudiante,
		PeriodoFacturado:      inv.PeriodoFacturado,
		SectorData:            inv.SectorData,
		EmissionType:          inv.EmissionType,
		IssueDate:             inv.IssueDate,
		MotivoAnulacion:       inv.MotivoAnulacion,
		FechaAnulacion:        inv.FechaAnulacion,
		SiatReceptionCode:     inv.SiatReceptionCode,
		CreatedAt:             inv.CreatedAt,
		Customer:              customerDTO,
		Items:                 make([]invoiceItemDTO, 0, len(inv.Items)),
	}

	if inv.SiatMensajes != nil && *inv.SiatMensajes != "" {
		var msgs []ports.FiscalMessage
		if err := json.Unmarshal([]byte(*inv.SiatMensajes), &msgs); err == nil {
			dto.SiatMensajes = msgs
		}
	}

	for _, it := range inv.Items {
		dto.Items = append(dto.Items, toInvoiceItemDTO(it))
	}

	if includes["company"] {
		dto.Company = &inv.Company
	}
	if includes["pos"] {
		dto.PointOfSale = &inv.PointOfSale
	}
	if includes["cufd"] {
		dto.CufdRecord = &inv.CufdRecord
	}
	if includes["xml"] {
		dto.Xml = inv.Xml
		dto.XmlHash = inv.XmlHash
	}
	if includes["archivo"] {
		dto.Archivo = inv.Archivo
		dto.HashArchivo = inv.HashArchivo
	}

	return dto
}

// sectorCampoDTO describe un campo datos_sector.
type sectorCampoDTO struct {
	JSON      string `json:"json"`
	Requerido bool   `json:"requerido"`
	Tipo      string `json:"tipo"`
	Etiqueta  string `json:"etiqueta,omitempty"`
	Ejemplo   string `json:"ejemplo,omitempty"`
}

// sectorDTO es la representación de un perfil de documento-sector.
type sectorDTO struct {
	Experimental       bool   `json:"experimental"`
	Codigo             int    `json:"codigo"`
	Nombre             string `json:"nombre"`
	Estado             string `json:"estado"`
	TipoDocumento      int    `json:"tipoDocumento"`
	Operacion          string `json:"operacion"`
	Fachada            string `json:"fachada"`
	Layout             string `json:"layout,omitempty"`
	Modalidades        []int  `json:"modalidades,omitempty"`
	Soportado          bool   `json:"soportado"`
	TieneBuilder       bool   `json:"tieneBuilder"`
	EmisionIndividual  bool   `json:"emisionIndividual"`
	EmisionMasiva      bool   `json:"emisionMasiva"`
	RequiereArchivo    bool   `json:"requiereArchivo"`
	ConDetalle         bool   `json:"conDetalle"`
	DetalleUnico       bool   `json:"detalleUnico"`
	MontoSujetoIvaCero bool   `json:"montoSujetoIvaCero"`
	Ajuste             bool   `json:"esAjuste"`
	// Habilitado indica si la empresa (company_id) puede emitir el sector
	// según su catálogo sincronizado actividadesDocumentoSector. nil cuando
	// la consulta no filtra por empresa.
	Habilitado    *bool            `json:"habilitado,omitempty"`
	Campos        []sectorCampoDTO `json:"camposDatosSector"`
	CamposDetalle []sectorCampoDTO `json:"camposDatosSectorDetalle,omitempty"`
}

func estadoSectorBeta(soportado bool) string {
	if soportado {
		return "soportado"
	}
	return "experimental"
}

// humanizarClave convierte una clave snake_case en una etiqueta legible
// (periodo_facturado → "Periodo Facturado").
func humanizarClave(clave string) string {
	words := strings.Split(clave, "_")
	for i, w := range words {
		if w == "" {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func aSectorCampoDTO(c fiscal.CampoSector) sectorCampoDTO {
	dto := sectorCampoDTO{
		JSON:      c.JSON,
		Requerido: c.Requerido,
		Tipo:      c.Tipo,
		Etiqueta:  c.Etiqueta,
		Ejemplo:   c.Ejemplo,
	}
	if dto.Etiqueta == "" {
		dto.Etiqueta = humanizarClave(c.JSON)
	}
	return dto
}
