package domain

import (
	"errors"
	"time"
)

// ErrCertificateUnavailable indica que el .p12 de la empresa está registrado pero
// no se puede leer del storage (volumen mal montado, ref de otro host, archivo
// borrado). Es una falla de configuración, no de conectividad con el SIN.
var ErrCertificateUnavailable = errors.New("certificado no disponible en el storage")

// CertificateStatus indica el estado de un certificado digital.
type CertificateStatus string

const (
	CertificateActive  CertificateStatus = "ACTIVE"
	CertificateExpired CertificateStatus = "EXPIRED"
	CertificateRevoked CertificateStatus = "REVOKED"
	CertificatePending CertificateStatus = "PENDING"
)

// Certificate gestiona exclusivamente los certificados digitales (P12/PEM)
// usados para firmar facturas electrónicas ante el SIAT. El password y los
// bytes P12 se persisten cifrados con AES-GCM; nunca en texto plano.
type Certificate struct {
	ID           string            `json:"id"`
	CompanyId    string            `json:"companyId"`
	Name         string            `json:"name"`
	Type         string            `json:"type"` // P12, PEM
	Status       CertificateStatus `json:"status"`
	NotBefore    time.Time         `json:"notBefore"`
	NotAfter     time.Time         `json:"notAfter"`
	Issuer       string            `json:"issuer,omitempty"`
	Subject      string            `json:"subject,omitempty"`
	Thumbprint   string            `json:"thumbprint,omitempty"`
	SiatUserCode string            `json:"siatUserCode,omitempty"`
	ConfigPath   string            `json:"configPath,omitempty"`
	RenewedFrom  *string           `json:"renewedFrom,omitempty"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`

	// Material de firma cifrado en reposo.
	EncryptedP12Password string `json:"-"`
	P12StorageRef        string `json:"p12StorageRef,omitempty"` // ref R2/local al .p12 cifrado

	Company Company `json:"company"`
}
