package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/brandsrx/supay/internal/adapters/siat/batch"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/storage"
	"github.com/brandsrx/supay/internal/usecase"
	"gorm.io/gorm"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type recoveryFiscal struct {
	verifyCalls, failVerifyAfter int
	registerErr                  error
	ports.FiscalService
	ports.FiscalBatchPreparer
	lookupResult                                    *ports.FiscalEventResult
	verifyCode                                      int
	verifyErr                                       error
	packageErr                                      error
	registrations, offlineCalls, sends, validations int
	event                                           ports.FiscalEvent
	offline                                         ports.FiscalDocument
}

func (s *recoveryFiscal) Synchronize(context.Context, ports.FiscalSyncRequest, ports.FiscalSyncOperation) (ports.FiscalSyncResult, error) {
	return ports.FiscalSyncResult{Transaccion: true}, nil
}
func (s *recoveryFiscal) RequestCUFD(context.Context, ports.CredentialRequest) (ports.CufdResult, error) {
	return ports.CufdResult{Transaccion: true, Codigo: "CUFD-RECOVERED", CodigoControl: "CTRL-NEW", FechaVigencia: time.Now().Add(24 * time.Hour)}, nil
}
func (s *recoveryFiscal) VerifyStatus(context.Context, ports.FiscalDocumentQuery) (ports.FiscalDocumentResult, error) {
	s.verifyCalls++
	if s.failVerifyAfter > 0 && s.verifyCalls >= s.failVerifyAfter {
		return ports.FiscalDocumentResult{}, context.DeadlineExceeded
	}
	return ports.FiscalDocumentResult{Transaccion: s.verifyCode == 908, CodigoEstado: s.verifyCode}, s.verifyErr
}
func (s *recoveryFiscal) PrepareOffline(_ context.Context, doc ports.FiscalDocument) (ports.FiscalResult, error) {
	s.offlineCalls++
	s.offline = doc
	xml := "<signed-offline>fiscal snapshot</signed-offline>"
	packed, _ := (batch.Packer{}).PackDocument([]byte(xml))
	return ports.FiscalResult{Cuf: "CUF-OFFLINE", Xml: xml, Archivo: packed.Archive, XmlHash: packed.Hash}, nil
}
func (s *recoveryFiscal) FindSignificantEvent(context.Context, ports.FiscalEvent) (*ports.FiscalEventResult, error) {
	return s.lookupResult, nil
}
func (s *recoveryFiscal) RegisterSignificantEvent(_ context.Context, e ports.FiscalEvent) (ports.FiscalEventResult, error) {
	s.registrations++
	s.event = e
	if s.registerErr != nil {
		s.lookupResult = &ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "12345"}
		return ports.FiscalEventResult{}, s.registerErr
	}
	return ports.FiscalEventResult{Transaccion: true, CodigoRecepcion: "12345"}, nil
}
func (s *recoveryFiscal) PreparePackage(_ context.Context, p ports.FiscalPackage) (ports.FiscalPackage, error) {
	for i := range p.Facturas {
		packed, _ := (batch.Packer{}).PackDocument([]byte(p.Facturas[i].XML))
		p.Facturas[i].Archivo = packed.Archive
		p.Facturas[i].HashArchivo = packed.Hash
	}
	p.HashArchivo = strings.Repeat("a", 64)
	return p, nil
}
func (s *recoveryFiscal) SendPackage(context.Context, ports.FiscalPackage) (ports.FiscalPackageResult, error) {
	s.sends++
	return ports.FiscalPackageResult{Transaccion: true, CodigoEstado: 901, CodigoRecepcion: "56789"}, s.packageErr
}
func (s *recoveryFiscal) ValidatePackage(context.Context, ports.FiscalPackage, string) (ports.FiscalPackageResult, error) {
	s.validations++
	return ports.FiscalPackageResult{Transaccion: true, CodigoEstado: 908}, nil
}

func seedUncertainRecovery(t *testing.T, db *gorm.DB, svc *recoveryFiscal) (*usecase.ContingencyRecoveryService, *domain.Invoice, *usecase.InvoiceFileService, *PostgresContingencyRecoveryRepository) {
	t.Helper()
	f := seedFixture(t, db)
	posRepo := NewPostgresPointOfSaleRepository(db)
	pos, err := posRepo.GetByID(f.posID)
	if err != nil {
		t.Fatal(err)
	}
	cuis := "CUIS-TEST"
	pos.Cuis = &cuis
	expires := time.Now().Add(365 * 24 * time.Hour)
	pos.CuisExpiresAt = &expires
	if err := posRepo.Update(pos); err != nil {
		t.Fatal(err)
	}
	invoices := NewPostgresInvoiceRepository(db)
	inv := nuevaFacturaPendiente(f)
	inv.Modalidad = 1
	inv.CodigoDocumentoSector = 1
	inv.CodigoTipoFactura = 1
	if err := invoices.Create(inv); err != nil {
		t.Fatal(err)
	}
	if _, err := invoices.ClaimForEmission(inv.CompanyId, inv.ID); err != nil {
		t.Fatal(err)
	}
	inv, err = invoices.GetByID(inv.CompanyId, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	original := "CUF-ORIGINAL"
	xml := "<signed-online>immutable original</signed-online>"
	packed, _ := (batch.Packer{}).PackDocument([]byte(xml))
	inv.Cuf = &original
	inv.Archivo = packed.Archive
	inv.HashArchivo = packed.Hash
	doc := ports.FiscalDocument{Nit: inv.Company.Nit, CodigoAmbiente: 2, Modalidad: 1, NumeroFactura: int64(inv.InvoiceNumber), Cufd: inv.CufdRecord.Cufd, FechaEmision: inv.IssueDate, MontoTotal: inv.Total, Leyenda: "LEYENDA ORIGINAL"}
	inv.FiscalRequest, _ = json.Marshal(doc)
	files := usecase.NewInvoiceFileService(storage.NewMemoryObjectStorage(), NewPostgresInvoiceFileRepository(db), time.Minute)
	file, err := files.Save(context.Background(), inv.CompanyId, inv.ID, original, "xml", strings.NewReader(xml), int64(len(xml)))
	if err != nil {
		t.Fatal(err)
	}
	inv.XmlHash = &file.SHA256
	if err := invoices.(ports.EmissionPreparationStore).StorePreparedEmission(context.Background(), inv); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("ALTER TABLE invoices DISABLE TRIGGER trg_set_updated_at").Error; err != nil {
		t.Fatal(err)
	}
	err = db.Exec("UPDATE invoices SET updated_at=? WHERE id=?", time.Now().Add(-3*time.Minute), inv.ID).Error
	_ = db.Exec("ALTER TABLE invoices ENABLE TRIGGER trg_set_updated_at").Error
	if err != nil {
		t.Fatal(err)
	}
	companies := NewPostgresCompanyRepository(db)
	cufds := NewPostgresCufdRepository(db)
	events := NewPostgresContingencyEventRepository(db)
	packages := NewPostgresSentPackageRepository(db)
	credentials := usecase.NewCredentialService(posRepo, cufds, svc, 1)
	uc := usecase.NewInvoiceUsecase(invoices, nil, companies, posRepo, nil, cufds, svc, 1, nil, nil, nil, credentials, nil, false, nil)
	uc.SetContingencyRepository(events)
	uc.SetFileService(files)
	siat := usecase.NewSiatUsecase(companies, posRepo, cufds, nil, nil, events, packages, svc, 1, nil, nil, nil, nil, nil, invoices, nil)
	siat.SetFileService(files)
	repo := NewPostgresContingencyRecoveryRepository(db)
	return usecase.NewContingencyRecoveryService(repo, uc, siat, credentials), inv, files, repo
}
func TestContingencyRecoveryAcceptedResponseWasLost(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyCode: 908}
	runner, inv, files, _ := seedUncertainRecovery(t, db, svc)
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := NewPostgresInvoiceRepository(db).GetByID(inv.CompanyId, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.InvoiceAccepted || *got.Cuf != "CUF-ORIGINAL" || svc.offlineCalls != 0 || svc.sends != 0 {
		t.Fatalf("status=%s cuf=%s offline=%d sends=%d", got.Status, *got.Cuf, svc.offlineCalls, svc.sends)
	}
	data, _, err := files.ReadAll(context.Background(), inv.CompanyId, inv.ID, "xml")
	if err != nil || string(data) != "<signed-online>immutable original</signed-online>" {
		t.Fatal("original document changed", err)
	}
}
func TestContingencyRecoveryNotRegisteredArchivesAndRegularizes(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyCode: 924}
	runner, inv, files, _ := seedUncertainRecovery(t, db, svc)
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := NewPostgresInvoiceRepository(db).GetByID(inv.CompanyId, inv.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.InvoiceAccepted || *got.Cuf != "CUF-OFFLINE" || svc.offlineCalls != 1 || svc.sends != 1 || svc.validations != 1 {
		t.Fatalf("status=%s cuf=%s offline=%d sends=%d validations=%d", got.Status, *got.Cuf, svc.offlineCalls, svc.sends, svc.validations)
	}
	if svc.event.CufdEvento != "CUFD-TEST" || svc.event.Cufd != "CUFD-RECOVERED" || svc.event.CodigoMotivoEvento != 2 {
		t.Fatalf("wrong event: %+v", svc.event)
	}
	if svc.offline.Leyenda != "LEYENDA ORIGINAL" {
		t.Fatal("original fiscal request changed")
	}
	var key string
	if err := db.Raw("SELECT storage_ref FROM invoice_documents WHERE invoice_id=? AND document_type='ONLINE_ATTEMPT'", inv.ID).Scan(&key).Error; err != nil || key == "" {
		t.Fatal("original not archived", err)
	}
	data, _, err := files.ReadAll(context.Background(), inv.CompanyId, inv.ID, "xml")
	if err != nil || !strings.Contains(string(data), "signed-offline") {
		t.Fatal("offline not current", err)
	}
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if svc.sends != 1 || svc.registrations != 1 {
		t.Fatal("recovery duplicated fiscal operations")
	}
}
func TestContingencyRecoveryTimeoutDoesNotReplaceDocument(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyErr: context.DeadlineExceeded}
	runner, inv, _, repo := seedUncertainRecovery(t, db, svc)
	if err := runner.RunOnce(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
	got, _ := NewPostgresInvoiceRepository(db).GetByID(inv.CompanyId, inv.ID)
	if got.Status != domain.InvoiceSending || *got.Cuf != "CUF-ORIGINAL" || svc.offlineCalls != 0 {
		t.Fatal("unknown result mutated invoice")
	}
	targets, err := repo.ListTargets(context.Background(), time.Now(), 100)
	if err != nil || len(targets) != 0 {
		t.Fatal("backoff not persisted", targets, err)
	}
	if n, err := NewPostgresInvoiceRepository(db).ReleaseStaleSending(time.Nanosecond); err != nil || n != 0 {
		t.Fatal("reaper released uncertain invoice", n, err)
	}
}

func TestContingencyRecoveryLostEventRegistrationResponse(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyCode: 924, registerErr: context.DeadlineExceeded}
	runner, _, _, _ := seedUncertainRecovery(t, db, svc)
	if err := runner.RunOnce(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
	svc.registerErr = nil
	if err := db.Exec("UPDATE siat_recovery_tasks SET next_attempt_at=now()").Error; err != nil {
		t.Fatal(err)
	}
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if svc.registrations != 1 || svc.sends != 1 {
		t.Fatalf("registrations=%d sends=%d", svc.registrations, svc.sends)
	}
}
func TestContingencyRecoveryLostPackageReceiptDoesNotResend(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyCode: 924, packageErr: context.DeadlineExceeded}
	runner, inv, _, _ := seedUncertainRecovery(t, db, svc)
	if err := runner.RunOnce(context.Background()); err == nil {
		t.Fatal("lost receipt should remain unresolved")
	}
	svc.packageErr = nil
	svc.verifyCode = 908
	if err := db.Exec("UPDATE siat_recovery_tasks SET next_attempt_at=now()").Error; err != nil {
		t.Fatal(err)
	}
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, _ := NewPostgresInvoiceRepository(db).GetByID(inv.CompanyId, inv.ID)
	if svc.sends != 1 || got.Status != domain.InvoiceAccepted {
		t.Fatalf("sends=%d status=%s", svc.sends, got.Status)
	}
}
func TestContingencyRecoveryLeasesAndTenantIsolation(t *testing.T) {
	db := newTestDB(t)
	a, b := seedFixture(t, db), seedFixture(t, db)
	repo := NewPostgresContingencyRecoveryRepository(db)
	target := ports.RecoveryTarget{CompanyID: a.companyID, PointOfSaleID: a.posID}
	now := time.Now()
	var wg sync.WaitGroup
	var winners atomic.Int32
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			claimed, _, err := repo.Claim(context.Background(), target, fmt.Sprint(i), now, time.Minute)
			if err != nil {
				t.Error(err)
			}
			if claimed {
				winners.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatalf("lease winners=%d", winners.Load())
	}
	if claimed, _, err := repo.Claim(context.Background(), ports.RecoveryTarget{CompanyID: b.companyID, PointOfSaleID: a.posID}, "wrong-tenant", now, time.Minute); err == nil || claimed {
		t.Fatal("cross-tenant lease succeeded")
	}
	if claimed, _, err := repo.Claim(context.Background(), target, "restart", now.Add(2*time.Minute), time.Minute); err != nil || !claimed {
		t.Fatal("expired lease not recovered", err)
	}
	if err := repo.Finish(context.Background(), target, "obsolete-owner", now.Add(time.Hour), "wrong"); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := db.Raw("SELECT owner FROM siat_recovery_tasks WHERE tenant_id=?", target.CompanyID).Scan(&owner).Error; err != nil || owner != "restart" {
		t.Fatal("obsolete owner changed lease", owner, err)
	}
}
func TestContingencyEventClosePreventsLateOfflineClaim(t *testing.T) {
	db := newTestDB(t)
	f := seedFixture(t, db)
	inv := nuevaFacturaPendiente(f)
	invoices := NewPostgresInvoiceRepository(db)
	if err := invoices.Create(inv); err != nil {
		t.Fatal(err)
	}
	events := NewPostgresContingencyEventRepository(db)
	e := &domain.ContingencyEvent{PointOfSaleID: f.posID, CufdID: &f.cufd.ID, Reason: "FALLA_SERVIDOR_SIN", StartDate: time.Now().Add(-time.Minute)}
	if err := events.Create(e); err != nil {
		t.Fatal(err)
	}
	repo := NewPostgresContingencyRecoveryRepository(db)
	if closed, err := repo.CloseEvent(context.Background(), e, time.Now()); err != nil || !closed {
		t.Fatal("could not close event", err)
	}
	if claimed, err := invoices.(ports.ContingencyClaimStore).ClaimContingencyEmission(context.Background(), inv, e.ID); err == nil || claimed {
		t.Fatal("invoice joined a closed event")
	}
}

func TestContingencyRecoveryDoesNotCloseWhileInvoicingIsDown(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyCode: 924, failVerifyAfter: 2}
	runner, inv, _, _ := seedUncertainRecovery(t, db, svc)
	if err := runner.RunOnce(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
	got, _ := NewPostgresInvoiceRepository(db).GetByID(inv.CompanyId, inv.ID)
	e, err := NewPostgresContingencyEventRepository(db).GetLatestByPointOfSale(inv.PointOfSaleId)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.InvoiceOffline || e.EndDate != nil || svc.registrations != 0 || svc.sends != 0 {
		t.Fatalf("status=%s end=%v registrations=%d sends=%d", got.Status, e.EndDate, svc.registrations, svc.sends)
	}
}

func TestContingencyRecoveryUsesEventCUFDAfterRotation(t *testing.T) {
	db := newTestDB(t)
	svc := &recoveryFiscal{verifyCode: 924}
	runner, inv, _, _ := seedUncertainRecovery(t, db, svc)
	historical := inv.CufdRecord
	event := &domain.ContingencyEvent{PointOfSaleID: inv.PointOfSaleId, CufdID: &historical.ID, Reason: "FALLA_SERVIDOR_SIN", StartDate: inv.IssueDate.Add(-30 * time.Second)}
	if err := NewPostgresContingencyEventRepository(db).Create(event); err != nil {
		t.Fatal(err)
	}
	rotated := &domain.Cufd{PointOfSaleID: inv.PointOfSaleId, Cufd: "CUFD-ROTATED", ControlCode: "ROTATED-CONTROL", ValidFrom: inv.IssueDate.Add(-time.Second), ValidTo: time.Now().Add(24 * time.Hour), Active: true}
	if err := NewPostgresCufdRepository(db).Create(rotated); err != nil {
		t.Fatal(err)
	}
	var request ports.FiscalDocument
	if err := json.Unmarshal(inv.FiscalRequest, &request); err != nil {
		t.Fatal(err)
	}
	request.Cufd = rotated.Cufd
	snapshot, _ := json.Marshal(request)
	if err := db.Exec("ALTER TABLE invoices DISABLE TRIGGER trg_set_updated_at").Error; err != nil {
		t.Fatal(err)
	}
	err := db.Exec("UPDATE invoices SET cufd_id=?, fiscal_request=?, contingency_event_id=? WHERE id=?", rotated.ID, string(snapshot), event.ID, inv.ID).Error
	_ = db.Exec("ALTER TABLE invoices ENABLE TRIGGER trg_set_updated_at").Error
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, _ := NewPostgresInvoiceRepository(db).GetByID(inv.CompanyId, inv.ID)
	if got.Status != domain.InvoiceAccepted || got.CufdId != historical.ID || svc.offline.Cufd != historical.Cufd || svc.event.CufdEvento != historical.Cufd {
		t.Fatalf("historical CUFD lost: status=%s cufd=%s offline=%s event=%s", got.Status, got.CufdId, svc.offline.Cufd, svc.event.CufdEvento)
	}
}
func TestContingencyClaimAndClosureRace(t *testing.T) {
	db := newTestDB(t)
	for i := 0; i < 10; i++ {
		f := seedFixture(t, db)
		invoices := NewPostgresInvoiceRepository(db)
		inv := nuevaFacturaPendiente(f)
		if err := invoices.Create(inv); err != nil {
			t.Fatal(err)
		}
		event := &domain.ContingencyEvent{PointOfSaleID: f.posID, CufdID: &f.cufd.ID, Reason: "FALLA_SERVIDOR_SIN", StartDate: time.Now().Add(-time.Minute)}
		if err := NewPostgresContingencyEventRepository(db).Create(event); err != nil {
			t.Fatal(err)
		}
		repo := NewPostgresContingencyRecoveryRepository(db)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var claimed, closed bool
		var claimErr, closeErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			claimed, claimErr = invoices.(ports.ContingencyClaimStore).ClaimContingencyEmission(context.Background(), inv, event.ID)
		}()
		go func() {
			defer wg.Done()
			<-start
			closed, closeErr = repo.CloseEvent(context.Background(), event, time.Now())
		}()
		close(start)
		wg.Wait()
		if closeErr != nil || claimed && claimErr != nil || claimed && closed {
			t.Fatalf("claim=%v close=%v claimErr=%v closeErr=%v", claimed, closed, claimErr, closeErr)
		}
		if !claimed && !closed {
			t.Fatalf("neither operation progressed: %v %v", claimErr, closeErr)
		}
	}
}
