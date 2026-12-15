package domain

import (
	"errors"
	"time"
)

type SiatEnvironment string

const (
	EnvironmentPiloto     SiatEnvironment = "PILOTO"
	EnvironmentProduccion SiatEnvironment = "PRODUCCION"
)

// CodigoAmbiente devuelve el código numérico que el SIAT espera para el ambiente:
// 1 = producción, 2 = piloto/pruebas.
func (e SiatEnvironment) CodigoAmbiente() int {
	if e == EnvironmentProduccion {
		return 1
	}
	return 2
}

// ErrCompanyNitConflict indica que ya existe una empresa con el mismo NIT
var ErrCompanyNitConflict = errors.New("ya existe una empresa registrada con este NIT")

// ErrCompanyHasDependencies indica que la empresa tiene registros asociados
// y no puede eliminarse (integridad referencial).
var ErrCompanyHasDependencies = errors.New("no se puede eliminar: la empresa tiene puntos de venta, clientes o facturas asociados")

type Company struct {
	SandboxScenario       string          `json:"sandboxScenario,omitempty"`
	WorkspaceAccountID    string          `json:"workspaceAccountId"`
	Sandbox               bool            `json:"sandbox"`
	ID                    string          `json:"id"`
	AuthOrganizationID    string          `json:"authOrganizationId,omitempty"`
	Nit                   string          `json:"nit"`
	BusinessName          string          `json:"businessName"`
	Ambiente              SiatEnvironment `json:"ambiente"`
	Modalidad             int             `json:"modalidad"` // 1 electrónica, 2 computarizada (default 1)
	Municipio             string          `json:"municipio,omitempty"`
	Direccion             string          `json:"direccion,omitempty"`
	Telefono              string          `json:"telefono,omitempty"`
	CodigoActividad       *string         `json:"codigoActividad,omitempty"`
	PiePagina             string          `json:"piePagina,omitempty"`
	UsuarioSiat           string          `json:"usuarioSiat,omitempty"`
	CertificateWebhookURL string          `json:"certificateWebhookUrl,omitempty"`
	InvoiceEmailEnabled   bool            `json:"invoiceEmailEnabled"`
	// EncryptedTokenDelegado se persiste cifrado en tenant_configs y nunca se
	// expone en respuestas JSON.
	EncryptedTokenDelegado string    `json:"-"`
	CreatedAt              time.Time `json:"createdAt"`
	UpdatedAt              time.Time `json:"updatedAt"`
}
