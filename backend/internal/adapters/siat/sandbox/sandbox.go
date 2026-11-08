// Package sandbox simula el servicio fiscal sin contactar al SIAT.
package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/adapters/siat/batch"
	"github.com/brandsrx/supay/internal/adapters/siat/single"
	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
)

// FiscalService simula el servicio fiscal con estado aislado por espacio.
type FiscalService struct {
	owner      string
	store      ports.SandboxStore
	serializer ports.DocumentSerializer
	scenario   string
}

// NewFiscalService crea una instancia del sandbox.
func NewFiscalService() *FiscalService {
	return NewWorkspaceService("", nil, nil, "")
}

var _ ports.FiscalService = (*FiscalService)(nil)
var _ ports.OfflineFiscalService = (*FiscalService)(nil)

func (s *FiscalService) nextCode(prefix string) string {
	return prefix + "-" + strings.ReplaceAll(uuid.NewString(), "-", "")
}

func (s *FiscalService) Emit(ctx context.Context, doc ports.FiscalDocument) (ports.FiscalResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.FiscalResult{}, err
	}
	if s.scenario == "unavailable" {
		return ports.FiscalResult{}, context.DeadlineExceeded
	}
	result, err := s.prepare(ctx, doc, 1)
	if err != nil {
		return result, err
	}
	result.Transaccion, result.CodigoEstado = true, 908
	result.CodigoRecepcion = s.nextCode("FAKE-RCP")
	result.Mensajes = []ports.FiscalMessage{{Codigo: 908, Descripcion: "RECEPCION VALIDADA (sandbox)"}}
	if s.scenario == "rejected" {
		result.Transaccion = false
		result.CodigoEstado = 902
		result.Mensajes = []ports.FiscalMessage{{Codigo: 902, Descripcion: "RECHAZO SIMULADO: escenario configurado en el sandbox"}}
	}
	if err := s.store.PutSandboxRecord(ctx, s.owner, "document", result.Cuf, ports.SandboxRecord{State: result.CodigoEstado, Receipt: result.CodigoRecepcion}); err != nil {
		return ports.FiscalResult{}, err
	}
	record, err := s.store.GetSandboxRecord(ctx, s.owner, "document", result.Cuf)
	if err != nil {
		return ports.FiscalResult{}, err
	}
	result.CodigoRecepcion = record.Receipt
	result.CodigoEstado = record.State
	result.Transaccion = record.State == 908
	return result, nil
}

func (s *FiscalService) PrepareEmission(ctx context.Context, doc ports.FiscalDocument) (ports.FiscalResult, error) {
	return s.prepare(ctx, doc, 1)
}
func (s *FiscalService) DispatchEmission(ctx context.Context, doc ports.FiscalDocument, r ports.FiscalResult) (ports.FiscalResult, error) {
	doc.Cuf, doc.XML = r.Cuf, r.Xml
	return s.Emit(ctx, doc)
}
func (s *FiscalService) PrepareOffline(ctx context.Context, doc ports.FiscalDocument) (ports.FiscalResult, error) {
	return s.prepare(ctx, doc, 2)
}
func (s *FiscalService) prepare(ctx context.Context, doc ports.FiscalDocument, emission int) (ports.FiscalResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.FiscalResult{}, err
	}
	if s.serializer != nil && doc.XML == "" {
		return (single.Preparer{Serializer: s.serializer, Signer: s, Packer: batch.Packer{}}).Prepare(ctx, doc, emission)
	}
	cuf := doc.Cuf
	if cuf == "" {
		cuf = s.nextCode("FAKE-CUF")
	}
	payload := doc.XML
	if payload == "" {
		data, err := xml.Marshal(struct {
			XMLName xml.Name `xml:"facturaSandbox"`
			Cuf     string   `xml:"cabecera>cuf"`
			Nit     string   `xml:"cabecera>nitEmisor"`
			Numero  int64    `xml:"cabecera>numeroFactura"`
			Total   float64  `xml:"cabecera>montoTotal"`
		}{Cuf: cuf, Nit: doc.Nit, Numero: doc.NumeroFactura, Total: doc.MontoTotal})
		if err != nil {
			return ports.FiscalResult{}, err
		}
		payload = string(data)
	}
	archive, hash, err := compress([]byte(payload))
	if err != nil {
		return ports.FiscalResult{}, err
	}
	return ports.FiscalResult{Cuf: cuf, Xml: payload, XmlHash: hash, Archivo: archive}, nil
}

func (s *FiscalService) VerifyStatus(ctx context.Context, query ports.FiscalDocumentQuery) (ports.FiscalDocumentResult, error) {
	record, err := s.store.GetSandboxRecord(ctx, s.owner, "document", query.Cuf)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return documentResult(ports.SandboxRecord{}, 902), nil
		}
		return ports.FiscalDocumentResult{}, err
	}
	return documentResult(record, 0), nil
}
func (s *FiscalService) Annul(ctx context.Context, q ports.FiscalDocumentQuery, motive int) (ports.FiscalDocumentResult, error) {
	if motive < 1 || motive > 3 {
		return documentResult(ports.SandboxRecord{}, 902), nil
	}
	return s.transition(ctx, q, 908, 905, 905)
}
func (s *FiscalService) RevertAnnul(ctx context.Context, q ports.FiscalDocumentQuery) (ports.FiscalDocumentResult, error) {
	return s.transition(ctx, q, 905, 908, 907)
}

func (s *FiscalService) RequestCUIS(ctx context.Context, req ports.CredentialRequest) (ports.CuisResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.CuisResult{}, err
	}
	return ports.CuisResult{
		Codigo:        s.nextCode("FAKE-CUIS"),
		FechaVigencia: time.Now().Add(30 * 24 * time.Hour),
		Transaccion:   true,
		Mensajes:      []ports.FiscalMessage{{Codigo: 980, Descripcion: "CUIS generado (sandbox)"}},
	}, nil
}

func (s *FiscalService) RequestCUFD(ctx context.Context, req ports.CredentialRequest) (ports.CufdResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.CufdResult{}, err
	}
	if strings.TrimSpace(req.Cuis) == "" {
		return ports.CufdResult{}, domain.NewBadRequestError("sandbox: solicite un CUIS antes del CUFD")
	}
	return ports.CufdResult{
		Codigo:        s.nextCode("FAKE-CUFD"),
		CodigoControl: strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:16]),
		Direccion:     "FAKE DIRECCION (sandbox)",
		FechaVigencia: time.Now().Add(24 * time.Hour),
		Transaccion:   true,
		Mensajes:      []ports.FiscalMessage{{Codigo: 920, Descripcion: "CUFD generado (sandbox)"}},
	}, nil
}

func (s *FiscalService) RegisterSignificantEvent(ctx context.Context, ev ports.FiscalEvent) (ports.FiscalEventResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.FiscalEventResult{}, err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(900000000000000000))
	if err != nil {
		return ports.FiscalEventResult{}, err
	}
	n.Add(n, big.NewInt(1))

	return ports.FiscalEventResult{
		Transaccion:     true,
		CodigoRecepcion: n.String(),
		Mensajes:        []ports.FiscalMessage{{Codigo: 1, Descripcion: "Evento registrado (sandbox)"}},
	}, nil
}

func (s *FiscalService) SendPackage(ctx context.Context, pkg ports.FiscalPackage) (ports.FiscalPackageResult, error) {
	if pkg.Prepared == nil {
		var err error
		pkg, err = s.PreparePackage(ctx, pkg)
		if err != nil {
			return ports.FiscalPackageResult{}, err
		}
	}
	return s.sendPrepared(ctx, pkg.Prepared, false)
}
func (s *FiscalService) ValidatePackage(ctx context.Context, pkg ports.FiscalPackage, receipt string) (ports.FiscalPackageResult, error) {
	return s.validateBatch(ctx, "package", receipt)
}
func (s *FiscalService) SendBulk(ctx context.Context, bulk ports.FiscalBulk) (ports.FiscalPackageResult, error) {
	if bulk.Prepared == nil {
		var err error
		bulk, err = s.PrepareBulk(ctx, bulk)
		if err != nil {
			return ports.FiscalPackageResult{}, err
		}
	}
	return s.sendPrepared(ctx, bulk.Prepared, true)
}
func (s *FiscalService) ValidateBulk(ctx context.Context, bulk ports.FiscalBulk, receipt string) (ports.FiscalPackageResult, error) {
	return s.validateBatch(ctx, "bulk", receipt)
}
func (s *FiscalService) packageResult(count int) ports.FiscalPackageResult {
	return ports.FiscalPackageResult{Transaccion: true, CodigoEstado: 901, CodigoRecepcion: s.nextCode("FAKE-PKG"), CantidadFacturas: count, Mensajes: []ports.FiscalMessage{{Codigo: 901, Descripcion: "RECEPCION DE PAQUETE (sandbox)"}}}
}
func (s *FiscalService) validateBatch(ctx context.Context, kind, receipt string) (ports.FiscalPackageResult, error) {
	record, err := s.store.GetSandboxRecord(ctx, s.owner, kind, receipt)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ports.FiscalPackageResult{CodigoEstado: 902, Mensajes: []ports.FiscalMessage{{Codigo: 902, Descripcion: "Recepción inexistente en este sandbox"}}}, nil
		}
		return ports.FiscalPackageResult{}, err
	}
	code := 908
	if s.scenario == "rejected" {
		code = 902
	}
	if record.State == 901 {
		record, err = s.store.TransitionSandboxRecord(ctx, s.owner, kind, receipt, 901, code)
		if err != nil {
			return ports.FiscalPackageResult{}, err
		}
	}
	for _, cuf := range record.Cufs {
		if err := s.store.PutSandboxRecord(ctx, s.owner, "document", cuf, ports.SandboxRecord{State: record.State, Receipt: receipt}); err != nil {
			return ports.FiscalPackageResult{}, err
		}
	}
	return ports.FiscalPackageResult{Transaccion: record.State == 908, CodigoEstado: record.State, CodigoRecepcion: receipt, CantidadFacturas: record.Count, Cufs: record.Cufs, Mensajes: []ports.FiscalMessage{{Codigo: record.State, Descripcion: "VALIDACION DE PAQUETE (sandbox)"}}}, nil
}

func (s *FiscalService) SendPurchases(ctx context.Context, p ports.FiscalPurchase) (ports.FiscalPurchaseResult, error) {
	return ports.FiscalPurchaseResult{
		Transaccion:     true,
		CodigoEstado:    908,
		CodigoRecepcion: s.nextCode("FAKE-CMP"),
		Mensajes:        []ports.FiscalMessage{{Codigo: 908, Descripcion: "COMPRAS REGISTRADAS (sandbox)"}},
	}, nil
}

func (s *FiscalService) SignXML(ctx context.Context, req ports.FiscalSignRequest) (ports.FiscalSignResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.FiscalSignResult{}, err
	}
	if err := xml.Unmarshal([]byte(req.Xml), new(any)); err != nil {
		return ports.FiscalSignResult{}, fmt.Errorf("sandbox: XML inválido: %w", err)
	}
	signed := "<!-- SANDBOX: firma simulada, sin validez fiscal -->" + req.Xml
	archive, hash, err := compress([]byte(signed))
	if err != nil {
		return ports.FiscalSignResult{}, err
	}
	return ports.FiscalSignResult{XmlFirmado: signed, Archivo: archive, HashArchivo: hash, Firma: "SIMULADA"}, nil
}

func (s *FiscalService) EmitAdjustment(ctx context.Context, adj ports.FiscalAdjustment) (ports.FiscalAdjustmentResult, error) {
	if s.serializer != nil {
		if strings.TrimSpace(adj.CufFacturaOriginal) == "" || strings.TrimSpace(adj.Motivo) == "" || (adj.TipoNota != 1 && adj.TipoNota != 2) {
			return ports.FiscalAdjustmentResult{}, domain.NewBadRequestError("sandbox: CUF original, motivo y tipo de nota (1 o 2) son obligatorios")
		}
		original, err := s.VerifyStatus(ctx, ports.FiscalDocumentQuery{Cuf: adj.CufFacturaOriginal})
		if err != nil {
			return ports.FiscalAdjustmentResult{}, err
		}
		if !original.Transaccion || original.CodigoEstado != 908 {
			return ports.FiscalAdjustmentResult{CodigoEstado: 902, Mensajes: []ports.FiscalMessage{{Codigo: 902, Descripcion: "Factura original no válida en este sandbox"}}}, nil
		}
	}
	// The adjustment and document ports deliberately share their fiscal JSON fields.
	raw, err := json.Marshal(adj)
	if err != nil {
		return ports.FiscalAdjustmentResult{}, err
	}
	var doc ports.FiscalDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ports.FiscalAdjustmentResult{}, err
	}
	if doc.CodigoDocumentoSector == 0 {
		doc.CodigoDocumentoSector = 24
	}
	doc.DatosSector, err = json.Marshal(map[string]any{"numero_autorizacion_cuf": adj.CufFacturaOriginal, "fecha_emision_factura": adj.FechaEmision.Format("2006-01-02"), "monto_total_original": adj.MontoTotal, "monto_total_devuelto": adj.MontoTotal, "monto_efectivo_credito_debito": adj.MontoTotal})
	if err != nil {
		return ports.FiscalAdjustmentResult{}, err
	}
	r, err := s.Emit(ctx, doc)
	return ports.FiscalAdjustmentResult{Transaccion: r.Transaccion, CodigoEstado: r.CodigoEstado, CodigoRecepcion: r.CodigoRecepcion, Mensajes: r.Mensajes, Cuf: r.Cuf, Xml: r.Xml, XmlHash: r.XmlHash}, err
}

func (s *FiscalService) Synchronize(ctx context.Context, req ports.FiscalSyncRequest, op ports.FiscalSyncOperation) (ports.FiscalSyncResult, error) {
	if err := ctx.Err(); err != nil {
		return ports.FiscalSyncResult{}, err
	}
	now := time.Now()
	switch op {
	case ports.OpActividades:
		return ports.FiscalSyncResult{
			Transaccion: true,
			Actividades: []ports.FiscalActivity{
				{CodigoCaeb: "101010", Descripcion: "ACTIVIDAD SANDBOX", TipoActividad: "PRINCIPAL"},
			},
		}, nil
	case ports.OpProductosServicios:
		return ports.FiscalSyncResult{
			Transaccion: true,
			Productos: []ports.FiscalSinProduct{
				{CodigoProductoSin: 5113100, CodigoActividad: 101010, Descripcion: "PRODUCTO SANDBOX"},
			},
		}, nil
	case ports.OpLeyendasFactura:
		return ports.FiscalSyncResult{
			Transaccion: true,
			Leyendas: []ports.FiscalLegend{
				{CodigoActividad: "101010", DescripcionLeyenda: "Ley N 453 (sandbox)"},
			},
		}, nil
	case ports.OpActividadesDocumentoSector:
		return ports.FiscalSyncResult{
			Transaccion: true,
			ActividadesDocSector: []ports.FiscalActivityDocSector{
				{CodigoActividad: "101010", CodigoDocumentoSector: 1, TipoDocumentoSector: "FCV"},
				{CodigoActividad: "8549100", CodigoDocumentoSector: 11, TipoDocumentoSector: "FSEDU"},
			},
		}, nil
	case ports.OpFechaHora:
		return ports.FiscalSyncResult{Transaccion: true, FechaHora: now}, nil
	case ports.OpVerificarComunicacion:
		return ports.FiscalSyncResult{Transaccion: true}, nil
	default:
		if items, ok := catalogs[op]; ok {
			return ports.FiscalSyncResult{Transaccion: true, Codigos: append([]ports.FiscalParametricItem(nil), items...)}, nil
		}
		if _, ok := ports.ParseFiscalSyncOperation(string(op)); !ok {
			return ports.FiscalSyncResult{}, fmt.Errorf("sandbox: operación de sincronización desconocida: %s", op)
		}
		return ports.FiscalSyncResult{Transaccion: true, Codigos: []ports.FiscalParametricItem{{CodigoClasificador: 1, Descripcion: "Dato de prueba sandbox"}}}, nil
	}
}
