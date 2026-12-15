package invoiceemail

import emailprovider "github.com/brandsrx/supay/internal/adapters/email"

// Deprecated: select a provider in the application composition root. These
// aliases preserve existing internal callers while keeping transport code out
// of the invoice processor.
type SMTPConfig = emailprovider.SMTPConfig
type SMTPSender = emailprovider.SMTPProvider

func NewSMTPSender(cfg SMTPConfig) (*SMTPSender, error) {
	return emailprovider.NewSMTP(cfg)
}
