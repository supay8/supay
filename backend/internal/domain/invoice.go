package domain

import (
	"encoding/json"
	"time"
)

type InvoiceStatus string

const (
	InvoicePending   InvoiceStatus = "PENDING"
	InvoiceSending   InvoiceStatus = "SENDING"
	InvoiceSent      InvoiceStatus = "SENT"
	InvoiceAccepted  InvoiceStatus = "ACCEPTED"
	InvoiceRejected  InvoiceStatus = "REJECTED"
	InvoiceObserved  InvoiceStatus = "OBSERVED"
	InvoiceOffline   InvoiceStatus = "OFFLINE"
	InvoiceCancelled InvoiceStatus = "CANCELLED"
)

// Valid indica si el estado es uno de los valores conocidos.
func (s InvoiceStatus) Valid() bool {
	switch s {
	case InvoicePending, InvoiceSending, InvoiceSent, InvoiceAccepted,
		InvoiceRejected, InvoiceObserved, InvoiceOffline, InvoiceCancelled:
		return true
	}
	return false
}

// InvoiceStatuses lista los estados válidos para mensajes de validación.
func InvoiceStatuses() string {
	return "PENDING, SENDING, SENT, ACCEPTED, REJECTED, OBSERVED, OFFLINE, CANCELLED"
}

type InvoiceItem struct {
	ID                string  `json:"id"`
	InvoiceId         string  `json:"invoiceId"`
	Code              string  `json:"code"`
	Description       string  `json:"description"`
	CodigoActividad   *string `json:"codigoActividad,omitempty"`
	CodigoProductoSin *string `json:"codigoProductoSin,omitempty"`
	UnitCode          *int    `json:"unidadMedida,omitempty"`
	Quantity          float64 `json:"quantity"`
	UnitPrice         float64 `json:"unitPrice"`
	Discount          float64 `json:"discount"`
	Subtotal          float64 `json:"subtotal"`
	// SectorData contiene los campos sectoriales del detalle (ítem) validados
	// contra CamposDetalle del perfil del documento-sector. Opcional: un ítem
	// sin SectorData mantiene exactamente el comportamiento anterior.
	SectorData json.RawMessage `json:"sectorData,omitempty"`
}

type Invoice struct {
	FiscalRequest json.RawMessage `json:"-"`
	ID            string          `json:"id"`
	CompanyId     string          `json:"companyId"`
	CustomerId    string          `json:"customerId"`
	// Customer es el snapshot fiscal inmutable del receptor. CustomerId solo
	// enlaza la fila histórica usada para analítica y no es fuente fiscal.
	PointOfSaleId         string          `json:"posId"`
	CufdId                string          `json:"cufdId"`
	ContingencyEventId    *string         `json:"contingencyEventId,omitempty"`
	InvoiceNumber         int             `json:"invoiceNumber"`
	Cuf                   *string         `json:"cuf,omitempty"`
	EmissionType          string          `json:"emissionType"`
	CodigoMetodoPago      int             `json:"codigoMetodoPago"`
	CodigoMoneda          int             `json:"codigoMoneda"`
	TipoCambio            float64         `json:"tipoCambio"`
	CodigoDocumentoSector int             `json:"codigoDocumentoSector"`
	Layout                string          `json:"layout,omitempty"`
	Modalidad             int             `json:"modalidad"`
	CodigoTipoFactura     int             `json:"codigoTipoFactura"`
	Archivo               string          `json:"archivo,omitempty"`
	HashArchivo           string          `json:"hashArchivo,omitempty"`
	NombreEstudiante      *string         `json:"nombreEstudiante,omitempty"`
	PeriodoFacturado      *string         `json:"periodoFacturado,omitempty"`
	SectorData            json.RawMessage `json:"sectorData,omitempty"`
	AjustaFacturaId       *string         `json:"ajustaFacturaId,omitempty"`
	IssueDate             time.Time       `json:"issueDate"`
	Subtotal              float64         `json:"subtotal"`
	Discount              float64         `json:"discount"`
	Total                 float64         `json:"total"`
	// Xml es un artefacto transitorio devuelto por el adaptador. Nunca se
	// persiste en PostgreSQL; su fuente canónica es object storage.
	Xml               *string       `json:"xml,omitempty"`
	XmlHash           *string       `json:"xmlHash,omitempty"`
	SiatReceptionCode *string       `json:"siatReceptionCode,omitempty"`
	SiatMensajes      *string       `json:"siatMensajes,omitempty"`
	MotivoAnulacion   *int          `json:"motivoAnulacion,omitempty"`
	FechaAnulacion    *time.Time    `json:"fechaAnulacion,omitempty"`
	Status            InvoiceStatus `json:"status"`
	CreatedAt         time.Time     `json:"createdAt"`

	Company     Company        `json:"company"`
	Customer    Customer       `json:"customer"`
	PointOfSale PointOfSale    `json:"pos"`
	CufdRecord  Cufd           `json:"cufdRecord"`
	Items       []InvoiceItem  `json:"items"`
	Events      []InvoiceEvent `json:"events,omitempty"`
}

// InvoiceListFilter acota el listado de facturas de un tenant por POS opcional, estado y
// rango de fecha de emisión, con paginación. El listado nunca devuelve los
// campos pesados (xml/archivo).
type InvoiceListFilter struct {
	TenantID      string
	PointOfSaleID string
	Status        *InvoiceStatus
	Statuses      []InvoiceStatus
	Query         string
	From          *time.Time
	To            *time.Time
	Limit         int
	Offset        int
}
