package siat

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdjustmentLifecycleSendsModalidad(t *testing.T) {
	operations := []struct {
		name string
		call func(*Service, context.Context, SolicitudDocumento) (*ResultadoDocumento, error)
	}{
		{"anulacionDocumentoAjuste", func(s *Service, ctx context.Context, req SolicitudDocumento) (*ResultadoDocumento, error) {
			return s.AnularFactura(ctx, req, 1)
		}},
		{"reversionAnulacionDocumentoAjuste", (*Service).RevertirAnulacion},
		{"verificacionEstadoDocumentoAjuste", (*Service).VerificarEstado},
	}
	for _, op := range operations {
		for _, modalidad := range []int{ModalidadElectronica, ModalidadComputarizada} {
			t.Run(fmt.Sprintf("%s/modalidad%d", op.name, modalidad), func(t *testing.T) {
				var body string
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					data, _ := io.ReadAll(r.Body)
					body = string(data)
					w.Header().Set("Content-Type", "application/xml")
					fmt.Fprintf(w, `<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/"><soapenv:Body><%sResponse><RespuestaServicioFacturacion><transaccion>true</transaccion><codigoEstado>905</codigoEstado></RespuestaServicioFacturacion></%sResponse></soapenv:Body></soapenv:Envelope>`, op.name, op.name)
				}))
				defer server.Close()
				req := SolicitudDocumento{
					Modalidad: modalidad, Cuf: "CUF-NOTA", Cuis: "CUIS-TEST", Cufd: "CUFD-TEST",
					CodigoDocumentoSector: SectorNotaCreditoDebito, Layout: string(LayoutNotaCreditoDebito),
				}
				result, err := op.call(newTestService(t, server.URL), t.Context(), req)
				if err != nil {
					t.Fatal(err)
				}
				if !result.Transaccion {
					t.Fatal("expected successful response")
				}
				for _, want := range []string{op.name, "<codigoDocumentoSector>24</codigoDocumentoSector>", fmt.Sprintf("<codigoModalidad>%d</codigoModalidad>", modalidad)} {
					if !strings.Contains(body, want) {
						t.Errorf("SOAP payload missing %q: %s", want, body)
					}
				}
			})
		}
	}
}
