package domain

import "time"

type Cuis struct {
	ID            string    `json:"id"`
	PointOfSaleID string    `json:"posId"`
	Cuis          string    `json:"cuis"`
	ValidFrom     time.Time `json:"validFrom"`
	ValidTo       time.Time `json:"validTo"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"createdAt"`
}
