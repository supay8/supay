package siat

import (
	"context"
	"errors"
	"fmt"
	"github.com/brandsrx/supay/internal/domain"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/brandsrx/supay/internal/ports"
)

func TestRecoveryCommunicationProbeDoesNotRequireCatalogFields(t *testing.T) {
	for _, confirmed := range []bool{true, false} {
		t.Run(fmt.Sprint(confirmed), func(t *testing.T) {
			var payload string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				payload = string(body)
				w.Header().Set("Content-Type", "application/xml")
				fmt.Fprintf(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><verificarComunicacionResponse><return><transaccion>%t</transaccion></return></verificarComunicacionResponse></soap:Body></soap:Envelope>`, confirmed)
			}))
			defer server.Close()
			adapter := NewFiscalAdapter(newTestService(t, server.URL))
			// This is the exact request used by ContingencyRecoveryService,
			// before CUIS renewal. The provider has already configured the SDK.
			result, err := adapter.Synchronize(context.Background(), ports.FiscalSyncRequest{CodigoAmbiente: 2, Nit: "1020304050"}, ports.OpVerificarComunicacion)
			if !strings.Contains(payload, "verificarComunicacion") {
				t.Fatalf("the recovery probe did not reach the SOAP service: %v", err)
			}
			if confirmed && (err != nil || !result.Transaccion) {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if !confirmed && err == nil {
				t.Fatal("an unconfirmed probe must stop recovery")
			}
		})
	}
}

func TestSynchronizationInheritsConfiguredIdentityBeforeValidation(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		payload := string(body)
		for _, field := range []string{"<codigoSistema>SYS-123</codigoSistema>", "<nit>1020304050</nit>", "<codigoAmbiente>2</codigoAmbiente>", "<codigoSucursal>2</codigoSucursal>", "<codigoPuntoVenta>3</codigoPuntoVenta>", "<cuis>POS-CUIS</cuis>"} {
			if !strings.Contains(payload, field) {
				t.Errorf("missing configured identity/selected POS: %s", field)
			}
		}
		w.Header().Set("Content-Type", "application/xml")
		io.WriteString(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><sincronizarParametricaTipoMonedaResponse><RespuestaListaParametricas><transaccion>true</transaccion></RespuestaListaParametricas></sincronizarParametricaTipoMonedaResponse></soap:Body></soap:Envelope>`)
	}))
	defer server.Close()
	svc := newTestService(t, server.URL)
	req := SolicitudSincronizacion{CodigoSucursal: 2, CodigoPuntoVenta: 3, Cuis: "POS-CUIS"}
	if result, err := svc.Sincronizar(context.Background(), req, OpTipoMoneda); err != nil || !result.Transaccion {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	for _, mismatch := range []SolicitudSincronizacion{
		{CodigoSistema: "OTHER-SYSTEM", Cuis: "POS-CUIS"},
		{Nit: "999", Cuis: "POS-CUIS"},
		{CodigoAmbiente: 1, Cuis: "POS-CUIS"},
		{Cuis: ""},
	} {
		if _, err := svc.Sincronizar(context.Background(), mismatch, OpTipoMoneda); err == nil {
			t.Fatalf("accepted invalid identity or missing CUIS: %+v", mismatch)
		}
	}
	if calls != 1 {
		t.Fatalf("invalid requests reached SOAP: calls=%d", calls)
	}
}

func TestServiceSincronizarTipoPuntoVenta(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		payload := string(body)
		if !strings.Contains(payload, "sincronizarParametricaTipoPuntoVenta") {
			t.Fatalf("expected sincronizarParametricaTipoPuntoVenta in payload, got: %s", payload)
		}
		if !strings.Contains(payload, ">CUIS-TEST-001<") {
			t.Fatalf("expected CUIS in payload, got: %s", payload)
		}
		if !strings.Contains(payload, ">SYS-123<") {
			t.Fatalf("expected codigoSistema dinámico en payload, got: %s", payload)
		}
		if !strings.Contains(payload, ">1020304050<") {
			t.Fatalf("expected nit dinámico en payload, got: %s", payload)
		}
		if !strings.Contains(payload, ">2<") {
			t.Fatalf("expected codigoAmbiente dinámico en payload, got: %s", payload)
		}

		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <sincronizarParametricaTipoPuntoVentaResponse>
      <RespuestaListaParametricas>
        <transaccion>true</transaccion>
        <listaCodigos>
          <codigoClasificador>1</codigoClasificador>
          <descripcion>VENTA POR MENOR</descripcion>
        </listaCodigos>
        <listaCodigos>
          <codigoClasificador>2</codigoClasificador>
          <descripcion>VENTA POR MAYOR</descripcion>
        </listaCodigos>
      </RespuestaListaParametricas>
    </sincronizarParametricaTipoPuntoVentaResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	resp, err := svc.Sincronizar(context.Background(), SolicitudSincronizacion{
		CodigoAmbiente:   AmbientePruebas,
		CodigoSistema:    "SYS-123",
		Nit:              "1020304050",
		CodigoSucursal:   0,
		CodigoPuntoVenta: 3,
		Cuis:             "CUIS-TEST-001",
	}, OpTipoPuntoVenta)
	if err != nil {
		t.Fatalf("Sincronizar tipoPuntoVenta: %v", err)
	}

	if !resp.Transaccion {
		t.Fatalf("expected transaccion=true")
	}
	if len(resp.Codigos) != 2 {
		t.Fatalf("expected 2 codigos, got %d", len(resp.Codigos))
	}
	if resp.Codigos[0].CodigoClasificador != 1 || resp.Codigos[0].Descripcion != "VENTA POR MENOR" {
		t.Fatalf("unexpected first codigo: %+v", resp.Codigos[0])
	}
	if resp.Codigos[1].CodigoClasificador != 2 || resp.Codigos[1].Descripcion != "VENTA POR MAYOR" {
		t.Fatalf("unexpected second codigo: %+v", resp.Codigos[1])
	}
}

func TestServiceSincronizarActividades(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		payload := string(body)
		if !strings.Contains(payload, "sincronizarActividades") {
			t.Fatalf("expected sincronizarActividades in payload, got: %s", payload)
		}

		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <sincronizarActividadesResponse>
      <RespuestaListaActividades>
        <transaccion>true</transaccion>
        <listaActividades>
          <codigoCaeb>12345</codigoCaeb>
          <descripcion>RESTAURANTES</descripcion>
          <tipoActividad>ECONOMICA</tipoActividad>
        </listaActividades>
        <listaActividades>
          <codigoCaeb>67890</codigoCaeb>
          <descripcion>HOTELES</descripcion>
          <tipoActividad>ECONOMICA</tipoActividad>
        </listaActividades>
      </RespuestaListaActividades>
    </sincronizarActividadesResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	resp, err := svc.Sincronizar(context.Background(), SolicitudSincronizacion{
		CodigoAmbiente: AmbientePruebas,
		CodigoSistema:  "SYS-123",
		Nit:            "1020304050",
		Cuis:           "CUIS-TEST-001",
	}, OpActividades)
	if err != nil {
		t.Fatalf("Sincronizar actividades: %v", err)
	}

	if len(resp.Codigos) != 2 {
		t.Fatalf("expected 2 actividades, got %d", len(resp.Codigos))
	}
	if resp.Codigos[0].CodigoClasificador != 12345 || resp.Codigos[0].Descripcion != "RESTAURANTES" {
		t.Fatalf("unexpected first actividad: %+v", resp.Codigos[0])
	}
}

func TestServiceSincronizarFechaHora(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <sincronizarFechaHoraResponse>
      <RespuestaFechaHora>
        <transaccion>true</transaccion>
        <fechaHora>2026-08-13T15:04:05.000</fechaHora>
      </RespuestaFechaHora>
    </sincronizarFechaHoraResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	resp, err := svc.Sincronizar(context.Background(), SolicitudSincronizacion{
		CodigoAmbiente: AmbientePruebas,
		CodigoSistema:  "SYS-123",
		Nit:            "1020304050",
		Cuis:           "CUIS-TEST-001",
	}, OpFechaHora)
	if err != nil {
		t.Fatalf("Sincronizar fechaHora: %v", err)
	}

	if !resp.Transaccion {
		t.Fatalf("expected transaccion=true")
	}
	if resp.FechaHora.IsZero() {
		t.Fatalf("expected fechaHora to be parsed")
	}
	if resp.FechaHora.Hour() != 15 {
		t.Fatalf("unexpected hora: %v", resp.FechaHora)
	}
}

func TestServiceSincronizarRechazado(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <sincronizarParametricaTipoPuntoVentaResponse>
      <RespuestaListaParametricas>
        <transaccion>false</transaccion>
      </RespuestaListaParametricas>
    </sincronizarParametricaTipoPuntoVentaResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	_, err := svc.Sincronizar(context.Background(), SolicitudSincronizacion{
		CodigoAmbiente: AmbientePruebas,
		CodigoSistema:  "SYS-123",
		Nit:            "1020304050",
		Cuis:           "CUIS-TEST-001",
	}, OpTipoPuntoVenta)
	if err == nil {
		t.Fatalf("expected rejection error, got nil")
	}
	var diagnostic *domain.OperationError
	var rejection *domain.SiatRejectionError
	if !errors.As(err, &diagnostic) || diagnostic.Reason != "SIAT_SYNC_REJECTED" || diagnostic.Operation != "tipoPuntoVenta" || !errors.As(err, &rejection) || !strings.Contains(err.Error(), "no incluye un código") {
		t.Fatalf("missing truthful sync diagnostic: %v", err)
	}
}

func TestServiceSincronizarValidation(t *testing.T) {
	svc := newTestService(t, "http://localhost:9999")

	req := SolicitudSincronizacion{
		CodigoAmbiente: AmbientePruebas,
		CodigoSistema:  "SYS-123",
		Nit:            "1020304050",
		Cuis:           "",
	}
	if _, err := svc.Sincronizar(context.Background(), req, OpTipoMoneda); err == nil {
		t.Fatalf("expected validation error for empty cuis")
	}

	req.Cuis = "CUIS-TEST-001"
	if _, err := svc.Sincronizar(context.Background(), req, SincronizacionOp("operacion-inexistente")); err == nil {
		t.Fatalf("expected error for unknown operation")
	}
}

func TestSynchronizationSOAPFaultIsNotAnEmptyFiscalRejection(t *testing.T) {
	for _, op := range []SincronizacionOp{OpTipoPuntoVenta, OpTipoMoneda, OpTipoMetodoPago, OpActividades, OpProductosServicios, OpLeyendasFactura, OpActividadesDocumentoSector, OpFechaHora, OpVerificarComunicacion} {
		t.Run(string(op), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/xml")
				w.WriteHeader(http.StatusInternalServerError)
				io.WriteString(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><soap:Fault><faultcode>soap:Server</faultcode><faultstring>API KEY NO VALIDO</faultstring></soap:Fault></soap:Body></soap:Envelope>`)
			}))
			defer server.Close()
			result, err := newTestService(t, server.URL).Sincronizar(context.Background(), SolicitudSincronizacion{Cuis: "CUIS-TEST-001"}, op)
			var diagnostic *domain.OperationError
			var rejection *domain.SiatRejectionError
			if result != nil || !errors.As(err, &diagnostic) || diagnostic.Reason != "SIAT_AUTH_REJECTED" || diagnostic.Operation != string(op) || diagnostic.Field != "tokenDelegado" || !strings.Contains(err.Error(), "API KEY NO VALIDO") || errors.As(err, &rejection) {
				t.Fatalf("SOAP authentication fault was lost or misclassified: result=%+v err=%v", result, err)
			}
		})
	}
}
