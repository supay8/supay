package invoiceemail

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
)

type deliveryRepository struct {
	ports.InvoiceEmailNotificationRepository
	sent, failed, alreadySent bool
}

func (r *deliveryRepository) ClaimDelivery(context.Context, string, time.Time, time.Duration) (*domain.InvoiceEmailNotification, bool, error) {
	status := domain.InvoiceEmailEnqueued
	if r.alreadySent {
		status = domain.InvoiceEmailSent
	}
	return &domain.InvoiceEmailNotification{ID: "notification", TenantID: "tenant", InvoiceID: "invoice", Recipient: "client@example.com", Status: status}, !r.alreadySent, nil
}
func (r *deliveryRepository) MarkSent(context.Context, string, time.Time) error {
	r.sent = true
	return nil
}
func (r *deliveryRepository) MarkDeliveryFailed(context.Context, string, string, time.Time) error {
	r.failed = true
	return nil
}

type deliveryInvoices struct{ ports.InvoiceRepository }

func (deliveryInvoices) GetByID(tenant, id string) (*domain.Invoice, error) {
	if tenant != "tenant" || id != "invoice" {
		return nil, errors.New("wrong tenant")
	}
	return &domain.Invoice{ID: id, CompanyId: tenant, InvoiceNumber: 42, Status: domain.InvoiceAccepted, Company: domain.Company{BusinessName: "Supay Test"}}, nil
}

type deliveryFiles struct{}

func (deliveryFiles) ReadAll(context.Context, string, string, string) ([]byte, *domain.InvoiceFile, error) {
	return []byte("<factura/>"), nil, nil
}

type deliveryPDF struct{}

func (deliveryPDF) GenerateInvoicePDFWithContext(context.Context, string) ([]byte, error) {
	return []byte("%PDF-test"), nil
}

type deliveryProvider struct {
	called  int
	message domain.EmailMessage
	err     error
}

func (p *deliveryProvider) Send(_ context.Context, m domain.EmailMessage) error {
	p.called++
	p.message = m
	return p.err
}

func TestProcessorPreservesQueueSemanticsAcrossProviders(t *testing.T) {
	for _, fail := range []bool{false, true} {
		repo := &deliveryRepository{}
		provider := &deliveryProvider{}
		if fail {
			provider.err = errors.New("provider unavailable")
		}
		processor := NewProcessor(repo, deliveryInvoices{}, deliveryFiles{}, deliveryPDF{}, provider, time.Minute)
		err := processor.Process(context.Background(), "notification")
		if fail {
			if err == nil || !repo.failed || repo.sent {
				t.Fatal("provider failure was not retained for retry")
			}
		} else if err != nil || !repo.sent || repo.failed {
			t.Fatalf("successful send not marked SENT: %v", err)
		}
		if provider.called != 1 || provider.message.To != "client@example.com" || len(provider.message.Attachments) != 2 {
			t.Fatal("provider-neutral message lost invoice data")
		}
	}
	repo := &deliveryRepository{alreadySent: true}
	newProvider := &deliveryProvider{}
	processor := NewProcessor(repo, deliveryInvoices{}, deliveryFiles{}, deliveryPDF{}, newProvider, time.Minute)
	if err := processor.Process(context.Background(), "notification"); err != nil {
		t.Fatal(err)
	}
	if newProvider.called != 0 {
		t.Fatal("changing provider resent an already completed notification")
	}
}
