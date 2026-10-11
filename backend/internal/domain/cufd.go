package domain

import "time"

type Cufd struct {
	ID            string    `json:"id"`
	PointOfSaleID string    `json:"posId"`
	Cufd          string    `json:"cufd"`
	ControlCode   string    `json:"controlCode"`
	Direccion     string    `json:"direccion"`
	CodigoQR      *string   `json:"codigoQr,omitempty"`
	ValidFrom     time.Time `json:"validFrom"`
	ValidTo       time.Time `json:"validTo"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"createdAt"`
}
