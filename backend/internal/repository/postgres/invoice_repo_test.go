package postgres

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/testutil"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Los tests de integración requieren una base PostgreSQL dedicada definida en
// TEST_DATABASE_URL (p.ej. postgresql://postgres:pass@localhost:5432/supay_test).
// Sin esa variable, los tests se omiten (t.Skip).
func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no está definida; omitiendo tests de integración de repositorio")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("conexión a BD de pruebas: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("pool de BD de pruebas: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	testutil.LockPostgres(t, sqlDB)
	if err := database.MigrateDB(db); err != nil {
		t.Fatalf("migraciones: %v", err)
	}

	if err := db.Exec(`TRUNCATE TABLE
		outbox, invoice_items, invoice_events, invoices, sent_packages, contingency_events,
		cufd_history, cuis_history, catalog_items, catalog_versions,
		catalog_sync_states, sin_products,
		certificates, api_keys, points_of_sale, branches, customers,
		tenant_configs, tenants CASCADE`).Error; err != nil {
		t.Fatalf("limpieza de base de pruebas: %v", err)
	}
	return db
}

type repoFixture struct {
	companyID string
	posID     string
	customer  *domain.Customer
	cufd      *domain.Cufd
}

func seedFixture(t *testing.T, db *gorm.DB) repoFixture {
	t.Helper()
	email := "cliente@example.com"
	company := &domain.Company{
		Nit:          fmt.Sprintf("%d", time.Now().UnixNano()%10000000000),
		BusinessName: "Empresa Test",
		Ambiente:     domain.EnvironmentPiloto,
	}
	if company.Nit == "" {
		t.Fatal("nit vacío")
	}
	companyRepo := NewPostgresCompanyRepository(db)
	if err := companyRepo.Create(company); err != nil {
		t.Fatalf("seed company: %v", err)
	}

	pos := &domain.PointOfSale{
		CompanyId:        company.ID,
		CodigoSucursal:   0,
		CodigoPuntoVenta: 0,
		Description:      "PV test",
		IsActive:         true,
	}
	posRepo := NewPostgresPointOfSaleRepository(db)
	if err := posRepo.Create(pos); err != nil {
		t.Fatalf("seed pos: %v", err)
	}

	customer := &domain.Customer{
		CompanyId:      company.ID,
		DocumentType:   string(models.DocNIT),
		DocumentNumber: "123456789",
		Name:           "Cliente Test",
		Email:          &email,
		CodigoCliente:  "123456789",
	}
	customerRepo := NewPostgresCustomerRepository(db)
	if err := customerRepo.Create(customer); err != nil {
		t.Fatalf("seed customer: %v", err)
	}

	cufdModel := &models.Cufd{
		TenantId:      company.ID,
		PointOfSaleId: pos.ID,
		Cufd:          "CUFD-TEST",
		Direccion:     "Calle 1",
		CodigoControl: "CTRL-01",
		ValidFrom:     time.Now().Add(-time.Hour),
		ValidTo:       time.Now().Add(24 * time.Hour),
		Active:        true,
	}
	if err := db.Create(cufdModel).Error; err != nil {
		t.Fatalf("seed cufd: %v", err)
	}

	return repoFixture{companyID: company.ID, posID: pos.ID, customer: customer, cufd: toDomainCufd(cufdModel)}
}

func nuevaFacturaPendiente(f repoFixture) *domain.Invoice {
	return &domain.Invoice{
		CompanyId:     f.companyID,
		CustomerId:    f.customer.ID,
		PointOfSaleId: f.posID,
		CufdId:        f.cufd.ID,
		EmissionType:  "EN_LINEA",
		IssueDate:     time.Now(),
		Subtotal:      100,
		Total:         116,
		Status:        domain.InvoicePending,
		Customer:      *f.customer,
		Items: []domain.InvoiceItem{
			{Code: "ITEM-1", Description: "Item 1", CodigoActividad: stringPtr("101010"), CodigoProductoSin: stringPtr("5113100"), UnitCode: testIntPtr(58), Quantity: 1, UnitPrice: 100, Subtotal: 100},
		},
	}
}

func stringPtr(value string) *string { return &value }
func testIntPtr(value int) *int      { return &value }

func TestCreateAsignaCorrelativosPorPuntoDeVenta(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	for i := 1; i <= 3; i++ {
		inv := nuevaFacturaPendiente(f)
		if err := repo.Create(inv); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
		if inv.InvoiceNumber != i {
			t.Errorf("correlativo esperado %d, got %d", i, inv.InvoiceNumber)
		}
	}
}

func TestInvoiceTenantIsolation(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	tenantA := seedFixture(t, db)
	tenantB := seedFixture(t, db)

	invoiceA := nuevaFacturaPendiente(tenantA)
	invoiceB := nuevaFacturaPendiente(tenantB)
	for _, inv := range []*domain.Invoice{invoiceA, invoiceB} {
		if err := repo.Create(inv); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	list, total, err := repo.ListFiltered(domain.InvoiceListFilter{
		TenantID: tenantA.companyID, PointOfSaleID: tenantA.posID, Limit: 20,
	})
	if err != nil || total != 1 || len(list) != 1 || list[0].CompanyId != tenantA.companyID {
		t.Fatalf("list tenant A: total=%d len=%d err=%v", total, len(list), err)
	}

	list, total, err = repo.ListFiltered(domain.InvoiceListFilter{
		TenantID: tenantA.companyID, PointOfSaleID: tenantB.posID, Limit: 20,
	})
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("tenant A no debe listar POS de B: total=%d len=%d err=%v", total, len(list), err)
	}

	if _, _, err := repo.ListFiltered(domain.InvoiceListFilter{PointOfSaleID: tenantA.posID}); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("filtro sin tenant: err=%v", err)
	}
	if _, err := repo.ListByPointOfSale("", tenantA.posID); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("listado por POS sin tenant: err=%v", err)
	}

	if _, err := repo.GetByID(tenantA.companyID, invoiceB.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("tenant A no debe leer factura de B: err=%v", err)
	}
	byIDs, err := repo.GetByIDs(tenantA.companyID, []string{invoiceA.ID, invoiceB.ID})
	if err != nil || len(byIDs) != 1 || byIDs[0].ID != invoiceA.ID {
		t.Fatalf("GetByIDs debe aislar tenant A: len=%d err=%v", len(byIDs), err)
	}
	if claimed, err := repo.ClaimForEmission(tenantA.companyID, invoiceB.ID); !errors.Is(err, gorm.ErrRecordNotFound) || claimed {
		t.Fatalf("tenant A no debe reclamar factura de B: claimed=%v err=%v", claimed, err)
	}
	if transitioned, err := repo.TransitionStatus(tenantA.companyID, invoiceB.ID, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, nil, nil); !errors.Is(err, gorm.ErrRecordNotFound) || transitioned {
		t.Fatalf("tenant A no debe transicionar factura de B: transitioned=%v err=%v", transitioned, err)
	}
	foreignUpdate := *invoiceB
	foreignUpdate.CompanyId = tenantA.companyID
	foreignUpdate.Cuf = ptrString("CUF-MALICIOSO")
	if err := repo.Update(&foreignUpdate); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("tenant A no debe actualizar factura de B: err=%v", err)
	}
	unchangedB, err := repo.GetByID(tenantB.companyID, invoiceB.ID)
	if err != nil || unchangedB == nil || unchangedB.Status != domain.InvoicePending {
		var status domain.InvoiceStatus
		if unchangedB != nil {
			status = unchangedB.Status
		}
		t.Fatalf("factura de B fue alterada: status=%v err=%v", status, err)
	}

	if _, err := repo.GetByID("", invoiceA.ID); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("GetByID sin tenant: err=%v", err)
	}
	if _, err := repo.GetByIDs("", []string{invoiceA.ID}); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("GetByIDs sin tenant: err=%v", err)
	}
	if _, err := repo.ClaimForEmission("", invoiceA.ID); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("ClaimForEmission sin tenant: err=%v", err)
	}
	if _, err := repo.TransitionStatus("", invoiceA.ID, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, nil, nil); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("TransitionStatus sin tenant: err=%v", err)
	}
	withoutTenant := *invoiceA
	withoutTenant.CompanyId = ""
	if err := repo.Update(&withoutTenant); !errors.Is(err, domain.ErrMissingCompanyID) {
		t.Fatalf("Update sin tenant: err=%v", err)
	}
}

func TestClaimForEmissionEsAtomica(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	inv := nuevaFacturaPendiente(f)
	if err := repo.Create(inv); err != nil {
		t.Fatalf("create: %v", err)
	}

	claimed, err := repo.ClaimForEmission(f.companyID, inv.ID)
	if err != nil || !claimed {
		t.Fatalf("primer claim debe ser true, got claimed=%v err=%v", claimed, err)
	}
	claimed, err = repo.ClaimForEmission(f.companyID, inv.ID)
	if err != nil || claimed {
		t.Fatalf("segundo claim debe ser false, got claimed=%v err=%v", claimed, err)
	}
}

func TestAcceptedTransitionQueuesInvoiceEmailInSameTransaction(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)
	if err := db.Model(&models.TenantConfig{}).Where("tenant_id = ?", f.companyID).
		Update("settings", datatypes.JSON([]byte(`{"invoice_email":{"enabled":true}}`))).Error; err != nil {
		t.Fatalf("enable invoice email: %v", err)
	}

	inv := nuevaFacturaPendiente(f)
	if err := repo.Create(inv); err != nil {
		t.Fatalf("create: %v", err)
	}
	if claimed, err := repo.ClaimForEmission(f.companyID, inv.ID); err != nil || !claimed {
		t.Fatalf("claim: claimed=%v err=%v", claimed, err)
	}
	accepted, err := repo.TransitionStatus(
		f.companyID,
		inv.ID,
		domain.InvoiceSending,
		domain.InvoiceAccepted,
		domain.TransitionSIATAccepted,
		nil,
		nil,
	)
	if err != nil || !accepted {
		t.Fatalf("accept: accepted=%v err=%v", accepted, err)
	}

	var notification invoiceEmailNotificationRow
	if err := db.Where("invoice_id = ?", inv.ID).First(&notification).Error; err != nil {
		t.Fatalf("notification: %v", err)
	}
	if notification.TenantID != f.companyID || notification.Recipient != *f.customer.Email || notification.Status != domain.InvoiceEmailPending {
		t.Fatalf("notificación inesperada: tenant=%q recipient=%q status=%q", notification.TenantID, notification.Recipient, notification.Status)
	}
}

func TestAcceptedTransitionDoesNotQueueInvoiceEmailWhenTenantDisabled(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	inv := nuevaFacturaPendiente(f)
	if err := repo.Create(inv); err != nil {
		t.Fatalf("create: %v", err)
	}
	if claimed, err := repo.ClaimForEmission(f.companyID, inv.ID); err != nil || !claimed {
		t.Fatalf("claim: claimed=%v err=%v", claimed, err)
	}
	if accepted, err := repo.TransitionStatus(f.companyID, inv.ID, domain.InvoiceSending, domain.InvoiceAccepted, domain.TransitionSIATAccepted, nil, nil); err != nil || !accepted {
		t.Fatalf("accept: accepted=%v err=%v", accepted, err)
	}

	var count int64
	if err := db.Model(&invoiceEmailNotificationRow{}).Where("invoice_id = ?", inv.ID).Count(&count).Error; err != nil {
		t.Fatalf("count notification: %v", err)
	}
	if count != 0 {
		t.Fatalf("empresa deshabilitada creó %d notificaciones", count)
	}
}

func TestAcceptedTransitionDoesNotQueueInvoiceEmailWithoutRecipient(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)
	if err := db.Model(&models.TenantConfig{}).Where("tenant_id = ?", f.companyID).
		Update("settings", datatypes.JSON([]byte(`{"invoice_email":{"enabled":true}}`))).Error; err != nil {
		t.Fatalf("enable invoice email: %v", err)
	}

	inv := nuevaFacturaPendiente(f)
	inv.Customer.Email = nil
	if err := repo.Create(inv); err != nil {
		t.Fatalf("create: %v", err)
	}
	if claimed, err := repo.ClaimForEmission(f.companyID, inv.ID); err != nil || !claimed {
		t.Fatalf("claim: claimed=%v err=%v", claimed, err)
	}
	if accepted, err := repo.TransitionStatus(f.companyID, inv.ID, domain.InvoiceSending, domain.InvoiceAccepted, domain.TransitionSIATAccepted, nil, nil); err != nil || !accepted {
		t.Fatalf("accept: accepted=%v err=%v", accepted, err)
	}

	var count int64
	if err := db.Model(&invoiceEmailNotificationRow{}).Where("invoice_id = ?", inv.ID).Count(&count).Error; err != nil {
		t.Fatalf("count notification: %v", err)
	}
	if count != 0 {
		t.Fatalf("factura sin email creó %d notificaciones", count)
	}
}

func TestReleaseStaleSendingSoloLiberaAntiguas(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	vieja := nuevaFacturaPendiente(f)
	reciente := nuevaFacturaPendiente(f)
	for _, inv := range []*domain.Invoice{vieja, reciente} {
		if err := repo.Create(inv); err != nil {
			t.Fatalf("create: %v", err)
		}
		if _, err := repo.ClaimForEmission(f.companyID, inv.ID); err != nil {
			t.Fatalf("claim: %v", err)
		}
	}
	// Envejecer solo una: updated_at fuera de la ventana.
	// Disable only the timestamp trigger in this isolated test transaction.
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("ALTER TABLE invoices DISABLE TRIGGER trg_set_updated_at").Error; err != nil {
			return err
		}
		if err := tx.Exec("UPDATE invoices SET updated_at = now() - interval '1 hour' WHERE id = ?", vieja.ID).Error; err != nil {
			return err
		}
		return tx.Exec("ALTER TABLE invoices ENABLE TRIGGER trg_set_updated_at").Error
	}); err != nil {
		t.Fatalf("envejecer: %v", err)
	}

	released, err := repo.ReleaseStaleSending(10 * time.Minute)
	if err != nil {
		t.Fatalf("release: %v", err)
	}
	if released != 1 {
		t.Fatalf("esperaba liberar exactamente 1 factura, got %d", released)
	}

	gotVieja, _ := repo.GetByID(f.companyID, vieja.ID)
	if gotVieja.Status != domain.InvoicePending {
		t.Errorf("la factura antigua debe volver a PENDING, got %s", gotVieja.Status)
	}
	gotReciente, _ := repo.GetByID(f.companyID, reciente.ID)
	if gotReciente.Status != domain.InvoiceSending {
		t.Errorf("la factura reciente debe seguir SENDING, got %s", gotReciente.Status)
	}
}

func TestClaimStatusTransicionCondicional(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	inv := nuevaFacturaPendiente(f)
	inv.Status = domain.InvoiceAccepted
	if err := repo.Create(inv); err != nil {
		t.Fatalf("create: %v", err)
	}

	cancelledAt := time.Now()
	cancellationFields := map[string]any{"motivo_anulacion": 1, "fecha_anulacion": cancelledAt}
	ok, err := repo.TransitionStatus(f.companyID, inv.ID, domain.InvoiceAccepted, domain.InvoiceCancelled, domain.TransitionCancellation, cancellationFields, nil)
	if err != nil || !ok {
		t.Fatalf("primera transición debe ser true, got ok=%v err=%v", ok, err)
	}
	ok, err = repo.TransitionStatus(f.companyID, inv.ID, domain.InvoiceAccepted, domain.InvoiceCancelled, domain.TransitionCancellation, cancellationFields, nil)
	if err != nil || ok {
		t.Fatalf("segunda transición debe ser false, got ok=%v err=%v", ok, err)
	}

	got, _ := repo.GetByID(f.companyID, inv.ID)
	if got.Status != domain.InvoiceCancelled {
		t.Errorf("estado esperado CANCELLED, got %s", got.Status)
	}
	if got.MotivoAnulacion == nil || *got.MotivoAnulacion != 1 {
		t.Errorf("motivo_anulacion esperado 1, got %v", got.MotivoAnulacion)
	}
}

func TestUpdateEsParcialYNoPisaCamposAjenos(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	inv := nuevaFacturaPendiente(f)
	if err := repo.Create(inv); err != nil {
		t.Fatalf("create: %v", err)
	}

	// Simular una lectura obsoleta: otra escritura cambió el estado en BD.
	stale := nuevaFacturaPendiente(f)
	stale.ID = inv.ID
	stale.InvoiceNumber = inv.InvoiceNumber

	inv.Cuf = ptrString("CUF-TEST-0001")
	if err := repo.Update(inv); err != nil {
		t.Fatalf("update real: %v", err)
	}
	if claimed, err := repo.ClaimForEmission(f.companyID, inv.ID); err != nil || !claimed {
		t.Fatalf("transición concurrente: claimed=%v err=%v", claimed, err)
	}

	// El update con datos obsoletos no debe revertir el estado ni el CUF.
	if err := repo.Update(stale); !errors.Is(err, domain.ErrStatusUpdateRequiresTransition) {
		t.Fatalf("update stale debe exigir transición explícita: %v", err)
	}

	got, err := repo.GetByID(f.companyID, inv.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Total != 116 {
		t.Errorf("el total no debe verse afectado por updates parciales, got %v", got.Total)
	}
	if got.InvoiceNumber != inv.InvoiceNumber {
		t.Errorf("el correlativo no debe cambiar, got %d", got.InvoiceNumber)
	}
	if got.Status != domain.InvoiceSending {
		t.Errorf("la transición concurrente debe conservarse, got %s", got.Status)
	}
	if got.Cuf == nil || *got.Cuf != "CUF-TEST-0001" {
		t.Errorf("el CUF no debe perderse, got %v", got.Cuf)
	}
}

func TestCreateCorrelativoBajoConcurrencia(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db).(*PostgresInvoiceRepository)
	f := seedFixture(t, db)

	const n = 8
	numeros := make(chan int, n)
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			inv := nuevaFacturaPendiente(f)
			if err := repo.Create(inv); err != nil {
				errs <- err
				return
			}
			numeros <- inv.InvoiceNumber
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("create concurrente: %v", err)
	}

	vistos := map[int]bool{}
	for len(numeros) > 0 {
		n := <-numeros
		if vistos[n] {
			t.Errorf("correlativo duplicado: %d", n)
		}
		vistos[n] = true
	}
	if len(vistos) != n {
		t.Errorf("esperaba %d correlativos únicos, got %d", n, len(vistos))
	}
}

func ptrString(s string) *string { return &s }

func TestTenantWideInvoicePaginationSearchAndStatusStayIsolated(t *testing.T) {
	db := newTestDB(t)
	repo := NewPostgresInvoiceRepository(db)
	own := seedFixture(t, db)
	other := seedFixture(t, db)
	for i := 0; i < 7; i++ {
		inv := nuevaFacturaPendiente(own)
		if i < 5 {
			inv.Customer.Name = "Cliente Histórico 100%_"
		} else {
			inv.Customer.Name = "Otro receptor"
		}
		if err := repo.Create(inv); err != nil {
			t.Fatal(err)
		}
	}
	foreign := nuevaFacturaPendiente(other)
	foreign.Customer.Name = "Cliente Histórico 100%_"
	if err := repo.Create(foreign); err != nil {
		t.Fatal(err)
	}
	filter := domain.InvoiceListFilter{TenantID: own.companyID, Statuses: []domain.InvoiceStatus{domain.InvoicePending, domain.InvoiceSending}, Query: "HISTÓRICO 100%_", Limit: 2, Offset: 2}
	page, total, err := repo.ListFiltered(filter)
	if err != nil || total != 5 || len(page) != 2 {
		t.Fatalf("page=%d total=%d err=%v", len(page), total, err)
	}
	for _, inv := range page {
		if inv.CompanyId != own.companyID {
			t.Fatal("foreign tenant invoice leaked")
		}
	}
	filter.Offset = 4
	page, total, err = repo.ListFiltered(filter)
	if err != nil || total != 5 || len(page) != 1 {
		t.Fatalf("last page=%d total=%d err=%v", len(page), total, err)
	}
	filter.PointOfSaleID = other.posID
	page, total, err = repo.ListFiltered(filter)
	if err != nil || total != 0 || len(page) != 0 {
		t.Fatal("foreign POS leaked into tenant-wide query")
	}
}
