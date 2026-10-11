package siat

import (
	"context"
	"github.com/brandsrx/supay/internal/ports"
)

var _ ports.FiscalPurchaseLifecycle = (*FiscalAdapter)(nil)

func (a *FiscalAdapter) ValidatePurchases(ctx context.Context, req ports.FiscalPurchaseQuery) (ports.FiscalPurchaseResult, error) {
	res, err := a.svc.ValidarCompras(ctx, req)
	if err != nil {
		return ports.FiscalPurchaseResult{}, err
	}
	return fromSiatResultadoCompras(res), nil
}

func (a *FiscalAdapter) AnnulPurchase(ctx context.Context, req ports.FiscalPurchaseAnnulment) (ports.FiscalPurchaseResult, error) {
	res, err := a.svc.AnularCompra(ctx, req)
	if err != nil {
		return ports.FiscalPurchaseResult{}, err
	}
	return fromSiatResultadoCompras(res), nil
}
