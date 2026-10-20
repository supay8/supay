package domain

import (
	"encoding/json"
	"time"
)

type OperationAuditFilter struct {
	PointOfSaleID, EventID, Type, Status, Query string
	Limit, Offset                               int
}

type BatchCheck struct {
	ID          int64           `json:"id"`
	CheckedAt   time.Time       `json:"checkedAt"`
	SiatCode    int             `json:"siatCode"`
	Transaccion bool            `json:"transaccion"`
	Messages    json.RawMessage `json:"messages"`
}

type AuditInvoice struct {
	ID            string        `json:"id"`
	InvoiceNumber int           `json:"invoiceNumber"`
	Status        InvoiceStatus `json:"status"`
	Cuf           *string       `json:"cuf"`
	CustomerName  string        `json:"customerName"`
	IssueDate     time.Time     `json:"issueDate"`
	Total         float64       `json:"total"`
	Position      int           `json:"position"`
}

type BatchAudit struct {
	ID               string            `json:"id"`
	PointOfSaleID    string            `json:"posId"`
	PosDescription   string            `json:"posDescription"`
	CodigoSucursal   int               `json:"codigoSucursal"`
	CodigoPuntoVenta int               `json:"codigoPuntoVenta"`
	Type             SentPackageType   `json:"type"`
	Status           SentPackageStatus `json:"status"`
	ReceptionCode    string            `json:"receptionCode"`
	EventID          *string           `json:"eventId"`
	EventCode        *int64            `json:"eventCode"`
	InvoiceCount     int               `json:"invoiceCount"`
	Sector           int               `json:"sector"`
	Cufd             string            `json:"cufd"`
	Hash             string            `json:"hash"`
	SentAt           time.Time         `json:"sentAt"`
	LastCheckAt      *time.Time        `json:"lastCheckAt"`
	LastSiatCode     *int              `json:"lastSiatCode"`
	Messages         *string           `json:"messages"`
}

type BatchAuditDetail struct {
	Batch    BatchAudit     `json:"batch"`
	Invoices []AuditInvoice `json:"invoices"`
	Checks   []BatchCheck   `json:"checks"`
}

type ContingencyAudit struct {
	ID               string     `json:"id"`
	PointOfSaleID    string     `json:"posId"`
	PosDescription   string     `json:"posDescription"`
	CodigoSucursal   int        `json:"codigoSucursal"`
	CodigoPuntoVenta int        `json:"codigoPuntoVenta"`
	Reason           string     `json:"reason"`
	Description      *string    `json:"description"`
	StartDate        time.Time  `json:"startDate"`
	EndDate          *time.Time `json:"endDate"`
	IsSynced         bool       `json:"isSynced"`
	SiatEventCode    *string    `json:"siatEventCode"`
	Cufd             *string    `json:"cufd"`
	InvoiceCount     int        `json:"invoiceCount"`
	OfflineCount     int        `json:"offlineCount"`
	SendingCount     int        `json:"sendingCount"`
	SentCount        int        `json:"sentCount"`
	AcceptedCount    int        `json:"acceptedCount"`
	ObservedCount    int        `json:"observedCount"`
	RejectedCount    int        `json:"rejectedCount"`
	BatchCount       int        `json:"batchCount"`
	LastError        *string    `json:"lastError"`
	NextAttemptAt    *time.Time `json:"nextAttemptAt"`
}

type ContingencyAuditDetail struct {
	Event    ContingencyAudit `json:"event"`
	Invoices []AuditInvoice   `json:"invoices"`
}
