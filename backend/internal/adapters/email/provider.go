package emailprovider

import (
	"fmt"
	"strings"

	"github.com/brandsrx/supay/internal/ports"
)

const (
	Azure         = "azure"
	SMTP          = "smtp"
	AzureSMTPHost = "smtp.azurecomm.net"
)

type Config struct {
	Provider string
	SMTP     SMTPConfig
}

// ResolveProvider preserves existing custom SMTP configurations. Fresh
// installations default to Azure; an explicit provider always takes precedence.
func ResolveProvider(provider, legacyHost string) string {
	if value := strings.ToLower(strings.TrimSpace(provider)); value != "" {
		return value
	}
	if host := strings.ToLower(strings.TrimSpace(legacyHost)); host != "" && host != AzureSMTPHost {
		return SMTP
	}
	return Azure
}

// New is the only selection point. Adding a provider does not change fiscal
// emission, notification persistence, Cloud Tasks or the invoice processor.
func New(cfg Config) (ports.EmailProvider, error) {
	switch ResolveProvider(cfg.Provider, cfg.SMTP.Host) {
	case Azure:
		provider, err := NewAzure(cfg.SMTP)
		if err != nil {
			return nil, err
		}
		return provider, nil
	case SMTP:
		provider, err := NewSMTP(cfg.SMTP)
		if err != nil {
			return nil, err
		}
		return provider, nil
	default:
		return nil, fmt.Errorf("EMAIL_PROVIDER debe ser azure o smtp")
	}
}
