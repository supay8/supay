package sync

import (
	"context"
	"fmt"
	"github.com/brandsrx/supay/internal/domain"
	"reflect"
	"strconv"
	"strings"
	"time"

	goSiat "github.com/supay8/go-siat"
	"github.com/supay8/go-siat/pkg/models"
)

// SincronizacionOp identifica una operación de sincronización de catálogos del SIAT.
type SincronizacionOp string

const (
	OpTipoPuntoVenta             SincronizacionOp = "tipoPuntoVenta"
	OpTipoMoneda                 SincronizacionOp = "tipoMoneda"
	OpTipoMetodoPago             SincronizacionOp = "tipoMetodoPago"
	OpTipoDocumentoIdentidad     SincronizacionOp = "tipoDocumentoIdentidad"
	OpTipoEmision                SincronizacionOp = "tipoEmision"
	OpTiposFactura               SincronizacionOp = "tiposFactura"
	OpTipoHabitacion             SincronizacionOp = "tipoHabitacion"
	OpTipoDocumentoSector        SincronizacionOp = "tipoDocumentoSector"
	OpUnidadMedida               SincronizacionOp = "unidadMedida"
	OpMotivoAnulacion            SincronizacionOp = "motivoAnulacion"
	OpPaisOrigen                 SincronizacionOp = "paisOrigen"
	OpEventosSignificativos      SincronizacionOp = "eventosSignificativos"
	OpMensajesServicios          SincronizacionOp = "mensajesServicios"
	OpActividades                SincronizacionOp = "actividades"
	OpProductosServicios         SincronizacionOp = "productosServicios"
	OpLeyendasFactura            SincronizacionOp = "leyendasFactura"
	OpActividadesDocumentoSector SincronizacionOp = "actividadesDocumentoSector"
	OpFechaHora                  SincronizacionOp = "fechaHora"
	OpVerificarComunicacion      SincronizacionOp = "verificarComunicacion"
)

// SincronizacionOperations es el listado oficial de operaciones de sincronización
// expuestas por el SDK go-siat. Orden de definición del SDK.
var SincronizacionOperations = []SincronizacionOp{
	OpTipoPuntoVenta,
	OpTipoMoneda,
	OpTipoMetodoPago,
	OpTipoDocumentoIdentidad,
	OpTipoEmision,
	OpTiposFactura,
	OpTipoHabitacion,
	OpTipoDocumentoSector,
	OpUnidadMedida,
	OpMotivoAnulacion,
	OpPaisOrigen,
	OpEventosSignificativos,
	OpMensajesServicios,
	OpActividades,
	OpProductosServicios,
	OpLeyendasFactura,
	OpActividadesDocumentoSector,
	OpFechaHora,
	OpVerificarComunicacion,
}

// ParseSincronizacionOp convierte un nombre de operación en su constante tipada.
func ParseSincronizacionOp(raw string) (SincronizacionOp, bool) {
	op := SincronizacionOp(strings.TrimSpace(raw))
	for _, known := range SincronizacionOperations {
		if known == op {
			return op, true
		}
	}
	return "", false
}

// SolicitudSincronizacion son los datos por-solicitud para sincronizar un
// catálogo contra el SIAT. NIT, codigoSistema y codigoAmbiente se inyectan por
// empresa vía config dinámica (igual que CUIS/CUFD).
type SolicitudSincronizacion struct {
	CodigoAmbiente   int    `json:"codigoAmbiente"`
	CodigoSistema    string `json:"codigoSistema"`
	Nit              string `json:"nit"`
	CodigoSucursal   int    `json:"codigoSucursal"`
	CodigoPuntoVenta int    `json:"codigoPuntoVenta"`
	Cuis             string `json:"cuis"`
}

func (s SolicitudSincronizacion) Validate() error {
	if s.CodigoAmbiente != 1 && s.CodigoAmbiente != 2 {
		return fmt.Errorf("siat solicitud sincronizacion: codigoAmbiente inválido")
	}
	if strings.TrimSpace(s.CodigoSistema) == "" {
		return fmt.Errorf("siat solicitud sincronizacion: codigoSistema es obligatorio")
	}
	if strings.TrimSpace(s.Nit) == "" {
		return fmt.Errorf("siat solicitud sincronizacion: nit es obligatorio")
	}
	if s.CodigoSucursal < 0 {
		return fmt.Errorf("siat solicitud sincronizacion: codigoSucursal debe ser >= 0")
	}
	if s.CodigoPuntoVenta < 0 {
		return fmt.Errorf("siat solicitud sincronizacion: codigoPuntoVenta debe ser >= 0")
	}
	if strings.TrimSpace(s.Cuis) == "" {
		return fmt.Errorf("siat solicitud sincronizacion: cuis es obligatorio")
	}
	return nil
}

// ParametricaDto es un elemento de un catálogo paramétrico (código + descripción).
type ParametricaDto struct {
	CodigoClasificador int    `json:"codigoClasificador"`
	Descripcion        string `json:"descripcion"`
}

type SinProductDto struct {
	CodigoProductoSin int64  `json:"codigoProductoSin"`
	CodigoActividad   int64  `json:"codigoActividad"`
	Descripcion       string `json:"descripcion"`
}

// ActividadDto es una actividad económica del catálogo CAEB (sincronizarActividades).
type ActividadDto struct {
	CodigoCaeb    string `json:"codigoCaeb"`
	Descripcion   string `json:"descripcion"`
	TipoActividad string `json:"tipoActividad"`
}

// LeyendaDto es una leyenda oficial asociada a una actividad económica
// (sincronizarListaLeyendasFactura).
type LeyendaDto struct {
	CodigoActividad    string `json:"codigoActividad"`
	DescripcionLeyenda string `json:"descripcionLeyenda"`
}

// ActividadDocSectorDto es la relación entre una actividad económica y un
// documento-sector (sincronizarListaActividadesDocumentoSector).
type ActividadDocSectorDto struct {
	CodigoActividad       string `json:"codigoActividad"`
	CodigoDocumentoSector int    `json:"codigoDocumentoSector"`
	TipoDocumentoSector   string `json:"tipoDocumentoSector"`
}

// RespuestaSincronizacion es la respuesta normalizada de una sincronización.
// Los catálogos complejos (actividades, productos, leyendas, relación
// actividad-documento sector) se transportan con todos sus campos; las
// paramétricas simples solo tienen codigoClasificador + descripcion.
type RespuestaSincronizacion struct {
	Transaccion          bool                    `json:"transaccion"`
	FechaHora            time.Time               `json:"fechaHora,omitempty"`
	Codigos              []ParametricaDto        `json:"codigos,omitempty"`
	Productos            []SinProductDto         `json:"productos,omitempty"`
	Actividades          []ActividadDto          `json:"actividades,omitempty"`
	Leyendas             []LeyendaDto            `json:"leyendas,omitempty"`
	ActividadesDocSector []ActividadDocSectorDto `json:"actividadesDocSector,omitempty"`
	Mensajes             []Mensaje               `json:"mensajes,omitempty"`
}

// Sincronizar ejecuta la operación de sincronización indicada contra el SIAT
// usando el SDK go-siat.
//
// Nota: las respuestas de sincronización del SDK no incluyen mensajesList y no
// implementan common.Result, por lo que goSiat.Verify no aplica; solo se detecta
// Transaccion=false (sin el código de error específico del SIAT).
func (s *Service) Sincronizar(ctx context.Context, req SolicitudSincronizacion, op SincronizacionOp) (*RespuestaSincronizacion, error) {
	if s == nil || s.sdk == nil {
		return nil, fmt.Errorf("siat sincronizar: servicio SIAT no inicializado")
	}
	// The recovery probe has no catalog request payload and runs before CUIS
	// renewal. Its SDK client already contains the configured system identity.
	if op == OpVerificarComunicacion {
		return s.sincronizarVerificarComunicacion(ctx)
	}
	// Resolve the provider's identity before validating catalog requests, just
	// as CUIS/CUFD do. Callers cannot replace it with a different identity.
	if err := applyIdentityValues(s.sdk.Config(), &req.CodigoAmbiente, &req.CodigoSistema, &req.Nit); err != nil {
		return nil, err
	}
	if err := req.Validate(); err != nil {
		return nil, err
	}

	switch op {
	case OpActividades:
		return s.sincronizarActividades(ctx, req)
	case OpProductosServicios:
		return s.sincronizarProductosServicios(ctx, req)
	case OpLeyendasFactura:
		return s.sincronizarLeyendasFactura(ctx, req)
	case OpActividadesDocumentoSector:
		return s.sincronizarActividadesDocumentoSector(ctx, req)
	case OpFechaHora:
		return s.sincronizarFechaHora(ctx, req)
	case OpTipoPuntoVenta, OpTipoMoneda, OpTipoMetodoPago, OpTipoDocumentoIdentidad,
		OpTipoEmision, OpTiposFactura, OpTipoHabitacion, OpTipoDocumentoSector,
		OpUnidadMedida, OpMotivoAnulacion, OpPaisOrigen, OpEventosSignificativos,
		OpMensajesServicios:
		return s.sincronizarParametrica(ctx, req, op)
	}

	return nil, fmt.Errorf("siat sincronizar: operación desconocida %q", op)
}

// sincronizarParametrica cubre las 13 operaciones paramétricas simples que
// devuelven RespuestaListaParametricas (codigoClasificador + descripcion).
func (s *Service) sincronizarParametrica(ctx context.Context, req SolicitudSincronizacion, op SincronizacionOp) (*RespuestaSincronizacion, error) {
	var (
		resp any
		err  error
	)

	ctx = withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit)

	switch op {
	case OpTipoPuntoVenta:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoPuntoVenta(ctx, models.NewSincronizarParametricaTipoPuntoVentaBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTipoMoneda:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoMoneda(ctx, models.NewSincronizarParametricaTipoMonedaBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTipoMetodoPago:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoMetodoPago(ctx, models.NewSincronizarParametricaTipoMetodoPagoBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTipoDocumentoIdentidad:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoDocumentoIdentidad(ctx, models.NewSincronizarParametricaTipoDocumentoIdentidadBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTipoEmision:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoEmision(ctx, models.NewSincronizarParametricaTipoEmisionBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTiposFactura:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTiposFactura(ctx, models.NewSincronizarParametricaTiposFacturaBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTipoHabitacion:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoHabitacion(ctx, models.NewSincronizarParametricaTipoHabitacionBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpTipoDocumentoSector:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaTipoDocumentoSector(ctx, models.NewSincronizarParametricaTipoDocumentoSectorBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpUnidadMedida:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaUnidadMedida(ctx, models.NewSincronizarParametricaUnidadMedidaBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpMotivoAnulacion:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaMotivoAnulacion(ctx, models.NewSincronizarParametricaMotivoAnulacionBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpPaisOrigen:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaPaisOrigen(ctx, models.NewSincronizarParametricaPaisOrigenBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpEventosSignificativos:
		resp, err = s.sdk.Sincronizacion().SincronizarParametricaEventosSignificativos(ctx, models.NewSincronizarParametricaEventosSignificativosBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	case OpMensajesServicios:
		resp, err = s.sdk.Sincronizacion().SincronizarListaMensajesServicios(ctx, models.NewSincronizarListaMensajesServiciosBuilder().
			WithCodigoSucursal(req.CodigoSucursal).WithCodigoPuntoVenta(req.CodigoPuntoVenta).WithCuis(req.Cuis).Build())
	}
	if err != nil {
		return nil, synchronizationCallError(op, resp, err)
	}

	return toRespuestaParametrica(op, resp)
}

// toRespuestaParametrica normaliza una RespuestaListaParametricas del SDK. Se
// usa reflexión porque el tipo concreto vive en un paquete interno del SDK.
func toRespuestaParametrica(op SincronizacionOp, resp any) (*RespuestaSincronizacion, error) {
	if err := synchronizationResponseError(op, resp); err != nil {
		return nil, err
	}
	v := reflect.ValueOf(resp)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() {
		return nil, fmt.Errorf("siat sincronizar %s: respuesta vacía", op)
	}

	// Navegar EnvelopeResponse.Body.Content.RespuestaListaParametricas.
	if fBody := v.FieldByName("Body"); fBody.IsValid() {
		if fContent := fBody.FieldByName("Content"); fContent.IsValid() {
			if fResp := fContent.FieldByName("RespuestaListaParametricas"); fResp.IsValid() {
				v = fResp
			}
		}
	}

	fTrans := v.FieldByName("Transaccion")
	fLista := v.FieldByName("ListaCodigos")
	if !fTrans.IsValid() {
		return nil, fmt.Errorf("siat sincronizar %s: respuesta inesperada", op)
	}
	transaccion := fTrans.Bool()
	if !transaccion {
		return nil, errSincronizacionRechazada(op)
	}
	return &RespuestaSincronizacion{
		Transaccion: transaccion,
		Codigos:     toParametricas(fLista),
	}, nil
}

// toParametricas convierte una lista de codigos del SDK (codigoClasificador +
// descripcion) en DTOs propios mediante reflexión.
func toParametricas(list reflect.Value) []ParametricaDto {
	if !list.IsValid() || list.Kind() != reflect.Slice {
		return nil
	}
	out := make([]ParametricaDto, 0, list.Len())
	for i := 0; i < list.Len(); i++ {
		elem := list.Index(i)
		if elem.Kind() == reflect.Pointer {
			elem = elem.Elem()
		}
		var p ParametricaDto
		if f := elem.FieldByName("CodigoClasificador"); f.IsValid() {
			p.CodigoClasificador = int(f.Uint())
		}
		if f := elem.FieldByName("Descripcion"); f.IsValid() {
			p.Descripcion = f.String()
		}
		out = append(out, p)
	}
	return out
}

// sincronizarActividades baja el catálogo de actividades económicas (codigoCaeb).
func (s *Service) sincronizarActividades(ctx context.Context, req SolicitudSincronizacion) (*RespuestaSincronizacion, error) {
	request := models.NewSincronizarActividadesBuilder().
		WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).
		WithCuis(req.Cuis).
		Build()
	ctx = withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit)

	resp, err := s.sdk.Sincronizacion().SincronizarActividades(ctx, request)
	if err != nil {
		return nil, synchronizationCallError(OpActividades, resp, err)
	}
	if err := synchronizationResponseError(OpActividades, resp); err != nil {
		return nil, err
	}
	r := resp.Body.Content.RespuestaListaActividades
	if !r.Transaccion {
		return nil, errSincronizacionRechazada(OpActividades)
	}
	out := make([]ParametricaDto, 0, len(r.ListaActividades))
	actividades := make([]ActividadDto, 0, len(r.ListaActividades))
	for _, a := range r.ListaActividades {
		out = append(out, ParametricaDto{
			CodigoClasificador: parseCodigoInt(a.CodigoCaeb),
			Descripcion:        a.Descripcion,
		})
		actividades = append(actividades, ActividadDto{
			CodigoCaeb:    a.CodigoCaeb,
			Descripcion:   a.Descripcion,
			TipoActividad: a.TipoActividad,
		})
	}
	return &RespuestaSincronizacion{Transaccion: r.Transaccion, Codigos: out, Actividades: actividades}, nil
}

// sincronizarProductosServicios baja el catálogo de productos y servicios homologados.
func (s *Service) sincronizarProductosServicios(ctx context.Context, req SolicitudSincronizacion) (*RespuestaSincronizacion, error) {
	request := models.NewSincronizarListaProductosServiciosBuilder().
		WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).
		WithCuis(req.Cuis).
		Build()
	ctx = withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit)

	resp, err := s.sdk.Sincronizacion().SincronizarListaProductosServicios(ctx, request)
	if err != nil {
		return nil, synchronizationCallError(OpProductosServicios, resp, err)
	}
	if err := synchronizationResponseError(OpProductosServicios, resp); err != nil {
		return nil, err
	}
	r := resp.Body.Content.RespuestaListaProductos
	if !r.Transaccion {
		return nil, errSincronizacionRechazada(OpProductosServicios)
	}
	out := make([]ParametricaDto, 0, len(r.ListaCodigos))
	productos := make([]SinProductDto, 0, len(r.ListaCodigos))
	for _, p := range r.ListaCodigos {
		productos = append(productos, SinProductDto{CodigoProductoSin: int64(p.CodigoProducto), CodigoActividad: int64(p.CodigoActividad), Descripcion: p.DescripcionProducto})
		out = append(out, ParametricaDto{
			CodigoClasificador: int(p.CodigoProducto),
			Descripcion:        p.DescripcionProducto,
		})
	}
	return &RespuestaSincronizacion{Transaccion: r.Transaccion, Codigos: out, Productos: productos}, nil
}

// sincronizarLeyendasFactura baja las leyendas asociadas a actividades económicas.
func (s *Service) sincronizarLeyendasFactura(ctx context.Context, req SolicitudSincronizacion) (*RespuestaSincronizacion, error) {
	request := models.NewSincronizarListaLeyendasFacturaBuilder().
		WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).
		WithCuis(req.Cuis).
		Build()
	ctx = withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit)

	resp, err := s.sdk.Sincronizacion().SincronizarListaLeyendasFactura(ctx, request)
	if err != nil {
		return nil, synchronizationCallError(OpLeyendasFactura, resp, err)
	}
	if err := synchronizationResponseError(OpLeyendasFactura, resp); err != nil {
		return nil, err
	}
	r := resp.Body.Content.RespuestaListaParametricasLeyendas
	if !r.Transaccion {
		return nil, errSincronizacionRechazada(OpLeyendasFactura)
	}
	var out []ParametricaDto
	var leyendas []LeyendaDto
	if r.ListaLeyendas != nil {
		out = make([]ParametricaDto, 0, len(*r.ListaLeyendas))
		leyendas = make([]LeyendaDto, 0, len(*r.ListaLeyendas))
		for _, l := range *r.ListaLeyendas {
			out = append(out, ParametricaDto{
				CodigoClasificador: parseCodigoInt(l.CodigoActividad),
				Descripcion:        l.CodigoActividad + ": " + l.DescripcionLeyenda,
			})
			leyendas = append(leyendas, LeyendaDto{
				CodigoActividad:    l.CodigoActividad,
				DescripcionLeyenda: l.DescripcionLeyenda,
			})
		}
	}
	return &RespuestaSincronizacion{Transaccion: r.Transaccion, Codigos: out, Leyendas: leyendas}, nil
}

// sincronizarActividadesDocumentoSector baja la relación actividad/documento sector.
func (s *Service) sincronizarActividadesDocumentoSector(ctx context.Context, req SolicitudSincronizacion) (*RespuestaSincronizacion, error) {
	request := models.NewSincronizarListaActividadesDocumentoSectorBuilder().
		WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).
		WithCuis(req.Cuis).
		Build()
	ctx = withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit)

	resp, err := s.sdk.Sincronizacion().SincronizarListaActividadesDocumentoSector(ctx, request)
	if err != nil {
		return nil, synchronizationCallError(OpActividadesDocumentoSector, resp, err)
	}
	if err := synchronizationResponseError(OpActividadesDocumentoSector, resp); err != nil {
		return nil, err
	}
	r := resp.Body.Content.RespuestaListaActividadesDocumentoSector
	if !r.Transaccion {
		return nil, errSincronizacionRechazada(OpActividadesDocumentoSector)
	}
	out := make([]ParametricaDto, 0, len(r.ListaActividadesDocumentoSector))
	relaciones := make([]ActividadDocSectorDto, 0, len(r.ListaActividadesDocumentoSector))
	for _, a := range r.ListaActividadesDocumentoSector {
		out = append(out, ParametricaDto{
			CodigoClasificador: int(a.CodigoDocumentoSector),
			Descripcion:        a.CodigoActividad + "|" + a.TipoDocumentoSector,
		})
		relaciones = append(relaciones, ActividadDocSectorDto{
			CodigoActividad:       a.CodigoActividad,
			CodigoDocumentoSector: int(a.CodigoDocumentoSector),
			TipoDocumentoSector:   a.TipoDocumentoSector,
		})
	}
	return &RespuestaSincronizacion{Transaccion: r.Transaccion, Codigos: out, ActividadesDocSector: relaciones}, nil
}

// sincronizarFechaHora obtiene la fecha y hora oficial del servidor del SIAT.
func (s *Service) sincronizarFechaHora(ctx context.Context, req SolicitudSincronizacion) (*RespuestaSincronizacion, error) {
	request := models.NewSincronizarFechaHoraBuilder().
		WithCodigoSucursal(req.CodigoSucursal).
		WithCodigoPuntoVenta(req.CodigoPuntoVenta).
		WithCuis(req.Cuis).
		Build()
	ctx = withDynamicConfig(ctx, s.sdk.Config(), req.CodigoAmbiente, req.CodigoSistema, req.Nit)

	resp, err := s.sdk.Sincronizacion().SincronizarFechaHora(ctx, request)
	if err != nil {
		return nil, synchronizationCallError(OpFechaHora, resp, err)
	}
	if err := synchronizationResponseError(OpFechaHora, resp); err != nil {
		return nil, err
	}
	r := resp.Body.Content.RespuestaFechaHora
	if !r.Transaccion {
		return nil, errSincronizacionRechazada(OpFechaHora)
	}
	return &RespuestaSincronizacion{Transaccion: r.Transaccion, FechaHora: r.FechaHora.ToTime()}, nil
}

// sincronizarVerificarComunicacion comprueba la conectividad con el SIAT.
func (s *Service) sincronizarVerificarComunicacion(ctx context.Context) (*RespuestaSincronizacion, error) {
	request := models.NewVerificarComunicacionSincronizacionBuilder().Build()
	resp, err := s.sdk.Sincronizacion().VerificarComunicacion(ctx, request)
	if err != nil {
		return nil, synchronizationCallError(OpVerificarComunicacion, resp, err)
	}
	if err := synchronizationResponseError(OpVerificarComunicacion, resp); err != nil {
		return nil, err
	}
	r := resp.Body.Content.Return
	if !r.Transaccion {
		return nil, errSincronizacionRechazada(OpVerificarComunicacion)
	}
	return &RespuestaSincronizacion{Transaccion: r.Transaccion, Mensajes: toMensajes(r.MensajesList)}, nil
}

func errSincronizacionRechazada(op SincronizacionOp) error {
	return &domain.OperationError{Cause: &domain.SiatRejectionError{Operation: string(op)}, Reason: "SIAT_SYNC_REJECTED", Operation: string(op), Message: fmt.Sprintf("El SIAT rechazó la sincronización de %s. La respuesta del servicio no incluye un código ni una descripción del motivo.", op), Action: "Verifique la vigencia de las credenciales, el CUIS y la configuración de ambiente y sistema. Conserve la referencia de diagnóstico; la causa específica no fue informada por el SIAT."}
}

func parseCodigoInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}

// synchronizationCallError conserva el diagnóstico específico del SOAP Fault
// (p.ej. token delegado rechazado) cuando el SDK devuelve el sobre junto con
// el error de la llamada.
func synchronizationCallError(op SincronizacionOp, resp any, err error) error {
	if v := reflect.ValueOf(resp); v.Kind() == reflect.Pointer && !v.IsNil() {
		if faultErr := synchronizationResponseError(op, resp); faultErr != nil {
			return faultErr
		}
	}
	return fmt.Errorf("siat sincronizar %s: %w", op, err)
}

// Versiones anteriores del SDK devolvían el sobre con Body.Fault y error nil,
// incluso en HTTP 500. Se inspecciona antes de leer un Content vacío.
func synchronizationResponseError(op SincronizacionOp, resp any) error {
	v := reflect.ValueOf(resp)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Struct {
		return fmt.Errorf("siat sincronizar %s: respuesta vacía", op)
	}
	body := v.FieldByName("Body")
	if !body.IsValid() || body.Kind() != reflect.Struct {
		return fmt.Errorf("siat sincronizar %s: respuesta inesperada", op)
	}
	fault := body.FieldByName("Fault")
	if !fault.IsValid() || fault.Kind() != reflect.Pointer || fault.IsNil() {
		return nil
	}
	cause, ok := fault.Interface().(error)
	if !ok {
		return fmt.Errorf("siat sincronizar %s: SOAP Fault inesperado", op)
	}
	text := fault.Elem().FieldByName("FaultString")
	if text.IsValid() && strings.EqualFold(strings.TrimSpace(text.String()), "API KEY NO VALIDO") {
		return &domain.OperationError{Cause: goSiat.NewAuthError(cause.Error()), Reason: "SIAT_AUTH_REJECTED", Operation: string(op), Field: "tokenDelegado",
			Message: fmt.Sprintf("El SIAT rechazó el token delegado al sincronizar %s: API KEY NO VALIDO.", op),
			Action:  "Actualice el token delegado de la empresa con uno válido para el ambiente y sistema configurados en el SIN y vuelva a sincronizar."}
	}
	return &domain.OperationError{Cause: goSiat.NewSiatError(0, cause.Error()), Reason: "SIAT_SYNC_SOAP_FAULT", Operation: string(op),
		Message: fmt.Sprintf("El servicio de sincronización del SIAT devolvió un error SOAP al consultar %s.", op),
		Action:  "Conserve la referencia de diagnóstico para revisar el error del servicio antes de repetir la sincronización."}
}
