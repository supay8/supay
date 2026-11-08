package sandbox

import "github.com/brandsrx/supay/internal/ports"

// Representative test fixtures, not an authoritative copy of current SIN catalogs.
var catalogs = map[ports.FiscalSyncOperation][]ports.FiscalParametricItem{
	ports.OpTipoMoneda:             {{CodigoClasificador: 1, Descripcion: "BOLIVIANO"}, {CodigoClasificador: 2, Descripcion: "DÓLAR ESTADOUNIDENSE"}},
	ports.OpTipoMetodoPago:         {{CodigoClasificador: 1, Descripcion: "EFECTIVO"}, {CodigoClasificador: 2, Descripcion: "TARJETA"}, {CodigoClasificador: 7, Descripcion: "TRANSFERENCIA BANCARIA"}},
	ports.OpTipoDocumentoIdentidad: {{CodigoClasificador: 1, Descripcion: "CÉDULA DE IDENTIDAD"}, {CodigoClasificador: 2, Descripcion: "CÉDULA DE EXTRANJERO"}, {CodigoClasificador: 3, Descripcion: "PASAPORTE"}, {CodigoClasificador: 4, Descripcion: "OTRO DOCUMENTO"}, {CodigoClasificador: 5, Descripcion: "NIT"}},
	ports.OpUnidadMedida:           {{CodigoClasificador: 58, Descripcion: "UNIDAD (BIENES)"}, {CodigoClasificador: 57, Descripcion: "SERVICIO"}},
	ports.OpMotivoAnulacion:        {{CodigoClasificador: 1, Descripcion: "FACTURA MAL EMITIDA"}, {CodigoClasificador: 2, Descripcion: "NOTA DE CRÉDITO-DÉBITO"}, {CodigoClasificador: 3, Descripcion: "DATOS DE EMISIÓN INCORRECTOS"}},
	ports.OpTipoEmision:            {{CodigoClasificador: 1, Descripcion: "EN LÍNEA"}, {CodigoClasificador: 2, Descripcion: "FUERA DE LÍNEA"}, {CodigoClasificador: 3, Descripcion: "MASIVA"}},
	ports.OpTiposFactura:           {{CodigoClasificador: 1, Descripcion: "FACTURA CON DERECHO A CRÉDITO FISCAL"}, {CodigoClasificador: 2, Descripcion: "FACTURA SIN DERECHO A CRÉDITO FISCAL"}},
	ports.OpTipoPuntoVenta:         {{CodigoClasificador: 1, Descripcion: "COMISIONISTA"}, {CodigoClasificador: 2, Descripcion: "VENTANILLA DE COBRANZA"}},
	ports.OpTipoDocumentoSector:    {{CodigoClasificador: 1, Descripcion: "FACTURA COMPRA VENTA"}, {CodigoClasificador: 11, Descripcion: "SERVICIOS EDUCATIVOS"}},
	ports.OpEventosSignificativos:  {{CodigoClasificador: 1, Descripcion: "CORTE DEL SERVICIO DE INTERNET"}, {CodigoClasificador: 2, Descripcion: "INACCESIBILIDAD AL SERVICIO WEB"}},
}
