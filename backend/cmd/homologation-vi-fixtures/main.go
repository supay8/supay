// homologation-vi-fixtures prepares signed PILOTO fixtures for tests/stress_test_vi.mjs.
// It never sends a fiscal document: event registration, package submission and
// validation remain HTTP operations against the running application.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/adapters/siat"
	"github.com/brandsrx/supay/internal/config"
	"github.com/brandsrx/supay/internal/crypto"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/brandsrx/supay/internal/repository/database"
	"github.com/brandsrx/supay/internal/repository/postgres"
	"github.com/brandsrx/supay/internal/storage"
	"github.com/brandsrx/supay/internal/usecase"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type request struct {
	Action      string `json:"action"`
	BaseURL     string `json:"baseUrl"`
	AccessToken string `json:"accessToken"`
	CompanyID   string `json:"companyId"`
	PosID       string `json:"posId"`
	EventCode   string `json:"eventCode"`
	CufdID      string `json:"cufdId"`
	Count       int    `json:"count"`
	CaseID      string `json:"caseId"`
	Activity    string `json:"activity"`
	Product     int64  `json:"product"`
	Legend      string `json:"legend"`
	Cafc        string `json:"cafc,omitempty"`
	LeaseOwner  string `json:"leaseOwner"`
	Reason      int    `json:"reason,omitempty"`
}

type result struct {
	InvoiceIDs []string                 `json:"invoiceIds,omitempty"`
	EventID    string                   `json:"eventId,omitempty"`
	LeaseOwner string                   `json:"leaseOwner,omitempty"`
	FirstCUF   string                   `json:"firstCuf,omitempty"`
	LastCUF    string                   `json:"lastCuf,omitempty"`
	Error      string                   `json:"error,omitempty"`
	Event      *domain.ContingencyEvent `json:"event,omitempty"`
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		serveLab()
		return
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	var req request
	err := json.NewDecoder(io.LimitReader(os.Stdin, 1<<20)).Decode(&req)
	var out result
	if err == nil {
		out, err = run(req)
	}
	if err != nil {
		out.Error = err.Error()
	}
	data, _ := json.Marshal(out)
	fmt.Printf("HOMOLOGATION_RESULT=%s\n", data)
	if err != nil {
		os.Exit(1)
	}
}

func run(req request) (result, error) {
	if os.Getenv("SIAT_HOMOLOGATION_LIVE") != "1" {
		return result{}, errors.New("requiere SIAT_HOMOLOGATION_LIVE=1 y empresa PILOTO")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	if err := authorize(ctx, req); err != nil {
		return result{}, err
	}
	_ = godotenv.Load()
	cfg := config.Load()
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return result{}, err
	}
	db = db.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	pool, err := db.DB()
	if err != nil {
		return result{}, err
	}
	defer pool.Close()
	company, err := postgres.NewPostgresCompanyRepository(db).GetByID(req.CompanyID)
	if err != nil {
		return result{}, err
	}
	if company.Sandbox {
		return result{}, errors.New("la homologación requiere un espacio SIAT, no sandbox")
	}
	if company.Ambiente != domain.EnvironmentPiloto {
		return result{}, errors.New("fixtures rechazados: la empresa no está en PILOTO")
	}
	pos, err := postgres.NewPostgresPointOfSaleRepository(db).GetByID(req.PosID)
	if err != nil {
		return result{}, err
	}
	if pos.CompanyId != company.ID || pos.CodigoSucursal != 0 || pos.CodigoPuntoVenta < 0 || pos.CodigoPuntoVenta > 1 {
		return result{}, errors.New("el POS debe pertenecer a la empresa, sucursal 0 y código 0 o 1")
	}
	recovery := postgres.NewPostgresContingencyRecoveryRepository(db)
	target := ports.RecoveryTarget{CompanyID: company.ID, PointOfSaleID: pos.ID}
	if req.Action == "release" {
		if !strings.HasPrefix(req.LeaseOwner, "manual:homologation-vi:") {
			return result{}, errors.New("reserva de homologación inválida")
		}
		return result{}, recovery.Finish(ctx, target, req.LeaseOwner, time.Now().Add(30*time.Second), "")
	}
	if (req.Action != "seed" && req.Action != "seed-local") || req.Count < 1 || req.Count > 500 || req.CaseID == "" || req.Activity == "" || req.Product <= 0 || req.Legend == "" {
		return result{}, errors.New("seed requiere caso, 1–500 facturas y producto/actividad/leyenda del catálogo")
	}
	owner := "manual:homologation-vi:" + uuid.NewString()
	leaseTTL := 10 * time.Minute
	if req.Action == "seed-local" {
		leaseTTL = 30 * time.Minute
	}
	claimed, _, err := recovery.Claim(ctx, target, owner, time.Now(), leaseTTL)
	if err != nil || !claimed {
		return result{}, errors.Join(err, errors.New("no se pudo reservar el POS frente al worker de recuperación"))
	}
	keepLease := false
	defer func() {
		if !keepLease {
			_ = recovery.Finish(context.WithoutCancel(ctx), target, owner, time.Now().Add(30*time.Second), "")
		}
	}()
	if req.Action == "seed-local" {
		if err := prepareLocalEvent(db, pos, req); err != nil {
			return result{}, err
		}
	}
	event, err := postgres.NewPostgresContingencyEventRepository(db).GetLatestByPointOfSale(pos.ID)
	if err != nil {
		return result{}, err
	}
	if event == nil || event.EndDate == nil || (req.Action == "seed" && (!event.IsSynced || event.SiatEventCode == nil || *event.SiatEventCode != req.EventCode)) {
		return result{}, errors.New("el evento registrado no coincide con el código de recepción de este caso")
	}
	if duration := event.EndDate.Sub(event.StartDate); duration <= 0 || duration > time.Minute || event.EndDate.After(time.Now()) {
		return result{}, errors.New("el evento debe haber terminado y durar como máximo un minuto")
	}
	cufd, err := postgres.NewPostgresCufdRepository(db).GetByPosAndWindow(pos.ID, event.StartDate, *event.EndDate)
	if err != nil {
		return result{}, err
	}
	if cufd.ID != req.CufdID || pos.Cuis == nil || *pos.Cuis == "" {
		return result{}, errors.New("el CUFD histórico/CUIS no coincide con el intervalo del caso")
	}
	out := result{EventID: event.ID, LeaseOwner: owner, InvoiceIDs: []string{}, Event: event}
	cipher, err := crypto.New(cfg.EncryptionKey)
	if err != nil {
		return out, err
	}
	certs, err := storage.NewCertStorageFromConfig(cfg)
	if err != nil {
		return out, err
	}
	provider := siat.NewSiatClientProviderWithStorage(postgres.NewPostgresCompanyRepository(db), postgres.NewPostgresCertificateRepository(db), cipher, certs, siat.ProviderInfra{
		BaseURL: cfg.SiatInfra.BaseURL, CodigoAmbiente: cfg.SiatInfra.CodigoAmbiente,
		CodigoSistema: cfg.SiatInfra.CodigoSistema, Timeout: cfg.SiatInfra.Timeout,
		Modalidad: cfg.SiatInfra.Modalidad,
	})
	service, err := provider.GetForCompany(ctx, company.ID)
	if err != nil {
		return out, err
	}
	adapter := siat.NewFiscalAdapter(service)
	objects, err := storage.NewObjectStorageFromConfig(ctx, cfg)
	if err != nil {
		return out, err
	}
	if closer, ok := objects.(interface{ Close() error }); ok {
		defer closer.Close()
	}
	var createdKeys []string
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A crash after COMMIT but before stdout must not create another batch
		// of fixtures when the checkpoint is resumed with the same case ID.
		var existing []struct{ ID, Cuf string }
		if err := tx.Table("invoices AS i").Select("i.id, i.cuf").
			Where("i.tenant_id=? AND i.point_of_sale_id=? AND i.contingency_event_id=?", company.ID, pos.ID, event.ID).
			Where(`EXISTS (SELECT 1 FROM invoice_events e WHERE e.invoice_id=i.id AND e.tenant_id=i.tenant_id AND e.payload->>'source'='HomologationVI' AND e.payload->>'case_id'=?)`, req.CaseID).
			Order("i.invoice_number").Scan(&existing).Error; err != nil {
			return err
		}
		if len(existing) > 0 {
			if len(existing) != req.Count {
				return errors.New("el caso ya tiene fixtures con una cantidad distinta; requiere revisión")
			}
			for _, invoice := range existing {
				out.InvoiceIDs = append(out.InvoiceIDs, invoice.ID)
			}
			out.FirstCUF, out.LastCUF = existing[0].Cuf, existing[len(existing)-1].Cuf
			return nil
		}
		repo := postgres.NewPostgresInvoiceRepository(tx)
		files := usecase.NewInvoiceFileService(objects, postgres.NewPostgresInvoiceFileRepository(tx), cfg.StoragePresignTTL)
		customer := domain.Customer{CompanyId: company.ID, DocumentType: "CI", DocumentNumber: "1234567", Name: "CLIENTE HOMOLOGACION VI", CodigoCliente: "HOMOLOGACION-VI"}
		if err := postgres.NewPostgresCustomerRepository(tx).Create(&customer); err != nil {
			return err
		}
		productCode, unit := strconv.FormatInt(req.Product, 10), 1
		var cafc *string
		if value := strings.TrimSpace(req.Cafc); value != "" {
			cafc = &value
		}
		for i := 0; i < req.Count; i++ {
			// Milliseconds permit 500 distinct instants within a two-second event.
			date := event.StartDate.Add(time.Duration(i+1) * event.EndDate.Sub(event.StartDate) / time.Duration(req.Count+1)).Truncate(time.Millisecond)
			inv := &domain.Invoice{CompanyId: company.ID, PointOfSaleId: pos.ID, CustomerId: customer.ID, Customer: customer, CufdId: cufd.ID,
				EmissionType: "OFFLINE", Status: domain.InvoicePending, ContingencyEventId: &event.ID,
				CodigoDocumentoSector: 1, Modalidad: company.Modalidad, CodigoTipoFactura: 1, CodigoMetodoPago: 1, CodigoMoneda: 1, TipoCambio: 1,
				IssueDate: date, Subtotal: 100, Total: 100,
				Items: []domain.InvoiceItem{{Code: "HOMOLOGACION-VI", Description: "Prueba etapa VI " + req.CaseID, CodigoActividad: &req.Activity, CodigoProductoSin: &productCode, UnitCode: &unit, Quantity: 1, UnitPrice: 100, Subtotal: 100}},
			}
			if err := repo.Create(inv); err != nil {
				return err
			}
			doc := ports.FiscalDocument{CodigoAmbiente: 2, Nit: company.Nit, Modalidad: company.Modalidad, NumeroFactura: int64(inv.InvoiceNumber),
				CodigoSucursal: 0, CodigoPuntoVenta: pos.CodigoPuntoVenta, Cuis: *pos.Cuis, Cufd: cufd.Cufd, CodigoControl: cufd.ControlCode,
				FechaEmision: date, Usuario: "SUPAY", Leyenda: req.Legend, RazonSocialEmisor: company.BusinessName,
				Municipio: company.Municipio, Direccion: company.Direccion, CodigoMetodoPago: 1, CodigoMoneda: 1, TipoCambio: 1, MontoTotal: 100, CodigoDocumentoSector: 1, CodigoTipoFactura: 1,
				Cliente: ports.FiscalCustomer{NombreRazonSocial: customer.Name, CodigoTipoDocumentoIdentidad: 1, NumeroDocumento: customer.DocumentNumber, CodigoCliente: &customer.CodigoCliente},
				Items:   []ports.FiscalItem{{ActividadEconomica: req.Activity, CodigoProductoSin: req.Product, CodigoProducto: "HOMOLOGACION-VI", Descripcion: "Prueba etapa VI " + req.CaseID, Cantidad: 1, UnidadMedida: 1, PrecioUnitario: 100, SubTotal: 100}},
			}
			doc.Cafc = cafc
			prepared, err := adapter.PrepareOffline(ctx, doc)
			if err != nil {
				return err
			}
			file, created, err := files.SaveWithStatus(ctx, company.ID, inv.ID, prepared.Cuf, "xml", strings.NewReader(prepared.Xml), int64(len(prepared.Xml)))
			if err != nil {
				return err
			}
			if created {
				createdKeys = append(createdKeys, file.StorageKey)
			}
			inv.Cuf, inv.XmlHash, inv.Archivo, inv.HashArchivo = &prepared.Cuf, &file.SHA256, prepared.Archivo, prepared.XmlHash
			inv.FiscalRequest, err = json.Marshal(doc)
			if err != nil {
				return err
			}
			claimed, err := repo.ClaimForEmission(company.ID, inv.ID)
			if err != nil || !claimed {
				return errors.Join(err, errors.New("no se pudo reservar la factura nueva"))
			}
			if err := repo.(ports.EmissionPreparationStore).StorePreparedEmission(ctx, inv); err != nil {
				return err
			}
			payload, _ := json.Marshal(map[string]any{"source": "HomologationVI", "case_id": req.CaseID, "from_status": "SENDING", "to_status": "OFFLINE", "reason": "CONTINGENCY", "contingency_event_id": event.ID})
			changed, err := repo.TransitionStatus(company.ID, inv.ID, domain.InvoiceSending, domain.InvoiceOffline, domain.TransitionContingency, nil,
				&domain.InvoiceEvent{Type: "STATUS_TRANSITION", Message: "Fixture PILOTO para homologación etapa VI", Payload: payload})
			if err != nil || !changed {
				return errors.Join(err, errors.New("no se pudo completar el fixture offline"))
			}
			out.InvoiceIDs = append(out.InvoiceIDs, inv.ID)
			if out.FirstCUF == "" {
				out.FirstCUF = prepared.Cuf
			}
			out.LastCUF = prepared.Cuf
		}
		return nil
	})
	if err != nil {
		for _, key := range createdKeys {
			err = errors.Join(err, objects.Delete(context.WithoutCancel(ctx), key))
		}
		out.InvoiceIDs = nil
		_ = recovery.Finish(context.WithoutCancel(ctx), target, owner, time.Now().Add(30*time.Second), err.Error())
	}
	keepLease = err == nil
	return out, err
}

func authorize(ctx context.Context, req request) error {
	if req.AccessToken == "" || req.CompanyID == "" {
		return errors.New("requiere sesión de usuario y empresa")
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(req.BaseURL, "/")+"/v1/auth/companies", nil)
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+req.AccessToken)
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(httpReq)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("no se pudo autorizar la sesión contra la API")
	}
	var companies struct {
		Items []struct {
			Company domain.Company `json:"company"`
			Role    string         `json:"role"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&companies); err != nil {
		return err
	}
	for _, member := range companies.Items {
		if member.Company.ID == req.CompanyID && member.Company.Ambiente == domain.EnvironmentPiloto && (member.Role == "owner" || member.Role == "admin") {
			return nil
		}
	}
	return errors.New("el usuario debe administrar la empresa PILOTO seleccionada")
}

// A local, finished two-second event lets Postman create signed offline invoices
// BEFORE registering the event with SIN. It does not call a fiscal service.
func prepareLocalEvent(db *gorm.DB, pos *domain.PointOfSale, req request) error {
	if req.Reason < 5 || req.Reason > 7 {
		return errors.New("seed-local admite únicamente motivos 5, 6 y 7")
	}
	if _, err := uuid.Parse(req.CaseID); err != nil {
		return errors.New("caseId debe ser UUID")
	}
	stamp := fmt.Sprintf("CAFC-LAB:%s", req.CaseID)
	configHash := sha256.Sum256([]byte(fmt.Sprintf("%d|%d|%s|%d|%s|%s|%s", req.Reason, req.Count, req.Activity, req.Product, req.Legend, req.Cafc, req.CufdID)))
	description := fmt.Sprintf("%s:%x", stamp, configHash[:8])
	return db.Transaction(func(tx *gorm.DB) error {
		repo := postgres.NewPostgresContingencyEventRepository(tx)
		latest, err := repo.GetLatestByPointOfSale(pos.ID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if latest != nil && latest.Description != nil && strings.HasPrefix(*latest.Description, stamp+":") {
			if *latest.Description != description {
				return errors.New("el caso ya existe con otro CAFC o configuración; use otro caseId")
			}
			return nil
		}
		if latest != nil && !latest.IsSynced {
			return errors.New("el POS tiene otro evento local sin registrar; termine ese caso antes de crear el siguiente")
		}
		cufd, err := postgres.NewPostgresCufdRepository(tx).GetActiveByPos(pos.ID)
		if err != nil {
			return err
		}
		if cufd.ID != req.CufdID {
			return errors.New("el CUFD seleccionado ya no es el vigente")
		}
		start, end, err := localEventWindow(time.Now(), cufd.ValidFrom, cufd.ValidTo, latest)
		if err != nil {
			return err
		}
		return repo.Create(&domain.ContingencyEvent{PointOfSaleID: pos.ID, CufdID: &cufd.ID, Reason: "OTRO", Description: &description, StartDate: start, EndDate: &end})
	})
}
func localEventWindow(now, validFrom, validTo time.Time, latest *domain.ContingencyEvent) (time.Time, time.Time, error) {
	start := now.Add(-6 * time.Second).Truncate(time.Millisecond)
	end := start.Add(2 * time.Second)
	if start.Before(validFrom) || !end.Before(validTo) || (latest != nil && (latest.EndDate == nil || !start.After(*latest.EndDate))) {
		return time.Time{}, time.Time{}, errors.New("espere unos segundos: no hay intervalo disponible dentro de la vigencia del CUFD y sin solapamientos")
	}
	return start, end, nil
}
