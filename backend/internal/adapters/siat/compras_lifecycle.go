package siat

import (
	"context"
	"fmt"
	"strings"

	"github.com/brandsrx/supay/internal/ports"
	"github.com/ron86i/go-siat/v2/pkg/models"
)

func (s *Service) purchaseQuery(ctx context.Context, req *ports.FiscalPurchaseQuery) (context.Context, error) {
	if s.sdk == nil {
		return ctx, fmt.Errorf("siat compras: servicio SIAT no inicializado")
	}
	if err := applyIdentityValues(s.sdk.Config(), &req.CodigoAmbiente, &req.CodigoSistema, &req.Nit); err != nil {
		return ctx, err
	}
	if req.CodigoSucursal < 0 || req.CodigoPuntoVenta < 0 || strings.TrimSpace(req.Cuis) == "" || strings.TrimSpace(req.Cufd) == "" {
		return ctx, fmt.Errorf("siat compras: identidad del POS y CUIS/CUFD obligatorios")
	}
	return withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit), nil
}

func (s *Service) ValidarCompras(ctx context.Context, req ports.FiscalPurchaseQuery) (*ResultadoCompras, error) {
	if strings.TrimSpace(req.CodigoRecepcion) == "" {
		return nil, fmt.Errorf("siat compras: codigoRecepcion es obligatorio")
	}
	ctx, err := s.purchaseQuery(ctx, &req)
	if err != nil {
		return nil, err
	}
	request := models.NewValidacionRecepcionPaqueteComprasBuilder().WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).WithCufd(req.Cufd).WithCodigoRecepcion(req.CodigoRecepcion).Build()
	resp, err := s.sdk.RecepcionCompras().ValidacionRecepcionPaqueteCompras(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("siat validar compras: %w", err)
	}
	tx, state, receipt, messages, err := extraerResultadoCompras(resp)
	if err != nil {
		return nil, err
	}
	return &ResultadoCompras{Transaccion: tx, CodigoEstado: state, CodigoRecepcion: receipt, Mensajes: messages, CodigoDescripcion: resp.Body.Content.RespuestaRecepcion.CodigoDescripcion}, nil
}

func (s *Service) AnularCompra(ctx context.Context, req ports.FiscalPurchaseAnnulment) (*ResultadoCompras, error) {
	if req.NroFactura <= 0 || req.NitProveedor <= 0 || strings.TrimSpace(req.CodAutorizacion) == "" {
		return nil, fmt.Errorf("siat compras: nroFactura, nitProveedor y codAutorizacion son obligatorios")
	}
	ctx, err := s.purchaseQuery(ctx, &req.FiscalPurchaseQuery)
	if err != nil {
		return nil, err
	}
	request := models.NewAnulacionCompraBuilder().WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).WithCufd(req.Cufd).
		WithNroFactura(req.NroFactura).WithNitProveedor(req.NitProveedor).
		WithCodAutorizacion(req.CodAutorizacion).WithNroDuiDim(req.NroDuiDim).Build()
	resp, err := s.sdk.RecepcionCompras().AnulacionCompra(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("siat anular compra: %w", err)
	}
	tx, state, receipt, messages, err := extraerResultadoCompras(resp)
	if err != nil {
		return nil, err
	}
	return &ResultadoCompras{Transaccion: tx, CodigoEstado: state, CodigoRecepcion: receipt, Mensajes: messages, CodigoDescripcion: resp.Body.Content.RespuestaRecepcion.CodigoDescripcion}, nil
}
