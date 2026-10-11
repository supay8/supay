package siat

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brandsrx/supay/internal/ports"
)

func TestComprasLifecycleSOAP(t *testing.T) {
	for _, operation := range []string{"validacionRecepcionPaqueteCompras", "anulacionCompra"} {
		t.Run(operation, func(t *testing.T) {
			var body string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				body = string(raw)
				if r.Header.Get("apiKey") != "TokenApi test-token" {
					t.Error("falta autenticación SIAT")
				}
				w.Header().Set("Content-Type", "application/xml")
				_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><` + operation + `Response><RespuestaServicioFacturacion><transaccion>true</transaccion><codigoEstado>5152</codigoEstado><codigoDescripcion>EN PROCESO</codigoDescripcion><codigoRecepcion>RCV</codigoRecepcion><mensajesList><codigo>2222</codigo><descripcion>Consulta realizada</descripcion></mensajesList></RespuestaServicioFacturacion></` + operation + `Response></soap:Body></soap:Envelope>`))
			}))
			defer server.Close()
			svc := newTestService(t, server.URL)
			query := ports.FiscalPurchaseQuery{CodigoAmbiente: AmbientePruebas, CodigoSistema: "SYS-123", Nit: "1020304050", CodigoSucursal: 2, CodigoPuntoVenta: 7, Cuis: "CUIS-7", Cufd: "CUFD-7", CodigoRecepcion: "RCV"}
			var result *ResultadoCompras
			var err error
			if operation == "validacionRecepcionPaqueteCompras" {
				result, err = svc.ValidarCompras(t.Context(), query)
				if !strings.Contains(body, "<codigoRecepcion>RCV</codigoRecepcion>") {
					t.Error("falta recepción")
				}
			} else {
				result, err = svc.AnularCompra(t.Context(), ports.FiscalPurchaseAnnulment{FiscalPurchaseQuery: query, NroFactura: 123, NitProveedor: 1111111010, CodAutorizacion: "AUTH-1", NroDuiDim: "0"})
				for _, field := range []string{"<nroFactura>123</nroFactura>", "<nitProveedor>1111111010</nitProveedor>", "<codAutorizacion>AUTH-1</codAutorizacion>", "<nroDuiDim>0</nroDuiDim>"} {
					if !strings.Contains(body, field) {
						t.Errorf("falta %s", field)
					}
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			if !result.Transaccion || result.CodigoEstado != 5152 || result.CodigoDescripcion != "EN PROCESO" || result.CodigoRecepcion != "RCV" || len(result.Mensajes) != 1 {
				t.Fatalf("respuesta incorrecta: %+v", result)
			}
			for _, field := range []string{operation, "<codigoAmbiente>2</codigoAmbiente>", "<codigoSistema>SYS-123</codigoSistema>", "<nit>1020304050</nit>", "<codigoSucursal>2</codigoSucursal>", "<codigoPuntoVenta>7</codigoPuntoVenta>", "<cuis>CUIS-7</cuis>", "<cufd>CUFD-7</cufd>"} {
				if !strings.Contains(body, field) {
					t.Errorf("falta %s", field)
				}
			}
		})
	}
}

func TestComprasAceptaDiezDocumentos(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), "<cantidadFacturas>10</cantidadFacturas>") {
			t.Error("cantidad incorrecta")
		}
		_, _ = w.Write([]byte(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><recepcionPaqueteComprasResponse><RespuestaServicioFacturacion><transaccion>true</transaccion><codigoRecepcion>RCV-10</codigoRecepcion></RespuestaServicioFacturacion></recepcionPaqueteComprasResponse></soap:Body></soap:Envelope>`))
	}))
	defer server.Close()
	req := validSolicitudCompras()
	req.CantidadFacturas = 10
	result, err := newTestService(t, server.URL).EnviarCompras(t.Context(), req)
	if err != nil || result.CodigoRecepcion != "RCV-10" {
		t.Fatalf("paquete de 10 rechazado: %+v %v", result, err)
	}
}
