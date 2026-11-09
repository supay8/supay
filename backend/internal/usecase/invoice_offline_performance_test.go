package usecase

import (
	"io"
	"log"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/storage"
)

type invoiceReadCounter struct {
	ports.InvoiceRepository
	reads int
}

func (r *invoiceReadCounter) GetByID(tenant, id string) (*domain.Invoice, error) {
	r.reads++
	return r.InvoiceRepository.GetByID(tenant, id)
}
func (r *invoiceReadCounter) FindActiveCufdForPointOfSale(pos string, at time.Time) (*domain.Cufd, error) {
	r.reads++
	return r.InvoiceRepository.FindActiveCufdForPointOfSale(pos, at)
}

type companyReadCounter struct {
	ports.CompanyRepository
	reads int
}

func (r *companyReadCounter) GetByID(id string) (*domain.Company, error) {
	r.reads++
	return r.CompanyRepository.GetByID(id)
}

type posReadCounter struct {
	ports.PointOfSaleRepository
	reads int
}

func (r *posReadCounter) GetByID(id string) (*domain.PointOfSale, error) {
	r.reads++
	return r.PointOfSaleRepository.GetByID(id)
}

type offlineReadCounters struct {
	invoice *invoiceReadCounter
	company *companyReadCounter
	pos     *posReadCounter
}

func (c offlineReadCounters) total() int { return c.invoice.reads + c.company.reads + c.pos.reads }

func newCountedOfflineCreation() (*InvoiceUsecase, offlineReadCounters) {
	uc, base, _, _ := createTestUsecaseBuilder()
	uc.siatService = &fakeEmissionService{offlineResult: &ports.FiscalResult{Cuf: "CUF-OFFLINE", Xml: "<factura>firmada</factura>", Archivo: "archive", XmlHash: "compressed-hash"}}
	uc.SetContingencyRepository(&fakeContingencyRepo{})
	uc.SetFileService(NewInvoiceFileService(storage.NewMemoryObjectStorage(), &fakeInvoiceFileRepo{invoices: base, rows: map[string]*domain.InvoiceFile{}}, time.Minute))
	counters := offlineReadCounters{invoice: &invoiceReadCounter{InvoiceRepository: uc.invoiceRepo}, company: &companyReadCounter{CompanyRepository: uc.companyRepo}, pos: &posReadCounter{PointOfSaleRepository: uc.posRepo}}
	uc.invoiceRepo, uc.companyRepo, uc.posRepo = counters.invoice, counters.company, counters.pos
	return uc, counters
}

// This benchmark isolates local orchestration; it does not measure PostgreSQL,
// network latency, real certificate signing or SIN response times.
func BenchmarkCreateOfflineLocal(b *testing.B) {
	output := log.Writer()
	log.SetOutput(io.Discard)
	b.Cleanup(func() { log.SetOutput(output) })
	input := minimalTestInvoice()
	input.Offline = true
	reads := 0
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		uc, counters := newCountedOfflineCreation()
		if _, err := uc.CreateSimplified(invoiceContext(), input); err != nil {
			b.Fatal(err)
		}
		reads += counters.total()
	}
	b.ReportMetric(float64(reads)/float64(b.N), "repo-reads/op")
}

func TestOfflineCreationReusesResolvedFiscalContext(t *testing.T) {
	uc, reads := newCountedOfflineCreation()
	input := minimalTestInvoice()
	input.Offline = true
	inv, err := uc.CreateSimplified(invoiceContext(), input)
	if err != nil {
		t.Fatal(err)
	}
	if reads.total() != 5 || reads.invoice.reads != 1 || reads.company.reads != 2 || reads.pos.reads != 2 {
		t.Fatalf("redundant repository reads: invoice=%d company=%d pos=%d", reads.invoice.reads, reads.company.reads, reads.pos.reads)
	}
	if inv.Company.ID != inv.CompanyId || inv.PointOfSale.ID != inv.PointOfSaleId || inv.CufdRecord.ID != inv.CufdId || inv.Status != domain.InvoiceOffline {
		t.Fatalf("fiscal context missing: %+v", inv)
	}
}
