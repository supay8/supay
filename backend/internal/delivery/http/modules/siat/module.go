package siat

import (
	"github.com/go-chi/chi/v5"
)

// Module expone las rutas de operaciones SIAT.
type Module struct {
	h *handler
}

// NewModule construye el módulo SIAT a partir de su usecase y servicio PDF.
func NewModule(siatUC siatService, pdfService pdfGenerator) *Module {
	return &Module{h: newHandler(siatUC, pdfService)}
}

func (m *Module) PathPrefix() string { return "" }

func (m *Module) RegisterRoutes(r chi.Router) {
	r.Post("/setup", m.h.setup)

	r.Route("/siat", func(r chi.Router) {
		r.Post("/setup/{posId}", m.h.setup)
		r.Post("/cuis/{posId}", m.h.solicitarCUIS)
		r.Post("/cufd/{posId}", m.h.solicitarCUFD)
		r.Post("/sincronizar/{posId}", m.h.sincronizar)
		r.Post("/evento-significativo/{posId}", m.h.registrarEventoSignificativo)
		r.Post("/firma/{posId}", m.h.firmarFactura)
		r.Post("/paquete/{posId}", m.h.enviarPaquete)
		r.Post("/paquete/{batchId}/validate", m.h.validarPaquete)
		r.Post("/masiva/{posId}", m.h.enviarMasiva)
		r.Post("/masiva/{batchId}/validate", m.h.validarMasiva)
		r.Post("/compras/{posId}", m.h.enviarCompras)
		r.Post("/documento-ajuste/{posId}", m.h.emitirDocumentoAjuste)
		r.Get("/catalogs", m.h.getCatalog)
		r.Get("/catalogs/{tipo}", m.h.getCatalog)

		// Compatibilidad: los handlers comprueban companyId contra el tenant.
		r.Post("/cuis/{companyId}/{posId}", m.h.solicitarCUIS)
		r.Post("/cufd/{companyId}/{posId}", m.h.solicitarCUFD)
		r.Post("/sincronizar/{companyId}/{posId}", m.h.sincronizar)
		r.Post("/evento-significativo/{companyId}/{posId}", m.h.registrarEventoSignificativo)
		r.Post("/firma/{companyId}/{posId}", m.h.firmarFactura)
		r.Post("/paquete/{companyId}/{posId}", m.h.enviarPaquete)
		r.Post("/masiva/{companyId}/{posId}", m.h.enviarMasiva)
		r.Post("/compras/{companyId}/{posId}", m.h.enviarCompras)
		r.Post("/documento-ajuste/{companyId}/{posId}", m.h.emitirDocumentoAjuste)
		r.Get("/invoice/{invoiceId}/pdf", m.h.downloadPDF)
	})

	// Rutas legadas de catálogos (compatibilidad).
	r.Get("/catalogs/activites-document-sectors", m.h.listActivitesDocumentSectors)
	r.Get("/catalogs/products", m.h.listSinProducts)
	r.Get("/catalogs/readiness", m.h.catalogReadiness)
	r.Get("/catalogs/{companyId}", m.h.getCatalog)
	r.Get("/catalogs/{companyId}/{tipo}", m.h.getCatalog)

	// PDF de factura (también expuesto bajo /invoices por compatibilidad).
	r.Get("/invoices/{id}/pdf", m.h.downloadPDF)
}

// RegisterV1Routes exposes tenant-scoped operations without duplicate company selectors.
func (m *Module) RegisterV1Routes(r chi.Router) {
	r.Post("/setup", m.h.setup)
	r.Route("/siat", func(r chi.Router) {
		r.Get("/batches", m.h.listBatchAudit)
		r.Get("/batches/{batchId}", m.h.getBatchAudit)
		r.Get("/contingencies", m.h.listContingencyAudit)
		r.Get("/contingencies/{eventId}", m.h.getContingencyAudit)
		r.Post("/setup/{posId}", m.h.setup)
		r.Post("/cuis/{posId}", m.h.solicitarCUIS)
		r.Post("/cufd/{posId}", m.h.solicitarCUFD)
		r.Post("/sync/{posId}", m.h.sincronizar)
		r.Post("/events/{posId}", m.h.registrarEventoSignificativo)
		r.Get("/events/{posId}/context", m.h.eventContext)
		r.Post("/sign/{posId}", m.h.firmarFactura)
		r.Post("/packages/{posId}", m.h.enviarPaquete)
		r.Post("/packages/{batchId}/validate", m.h.validarPaquete)
		r.Post("/bulk/{posId}", m.h.enviarMasiva)
		r.Post("/bulk/{batchId}/validate", m.h.validarMasiva)
		r.Post("/purchases/{posId}", m.h.enviarCompras)
		r.Post("/purchases/{posId}/validate", m.h.validarCompras)
		r.Post("/purchases/{posId}/annul", m.h.anularCompra)
		r.Post("/adjustments/{posId}", m.h.emitirDocumentoAjuste)
		r.Get("/catalogs", m.h.getCatalog)
		r.Get("/catalogs/{tipo}", m.h.getCatalog)
	})
}
