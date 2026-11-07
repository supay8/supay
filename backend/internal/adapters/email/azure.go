package emailprovider

import (
	"context"
	"errors"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

// AzureProvider implements Microsoft's ACS SMTP flow: mandatory STARTTLS,
// TLS >= 1.2, the SMTP Username linked to an Entra app and its client secret.
// The SMTP endpoint performs the Entra exchange; no Azure credentials SDK is
// required in this application for this documented authentication flow.
type AzureProvider struct{ smtp *SMTPProvider }

var _ ports.EmailProvider = (*AzureProvider)(nil)

func NewAzure(cfg SMTPConfig) (*AzureProvider, error) {
	if cfg.Host != "" && !strings.EqualFold(cfg.Host, AzureSMTPHost) {
		return nil, errors.New("el provider azure requiere SMTP_HOST=smtp.azurecomm.net; para otro host use EMAIL_PROVIDER=smtp")
	}
	if cfg.Port != 0 && cfg.Port != 587 {
		return nil, errors.New("el provider azure requiere SMTP_PORT=587 con STARTTLS")
	}
	if cfg.Auth != "" && cfg.Auth != "auto" && cfg.Auth != "login" {
		return nil, errors.New("el provider azure requiere SMTP_AUTH=login")
	}
	if strings.TrimSpace(cfg.Username) == "" || cfg.Password == "" {
		return nil, errors.New("azure requiere SMTP_USERNAME (SMTP Username de ACS) y SMTP_PASSWORD (client secret de Entra)")
	}
	cfg.Host, cfg.Port, cfg.Auth = AzureSMTPHost, 587, "login"
	provider, err := NewSMTP(cfg)
	if err != nil {
		return nil, err
	}
	return &AzureProvider{smtp: provider}, nil
}

func (p *AzureProvider) Send(ctx context.Context, message domain.EmailMessage) error {
	return p.smtp.Send(ctx, message)
}
