package domain

import (
	"errors"
	"time"
)

// ErrBranchSucursalConflict indica que ya existe una sucursal con el mismo
// codigoSucursal para la empresa (violación del índice único compuesto).
var ErrBranchSucursalConflict = errors.New("ya existe una sucursal con este codigoSucursal para la empresa")

type Branch struct {
	ID             string    `json:"id"`
	CompanyID      string    `json:"companyId"`
	CodigoSucursal int       `json:"codigoSucursal"`
	Name           string    `json:"name"`
	Address        string    `json:"address"`
	Active         bool      `json:"active"`
	CreatedAt      time.Time `json:"createdAt"`
}
