package domain

import "time"

// Customer es una dimensión histórica/analítica del receptor. Solo el flujo de
// facturación puede insertar registros; nunca se usa para reconstruir una
// factura, que conserva su propio snapshot fiscal.
type Customer struct {
	ID             string    `json:"id"`
	CompanyId      string    `json:"companyId"`
	DocumentType   string    `json:"documentType"`
	DocumentNumber string    `json:"documentNumber"`
	Complement     *string   `json:"complement,omitempty"`
	Email          *string   `json:"email,omitempty"`
	Name           string    `json:"name"`
	CodigoCliente  string    `json:"codigoCliente"`
	CreatedAt      time.Time `json:"createdAt"`
}
