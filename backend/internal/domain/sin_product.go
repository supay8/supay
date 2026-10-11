package domain

import "time"

type SinProduct struct {
	ID                string    `json:"id"`
	CompanyID         string    `json:"companyId"`
	CodigoProductoSin int64     `json:"codigoProductoSin"`
	CodigoActividad   int64     `json:"codigoActividad"`
	Descripcion       string    `json:"descripcion"`
	Active            bool      `json:"active"`
	SyncedAt          time.Time `json:"syncedAt"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type CatalogSyncState struct {
	CompanyID     string     `json:"companyId"`
	PointOfSaleID string     `json:"posId"`
	Operation     string     `json:"operation"`
	Status        string     `json:"status"`
	RowsSaved     int        `json:"rowsSaved"`
	SyncedAt      *time.Time `json:"syncedAt,omitempty"`
	Error         string     `json:"error,omitempty"`
}

type CatalogReadiness struct {
	Ready   bool               `json:"ready"`
	Missing []string           `json:"missing,omitempty"`
	States  []CatalogSyncState `json:"states"`
}
