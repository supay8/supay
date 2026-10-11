package domain

import (
	"encoding/json"
	"errors"
	"time"
)

// ErrPointOfSaleCodeConflict indica que ya existe un punto de venta con el mismo código
// para la empresa y sucursal (violación del índice único compuesto).
var ErrPointOfSaleCodeConflict = errors.New("ya existe un punto de venta con este código para la empresa y sucursal")

// ErrPointOfSaleHasDependencies indica que el punto de venta tiene registros
// asociados y no puede eliminarse (integridad referencial).
var ErrPointOfSaleHasDependencies = errors.New("no se puede eliminar: el punto de venta tiene CUFDs, facturas o eventos de contingencia asociados")

// ErrTipoPuntoVentaInvalido indica que el codigoTipoPuntoVenta solicitado no está
// en el catálogo oficial sincronizado del SIAT.
var ErrTipoPuntoVentaInvalido = errors.New("código de tipo de punto de venta no válido para esta empresa (sincronice el catálogo)")

type PointOfSale struct {
	ID               string     `json:"id"`
	CompanyId        string     `json:"companyId,omitempty"`
	BranchId         string     `json:"branchId,omitempty"`
	CodigoSucursal   int        `json:"codigoSucursal"`
	CodigoPuntoVenta int        `json:"codigoPuntoVenta"`
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	Cuis             *string    `json:"cuis,omitempty"`
	CuisCreatedAt    *time.Time `json:"cuisCreatedAt,omitempty"`
	CuisExpiresAt    *time.Time `json:"cuisExpiresAt,omitempty"`
	IsActive         bool       `json:"isActive"`
	SiatCode         *int       `json:"siatCode,omitempty"`
	Status           string     `json:"status,omitempty"`
	CreatedAt        time.Time  `json:"createdAt"`

	// Datos del registro oficial ante el SIAT (operación registroPuntoVenta)
	TipoPuntoVenta   *int            `json:"tipoPuntoVenta,omitempty"`
	SiatTransaccion  bool            `json:"siatTransaccion"`
	SiatRegisteredAt *time.Time      `json:"siatRegisteredAt,omitempty"`
	SiatResponse     json.RawMessage `json:"siatResponse,omitempty"`
	SiatError        *string         `json:"siatError,omitempty"`
}
