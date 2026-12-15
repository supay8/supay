package postgres

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/models"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PostgresInvoiceRepository struct {
	db *gorm.DB
}

func NewPostgresInvoiceRepository(db *gorm.DB) ports.InvoiceRepository {
	return &PostgresInvoiceRepository{db: db}
}

func (r *PostgresInvoiceRepository) Create(inv *domain.Invoice) error {
	return repositoryError(r.db.Transaction(func(tx *gorm.DB) error {
		// La secuencia se incrementa atómicamente y evita escanear invoices.
		if err := tx.Exec(`
			INSERT INTO invoice_sequences (tenant_id, point_of_sale_id, next_number)
			VALUES (?, ?, 1)
			ON CONFLICT (tenant_id, point_of_sale_id) DO NOTHING`,
			inv.CompanyId, inv.PointOfSaleId).Error; err != nil {
			return err
		}
		if err := tx.Raw(`
			UPDATE invoice_sequences
			SET next_number = next_number + 1, updated_at = now()
			WHERE tenant_id = ? AND point_of_sale_id = ?
			RETURNING next_number - 1`, inv.CompanyId, inv.PointOfSaleId).
			Scan(&inv.InvoiceNumber).Error; err != nil {
			return err
		}

		m := toModelInvoice(inv)
		if err := tx.Create(&m).Error; err != nil {
			return err
		}
		applyCreatedInvoiceSnapshot(inv, &m)
		return nil
	}))
}

// Return the exact numeric representation written to PostgreSQL. Immediate
// signing can then reuse this snapshot instead of reloading the invoice.
func applyCreatedInvoiceSnapshot(inv *domain.Invoice, stored *models.Invoice) {
	inv.ID, inv.CreatedAt = stored.ID, stored.CreatedAt
	inv.TipoCambio, inv.Subtotal = decimalFloat(stored.TipoCambio), decimalFloat(stored.Subtotal)
	inv.Discount, inv.Total = decimalFloat(stored.Discount), decimalFloat(stored.Total)
	for i := range inv.Items {
		if i >= len(stored.Items) {
			break
		}
		item := stored.Items[i]
		inv.Items[i].ID, inv.Items[i].InvoiceId = item.ID, item.InvoiceId
		inv.Items[i].Quantity, inv.Items[i].UnitPrice = decimalFloat(item.Quantity), decimalFloat(item.UnitPrice)
		inv.Items[i].Discount, inv.Items[i].Subtotal = decimalFloat(item.Discount), decimalFloat(item.Subtotal)
	}
}

// ListFiltered devuelve facturas paginadas según el filtro, omitiendo el
// archivo fiscal pesado y precargando ítems. El XML vive en object storage.
func (r *PostgresInvoiceRepository) ListFiltered(filter domain.InvoiceListFilter) ([]*domain.Invoice, int64, error) {
	if strings.TrimSpace(filter.TenantID) == "" {
		return nil, 0, repositoryError(domain.ErrMissingCompanyID)
	}
	query := r.db.Model(&models.Invoice{}).
		Joins("JOIN points_of_sale AS invoice_pos ON invoice_pos.id = invoices.point_of_sale_id AND invoice_pos.tenant_id = invoices.tenant_id").
		Where("invoices.tenant_id = ? AND invoice_pos.tenant_id = ?", filter.TenantID, filter.TenantID)
	if filter.PointOfSaleID != "" {
		query = query.Where("invoices.point_of_sale_id = ?", filter.PointOfSaleID)
	}
	if len(filter.Statuses) > 0 {
		query = query.Where("invoices.status IN ?", filter.Statuses)
	} else if filter.Status != nil {
		query = query.Where("invoices.status = ?", string(*filter.Status))
	}
	if text := strings.TrimSpace(filter.Query); text != "" {
		pattern := "%" + strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(text) + "%"
		query = query.Where("(invoices.invoice_number::text ILIKE ? OR invoices.cuf ILIKE ? OR invoices.customer_name ILIKE ? OR invoices.customer_document_number ILIKE ?)", pattern, pattern, pattern, pattern)
	}
	if filter.From != nil {
		query = query.Where("invoices.issue_date >= ?", *filter.From)
	}
	if filter.To != nil {
		query = query.Where("invoices.issue_date <= ?", *filter.To)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, repositoryError(err)
	}
	if filter.PointOfSaleID == "" {
		query = query.Order("invoices.issue_date DESC")
	}
	var ms []models.Invoice
	if err := query.
		Omit("archivo").
		Preload("Items").
		Order("invoices.invoice_number DESC, invoices.id DESC").
		Limit(filter.Limit).Offset(filter.Offset).
		Find(&ms).Error; err != nil {
		return nil, 0, repositoryError(err)
	}
	res := make([]*domain.Invoice, 0, len(ms))
	for i := range ms {
		res = append(res, toDomainInvoice(&ms[i]))
	}
	return res, total, nil
}

func (r *PostgresInvoiceRepository) GetByID(tenantID, id string) (*domain.Invoice, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, repositoryError(domain.ErrMissingCompanyID)
	}
	var m models.Invoice
	if err := r.db.Preload("Items").Preload("Events").Preload("PointOfSale").Preload("Company.Config").Preload("CufdRecord").First(&m, "tenant_id = ? AND id = ?", tenantID, id).Error; err != nil {
		return nil, repositoryError(err)
	}
	return toDomainInvoice(&m), nil
}

func (r *PostgresInvoiceRepository) ListByPointOfSale(tenantID, pointOfSaleID string) ([]*domain.Invoice, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, repositoryError(domain.ErrMissingCompanyID)
	}
	var ms []models.Invoice
	if err := r.db.Preload("Items").
		Where("tenant_id = ? AND point_of_sale_id = ?", tenantID, pointOfSaleID).
		Order("invoice_number ASC").Find(&ms).Error; err != nil {
		return nil, repositoryError(err)
	}
	res := make([]*domain.Invoice, 0, len(ms))
	for i := range ms {
		res = append(res, toDomainInvoice(&ms[i]))
	}
	return res, nil
}

// invoiceMutableFields son las únicas columnas que la lógica de negocio muta
// después de crear la factura. Update() es parcial sobre estas columnas para
// que una escritura con datos obsoletos no pise campos no relacionados
// (montos, número correlativo, etc.).
func invoiceMutableFields(inv *domain.Invoice) map[string]any {
	return map[string]any{
		"cuf":                 inv.Cuf,
		"xml_hash":            inv.XmlHash,
		"archivo":             inv.Archivo,
		"hash_archivo":        inv.HashArchivo,
		"siat_reception_code": inv.SiatReceptionCode,
		"siat_mensajes":       inv.SiatMensajes,
		"motivo_anulacion":    inv.MotivoAnulacion,
		"fecha_anulacion":     inv.FechaAnulacion,
	}
}

func (r *PostgresInvoiceRepository) Update(inv *domain.Invoice) error {
	if strings.TrimSpace(inv.CompanyId) == "" {
		return repositoryError(domain.ErrMissingCompanyID)
	}
	var current models.Invoice
	if err := r.db.Select("status").Where("tenant_id = ? AND id = ?", inv.CompanyId, inv.ID).First(&current).Error; err != nil {
		return repositoryError(err)
	}
	if domain.InvoiceStatus(current.Status) != inv.Status {
		return repositoryError(domain.ErrStatusUpdateRequiresTransition)
	}
	res := r.db.Model(&models.Invoice{}).
		Where("tenant_id = ? AND id = ? AND status = ?", inv.CompanyId, inv.ID, models.InvoiceStatus(inv.Status)).
		Updates(invoiceMutableFields(inv))
	if res.Error != nil {
		return repositoryError(res.Error)
	}
	if res.RowsAffected == 0 {
		if err := r.db.Select("status").Where("tenant_id = ? AND id = ?", inv.CompanyId, inv.ID).First(&current).Error; err != nil {
			return repositoryError(err)
		}
		return repositoryError(domain.ErrStatusUpdateRequiresTransition)
	}
	return nil
}

func (r *PostgresInvoiceRepository) TransitionStatus(tenantID, id string, from, to domain.InvoiceStatus, reason domain.InvoiceTransitionReason, fields map[string]any, event *domain.InvoiceEvent) (bool, error) {
	if strings.TrimSpace(tenantID) == "" {
		return false, repositoryError(domain.ErrMissingCompanyID)
	}
	if err := (domain.InvoiceStateMachine{}).Transition(from, to, reason); err != nil {
		return false, repositoryError(err)
	}
	claimed := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var err error
		claimed, err = transitionInvoiceStatus(tx, tenantID, id, from, to, reason, fields, event)
		return err
	})
	return claimed, repositoryError(err)
}

// transitionInvoiceStatus aplica la misma transición protegida dentro de una
// transacción existente. Los lotes la reutilizan para que el estado fiscal y
// el evento queden atómicos con el resultado del paquete.
func transitionInvoiceStatus(tx *gorm.DB, tenantID, id string, from, to domain.InvoiceStatus, reason domain.InvoiceTransitionReason, fields map[string]any, event *domain.InvoiceEvent) (bool, error) {
	if strings.TrimSpace(tenantID) == "" {
		return false, domain.ErrMissingCompanyID
	}
	if err := (domain.InvoiceStateMachine{}).Transition(from, to, reason); err != nil {
		return false, err
	}
	var storedTenantID string
	if err := tx.Model(&models.Invoice{}).Select("tenant_id").Where("tenant_id = ? AND id = ?", tenantID, id).Scan(&storedTenantID).Error; err != nil {
		return false, err
	}
	if storedTenantID == "" {
		return false, gorm.ErrRecordNotFound
	}
	values := make(map[string]any, len(fields)+1)
	for key, value := range fields {
		if key != "status" {
			values[key] = value
		}
	}
	values["status"] = models.InvoiceStatus(to)
	result := tx.Model(&models.Invoice{}).
		Where("tenant_id = ? AND id = ? AND status = ?", tenantID, id, models.InvoiceStatus(from)).
		Updates(values)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected != 1 {
		return false, nil
	}
	// Persistir únicamente el hand-off durable. La configuración del proceso
	// controla el consumidor del outbox, nunca la atomicidad de esta escritura.
	if to == domain.InvoiceAccepted || to == domain.InvoiceObserved {
		if err := queueInvoiceEmailNotification(tx, tenantID, id); err != nil {
			return false, err
		}
	}
	if event == nil {
		return true, nil
	}
	if event.InvoiceID == "" {
		event.InvoiceID = id
	}
	if event.TenantID == "" {
		event.TenantID = storedTenantID
	}
	if event.TenantID != storedTenantID {
		return false, gorm.ErrRecordNotFound
	}
	model := models.InvoiceEvent{
		ID: event.ID, InvoiceId: event.InvoiceID, TenantID: event.TenantID,
		EventKey: event.EventKey, Type: event.Type, Message: event.Message,
		Payload: datatypes.JSON(event.Payload),
	}
	if model.ID == "" {
		model.ID = uuid.NewString()
	}
	if err := tx.Create(&model).Error; err != nil {
		return false, err
	}
	event.ID = model.ID
	event.CreatedAt = model.CreatedAt
	return true, nil
}

func (r *PostgresInvoiceRepository) ClaimForEmission(tenantID, id string) (bool, error) {
	event := &domain.InvoiceEvent{
		Type:    "STATUS_TRANSITION",
		Message: "invoice status changed from PENDING to SENDING",
		Payload: []byte(`{"from_status":"PENDING","to_status":"SENDING","reason":"EMISSION_START","source":"ClaimForEmission"}`),
	}
	return r.TransitionStatus(tenantID, id, domain.InvoicePending, domain.InvoiceSending, domain.TransitionEmissionStart, nil, event)
}

func (r *PostgresInvoiceRepository) ReleaseStaleSending(olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	var released int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var invoices []models.Invoice
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("status = ? AND (updated_at IS NULL OR updated_at < ?)", models.StatusSending, cutoff).
			Where("cuf IS NULL OR archivo = '' OR archivo IS NULL").
			Where("NOT EXISTS (SELECT 1 FROM sent_package_invoices b JOIN sent_packages p ON p.id = b.sent_package_id WHERE b.invoice_id = invoices.id AND p.status <> 'REJECTED')").
			Order("id").Find(&invoices).Error; err != nil {
			return err
		}
		for _, invoice := range invoices {
			// Comprobar pertenencia bajo el bloqueo de factura también impide
			// liberar una reserva creada mientras se seleccionaban candidatas.
			var reserved int64
			if err := tx.Model(&models.SentPackageInvoice{}).Joins("JOIN sent_packages p ON p.id = sent_package_invoices.sent_package_id AND p.status <> 'REJECTED'").Where("invoice_id = ?", invoice.ID).Count(&reserved).Error; err != nil {
				return err
			}
			if reserved != 0 {
				continue
			}
			if err := tx.Model(&models.Invoice{}).Where("id = ?", invoice.ID).Update("status", models.StatusPending).Error; err != nil {
				return err
			}
			if err := tx.Create(&models.InvoiceEvent{
				ID: uuid.NewString(), InvoiceId: invoice.ID, TenantID: invoice.CompanyId,
				Type: "STATUS_TRANSITION", Message: "invoice status changed from SENDING to PENDING",
				Payload: datatypes.JSON(`{"from_status":"SENDING","to_status":"PENDING","reason":"STALE_RECOVERY","source":"StaleEmissionReaper"}`),
			}).Error; err != nil {
				return err
			}
			released++
		}
		return nil
	})
	if err != nil {
		return 0, repositoryError(err)
	}
	return released, nil
}

func (r *PostgresInvoiceRepository) FindActiveCufdForPointOfSale(pointOfSaleID string, at time.Time) (*domain.Cufd, error) {
	var cufd models.Cufd
	if err := r.db.Where("point_of_sale_id = ? AND valid_from <= ? AND valid_to >= ?", pointOfSaleID, at, at).Order("valid_from desc").First(&cufd).Error; err != nil {
		return nil, repositoryError(err)
	}
	return toDomainCufd(&cufd), nil
}

// get list of invoices by  IDS
func (r *PostgresInvoiceRepository) GetByIDs(tenantID string, ids []string) ([]*domain.Invoice, error) {
	if strings.TrimSpace(tenantID) == "" {
		return nil, repositoryError(domain.ErrMissingCompanyID)
	}
	var ms []models.Invoice
	if err := r.db.Preload("Items").Preload("CufdRecord").
		Where("tenant_id = ? AND id IN ?", tenantID, ids).
		Order("invoice_number ASC").Find(&ms).Error; err != nil {
		return nil, repositoryError(err)
	}
	res := make([]*domain.Invoice, 0, len(ms))
	for i := range ms {
		res = append(res, toDomainInvoice(&ms[i]))
	}
	return res, nil

}

func toModelInvoice(inv *domain.Invoice) models.Invoice {
	m := models.Invoice{
		FiscalRequest:          datatypes.JSON(inv.FiscalRequest),
		ID:                     inv.ID,
		CompanyId:              inv.CompanyId,
		CustomerId:             inv.CustomerId,
		CustomerDocumentType:   models.DocumentType(inv.Customer.DocumentType),
		CustomerDocumentNumber: inv.Customer.DocumentNumber,
		CustomerComplement:     inv.Customer.Complement,
		CustomerName:           inv.Customer.Name,
		CustomerEmail:          inv.Customer.Email,
		CustomerCode:           inv.Customer.CodigoCliente,
		PointOfSaleId:          inv.PointOfSaleId,
		CufdId:                 inv.CufdId,
		ContingencyEventId:     inv.ContingencyEventId,
		InvoiceNumber:          inv.InvoiceNumber,
		Cuf:                    inv.Cuf,
		EmissionType:           models.EmissionType(inv.EmissionType),
		CodigoMetodoPago:       inv.CodigoMetodoPago,
		CodigoMoneda:           inv.CodigoMoneda,
		TipoCambio:             positiveDecimalOrDefault(inv.TipoCambio, 1),
		CodigoDocumentoSector:  inv.CodigoDocumentoSector,
		Layout:                 inv.Layout,
		Modalidad:              inv.Modalidad,
		CodigoTipoFactura:      inv.CodigoTipoFactura,
		Archivo:                inv.Archivo,
		HashArchivo:            inv.HashArchivo,
		NombreEstudiante:       inv.NombreEstudiante,
		PeriodoFacturado:       inv.PeriodoFacturado,
		SectorData:             datatypes.JSON(inv.SectorData),
		AjustaFacturaId:        inv.AjustaFacturaId,
		IssueDate:              inv.IssueDate,
		Subtotal:               decimalFromFloat(inv.Subtotal, 2),
		Discount:               decimalFromFloat(inv.Discount, 2),
		Total:                  decimalFromFloat(inv.Total, 2),
		XmlHash:                inv.XmlHash,
		SiatReceptionCode:      inv.SiatReceptionCode,
		SiatMensajes:           inv.SiatMensajes,
		MotivoAnulacion:        inv.MotivoAnulacion,
		FechaAnulacion:         inv.FechaAnulacion,
		Status:                 models.InvoiceStatus(inv.Status),
		CreatedAt:              inv.CreatedAt,
	}
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	for i := range inv.Items {
		item := inv.Items[i]
		mi := models.InvoiceItem{
			ID:                item.ID,
			TenantID:          inv.CompanyId,
			InvoiceId:         item.InvoiceId,
			Code:              item.Code,
			Description:       item.Description,
			CodigoActividad:   item.CodigoActividad,
			CodigoProductoSin: item.CodigoProductoSin,
			UnitCode:          item.UnitCode,
			Quantity:          decimalFromFloat(item.Quantity, 5),
			UnitPrice:         decimalFromFloat(item.UnitPrice, 5),
			Discount:          decimalFromFloat(item.Discount, 2),
			Subtotal:          decimalFromFloat(item.Subtotal, 2),
			SectorData:        datatypes.JSON(item.SectorData),
		}
		if mi.ID == "" {
			mi.ID = uuid.NewString()
		}
		m.Items = append(m.Items, mi)
	}
	return m
}

func toDomainInvoice(m *models.Invoice) *domain.Invoice {
	inv := &domain.Invoice{
		FiscalRequest:         json.RawMessage(m.FiscalRequest),
		ID:                    m.ID,
		CompanyId:             m.CompanyId,
		CustomerId:            m.CustomerId,
		PointOfSaleId:         m.PointOfSaleId,
		CufdId:                m.CufdId,
		ContingencyEventId:    m.ContingencyEventId,
		InvoiceNumber:         m.InvoiceNumber,
		Cuf:                   m.Cuf,
		EmissionType:          string(m.EmissionType),
		CodigoMetodoPago:      m.CodigoMetodoPago,
		CodigoMoneda:          m.CodigoMoneda,
		TipoCambio:            decimalFloat(m.TipoCambio),
		CodigoDocumentoSector: m.CodigoDocumentoSector,
		Layout:                m.Layout,
		Modalidad:             m.Modalidad,
		CodigoTipoFactura:     m.CodigoTipoFactura,
		Archivo:               m.Archivo,
		HashArchivo:           m.HashArchivo,
		NombreEstudiante:      m.NombreEstudiante,
		PeriodoFacturado:      m.PeriodoFacturado,
		SectorData:            json.RawMessage(m.SectorData),
		AjustaFacturaId:       m.AjustaFacturaId,
		IssueDate:             m.IssueDate,
		Subtotal:              decimalFloat(m.Subtotal),
		Discount:              decimalFloat(m.Discount),
		Total:                 decimalFloat(m.Total),
		XmlHash:               m.XmlHash,
		SiatReceptionCode:     m.SiatReceptionCode,
		SiatMensajes:          m.SiatMensajes,
		MotivoAnulacion:       m.MotivoAnulacion,
		FechaAnulacion:        m.FechaAnulacion,
		Status:                domain.InvoiceStatus(m.Status),
		CreatedAt:             m.CreatedAt,
	}
	inv.Company = *toDomainCompany(&m.Company)
	inv.Customer = domain.Customer{
		ID:             m.CustomerId,
		CompanyId:      m.CompanyId,
		DocumentType:   string(m.CustomerDocumentType),
		DocumentNumber: m.CustomerDocumentNumber,
		Complement:     m.CustomerComplement,
		Email:          m.CustomerEmail,
		Name:           m.CustomerName,
		CodigoCliente:  m.CustomerCode,
		CreatedAt:      m.CreatedAt,
	}
	inv.PointOfSale = *toDomainPointOfSale(&m.PointOfSale)
	inv.CufdRecord = *toDomainCufd(&m.CufdRecord)
	inv.Items = make([]domain.InvoiceItem, 0, len(m.Items))
	for i := range m.Items {
		mi := m.Items[i]
		inv.Items = append(inv.Items, domain.InvoiceItem{
			ID:                mi.ID,
			InvoiceId:         mi.InvoiceId,
			Code:              mi.Code,
			Description:       mi.Description,
			CodigoActividad:   mi.CodigoActividad,
			CodigoProductoSin: mi.CodigoProductoSin,
			UnitCode:          mi.UnitCode,
			Quantity:          decimalFloat(mi.Quantity),
			UnitPrice:         decimalFloat(mi.UnitPrice),
			Discount:          decimalFloat(mi.Discount),
			Subtotal:          decimalFloat(mi.Subtotal),
			SectorData:        json.RawMessage(mi.SectorData),
		})
	}
	inv.Events = make([]domain.InvoiceEvent, 0, len(m.Events))
	for i := range m.Events {
		event := m.Events[i]
		inv.Events = append(inv.Events, domain.InvoiceEvent{
			ID: event.ID, InvoiceID: event.InvoiceId, TenantID: event.TenantID,
			EventKey: event.EventKey, Type: event.Type, Message: event.Message,
			Payload: json.RawMessage(event.Payload), CreatedAt: event.CreatedAt,
		})
	}
	return inv
}

func decimalFloat(value decimal.Decimal) float64 {
	result, _ := value.Float64()
	return result
}

func positiveDecimalOrDefault(value, fallback float64) decimal.Decimal {
	if value <= 0 {
		value = fallback
	}
	return decimalFromFloat(value, 5)
}

func decimalFromFloat(value float64, places int32) decimal.Decimal {
	// FormatFloat conserva el valor decimal ingresado sin introducir los dígitos
	// binarios espurios de NewFromFloat. Round replica la escala NUMERIC de BD.
	text := strconv.FormatFloat(value, 'f', -1, 64)
	parsed, err := decimal.NewFromString(text)
	if err != nil {
		panic("importe decimal inválido: " + text)
	}
	return parsed.Round(places)
}

func toDomainCufd(m *models.Cufd) *domain.Cufd {
	return &domain.Cufd{
		ID:            m.ID,
		PointOfSaleID: m.PointOfSaleId,
		Cufd:          m.Cufd,
		ControlCode:   m.CodigoControl,
		Direccion:     m.Direccion,
		CodigoQR:      m.CodigoQR,
		ValidFrom:     m.ValidFrom,
		ValidTo:       m.ValidTo,
		Active:        m.Active,
		CreatedAt:     m.CreatedAt,
	}
}
