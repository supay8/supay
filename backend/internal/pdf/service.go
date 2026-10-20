package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"gorm.io/gorm"
)

// Service carga una factura con sus relaciones y genera el PDF.
// Usa un Storage pluggable: none (on-demand), local (filesystem) o r2 (Cloudflare).
type Service struct {
	db      *gorm.DB
	storage Storage
	files   FileWriter
}

type FileWriter interface {
	Save(ctx context.Context, companyID, invoiceID, cuf, kind string, reader io.Reader, size int64) (*domain.InvoiceFile, error)
}

type FileReader interface {
	Open(ctx context.Context, companyID, invoiceID, kind string) (io.ReadCloser, domain.ObjectInfo, error)
}

type PDFSnapshotWriter interface {
	SavePDFSnapshot(ctx context.Context, companyID, invoiceID, cuf string, status domain.InvoiceStatus, reader io.Reader, size int64) (*domain.InvoiceFile, error)
}

func (s *Service) SetFileWriter(writer FileWriter) { s.files = writer }

// NewService crea el servicio con storage noop (compatibilidad).
// Preferir NewServiceWithStorage para inyección explícita.
func NewService(db *gorm.DB) *Service {
	return &Service{db: db, storage: NewNoopStorage()}
}

// NewServiceWithStorage crea el servicio con el storage indicado.
func NewServiceWithStorage(db *gorm.DB, storage Storage) *Service {
	if storage == nil {
		storage = NewNoopStorage()
	}
	return &Service{db: db, storage: storage}
}

// GenerateInvoicePDF carga la factura (empresa, snapshot del receptor, punto de venta,
// CUFD e ítems) y devuelve el PDF como []byte. Implementa cache-aside:
// intenta storage.Get primero; en miss genera y hace Save best-effort.
func (s *Service) GenerateInvoicePDF(invoiceID string) ([]byte, error) {
	return s.GenerateInvoicePDFWithContext(context.Background(), invoiceID)
}

// GenerateInvoicePDFWithContext es la variante con contexto para storage.
func (s *Service) GenerateInvoicePDFWithContext(ctx context.Context, invoiceID string) ([]byte, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("pdf service: db no inicializado")
	}
	if s.storage == nil {
		s.storage = NewNoopStorage()
	}
	var inv models.Invoice
	if err := s.db.Preload("Items").Preload("PointOfSale.Branch").
		Preload("Company.Config").Preload("CufdRecord").
		First(&inv, "id = ?", invoiceID).Error; err != nil {
		return nil, fmt.Errorf("pdf: factura no encontrada: %w", err)
	}
	if inv.Status == models.StatusSending && (inv.Cuf == nil || strings.TrimSpace(*inv.Cuf) == "" || inv.Archivo == "" || inv.XmlHash == nil) {
		return nil, domain.NewConflictError("la factura todavía no tiene su XML firmado persistido para generar el PDF")
	}
	cacheID := invoiceID + "_" + string(inv.Status)
	if s.files == nil {
		if data, err := s.storage.Get(ctx, cacheID); err == nil {
			return data, nil
		} else if !errors.Is(err, ErrNotFound) {
			slog.Warn("pdf storage: get falló, regenerando on-demand", "invoice_id", invoiceID, "error", err)
		}
	}
	snapshotWriter, versioned := s.files.(PDFSnapshotWriter)
	if reader, ok := s.files.(FileReader); ok {
		body, info, err := reader.Open(ctx, inv.CompanyId, inv.ID, "pdf")
		if err == nil {
			matches := true
			if versioned && inv.Cuf != nil {
				key, keyErr := domain.InvoicePDFObjectKey(inv.CompanyId, inv.ID, *inv.Cuf, domain.InvoiceStatus(inv.Status))
				matches = keyErr == nil && key == info.Key
			}
			if matches {
				defer body.Close()
				return io.ReadAll(body)
			}
			_ = body.Close()
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}

	data := InvoicePDFData{Invoice: &inv}
	pdfBytes, err := Generate(data)
	if err != nil {
		return nil, err
	}
	// Each SIAT status has immutable PDF bytes; the current reference advances
	// atomically so an old SENDING PDF cannot replace its accepted version.
	if s.files != nil && inv.Cuf != nil && *inv.Cuf != "" {
		var err error
		var saved *domain.InvoiceFile
		if versioned {
			saved, err = snapshotWriter.SavePDFSnapshot(ctx, inv.CompanyId, inv.ID, *inv.Cuf, domain.InvoiceStatus(inv.Status), bytes.NewReader(pdfBytes), int64(len(pdfBytes)))
		} else {
			_, err = s.files.Save(ctx, inv.CompanyId, inv.ID, *inv.Cuf, "pdf", bytes.NewReader(pdfBytes), int64(len(pdfBytes)))
		}
		if err != nil {
			slog.Error("pdf file persistence failed", "invoice_id", invoiceID, "error", err)
			return nil, fmt.Errorf("pdf file persistence: %w", err)
		}
		if reader, ok := s.files.(FileReader); versioned && ok {
			// A concurrent render or a cancellation reversal may reuse an
			// existing immutable version. Return its bytes, not this render's.
			body, info, err := reader.Open(ctx, inv.CompanyId, inv.ID, "pdf")
			if err != nil {
				return nil, err
			}
			defer body.Close()
			if info.Key != saved.StorageKey {
				return nil, domain.NewConflictError("el PDF cambió durante la descarga; vuelva a consultar")
			}
			return io.ReadAll(body)
		}
	} else if s.files == nil {
		if err := s.storage.Save(ctx, cacheID, pdfBytes); err != nil {
			slog.Warn("pdf storage: save falló (on-demand sigue funcionando)", "invoice_id", invoiceID, "error", err)
		}
	}
	return pdfBytes, nil
}

// GenerateAndPersist genera y persiste sin devolver error al caller (útil para hook post-emisión).
func (s *Service) GenerateAndPersist(ctx context.Context, invoiceID string) {
	if _, err := s.GenerateInvoicePDFWithContext(ctx, invoiceID); err != nil {
		slog.Warn("pdf storage: GenerateAndPersist falló", "invoice_id", invoiceID, "error", err)
	}
}

func (s *Service) GenerateAndPersistStrict(ctx context.Context, invoiceID string) error {
	_, err := s.GenerateInvoicePDFWithContext(ctx, invoiceID)
	return err
}
