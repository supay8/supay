package ports

import (
	"context"

	"github.com/brandsrx/supay/internal/domain"
)

// EmailProvider acknowledges acceptance by the configured outbound service.
// It does not promise inbox delivery or retry through another provider.
type EmailProvider interface {
	Send(context.Context, domain.EmailMessage) error
}
