package siat

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEnviarComprasPayload(t *testing.T) {
	var gotAPIKey string
	var gotBody string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAPIKey = r.Header.Get("apiKey")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <recepcionPaqueteComprasResponse>
      <RespuestaServicioFacturacion>
        <transaccion>true</transaccion>
        <codigoEstado>5152</codigoEstado>
        <codigoRecepcion>RCV-ETAPA-XII</codigoRecepcion>
        <mensajesList><codigo>2220</codigo><descripcion>Archivo registrado con éxito.</descripcion></mensajesList>
      </RespuestaServicioFacturacion>
    </recepcionPaqueteComprasResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	req := SolicitudCompras{
		Descripcion:      "RECEPCIÓN - INTERNO/ACTIVIDADES GRAVADAS",
		TipoCompra:       1,
		CodigoAmbiente:   AmbientePruebas,
		CodigoSistema:    "SYS-123",
		Nit:              "1020304050",
		CodigoSucursal:   0,
		CodigoPuntoVenta: 1,
		Cuis:             "CUIS-TEST-001",
		Cufd:             "CUFD-TEST-001",
		Archivo:          "H4sIAAAAAAACA...",
		HashArchivo:      "8f4b2b3a9c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f",
		CantidadFacturas: 2,
		Gestion:          2026,
		Periodo:          8,
		FechaEnvio:       time.Now(),
	}

	result, err := svc.EnviarCompras(t.Context(), req)
	if err != nil {
		t.Fatalf("EnviarCompras: %v", err)
	}

	if gotAPIKey != "TokenApi test-token" {
		t.Fatalf("unexpected apiKey header: %q", gotAPIKey)
	}
	if !result.Transaccion {
		t.Fatal("se esperaba transaccion=true")
	}
	if result.CodigoEstado != 5152 {
		t.Fatalf("se esperaba codigoEstado 5152, got %d", result.CodigoEstado)
	}
	if result.CodigoRecepcion != "RCV-ETAPA-XII" {
		t.Fatalf("unexpected codigoRecepcion: %q", result.CodigoRecepcion)
	}
	if len(result.Mensajes) != 1 || result.Mensajes[0].Codigo != 2220 {
		t.Fatalf("mensajes de recepción inesperados: %+v", result.Mensajes)
	}

	for _, want := range []string{
		"recepcionPaqueteCompras",
		"SolicitudRecepcionCompras",
		"<codigoAmbiente>2</codigoAmbiente>",
		"<codigoSistema>SYS-123</codigoSistema>",
		"<codigoSucursal>0</codigoSucursal>",
		"<codigoPuntoVenta>1</codigoPuntoVenta>",
		"<cuis>CUIS-TEST-001</cuis>",
		"<cufd>CUFD-TEST-001</cufd>",
		"<nit>1020304050</nit>",
		"<archivo>H4sIAAAAAAACA...</archivo>",
		"<hashArchivo>" + req.HashArchivo + "</hashArchivo>",
		"<cantidadFacturas>2</cantidadFacturas>",
		"<gestion>2026</gestion>",
		"<periodo>8</periodo>",
	} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("el payload SOAP no contiene %q", want)
		}
	}

	assertFechaEnvioEnLaPaz(t, gotBody)

	// descripcion y tipoCompra son informativos del lote: la solicitud SOAP no
	// los transporta (viven dentro de los registros del archivo).
	for _, notWant := range []string{"descripcion", "tipoCompra"} {
		if strings.Contains(gotBody, notWant) {
			t.Errorf("el payload SOAP no debe contener %q", notWant)
		}
	}
}

func TestEnviarComprasCompletaIdentidadDesdeConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <recepcionPaqueteComprasResponse><RespuestaServicioFacturacion>
      <transaccion>true</transaccion><codigoEstado>904</codigoEstado><codigoRecepcion>RCV-IDENTITY</codigoRecepcion>
    </RespuestaServicioFacturacion></recepcionPaqueteComprasResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)
	req := validSolicitudCompras()
	req.CodigoSistema = ""
	req.Nit = ""

	result, err := svc.EnviarCompras(t.Context(), req)
	if err != nil {
		t.Fatalf("EnviarCompras con identidad omitida: %v", err)
	}
	if result.CodigoRecepcion != "RCV-IDENTITY" {
		t.Fatalf("codigoRecepcion=%q, se esperaba RCV-IDENTITY", result.CodigoRecepcion)
	}
}

func TestEnviarComprasValidaLimite(t *testing.T) {
	svc := newTestService(t, "http://localhost:9999")

	req := validSolicitudCompras()
	req.CantidadFacturas = MaxFacturasCompras + 1
	if _, err := svc.EnviarCompras(t.Context(), req); err == nil {
		t.Fatal("se esperaba error: cantidadFacturas supera el límite")
	}
}

func TestEnviarComprasValidaPeriodo(t *testing.T) {
	svc := newTestService(t, "http://localhost:9999")

	req := validSolicitudCompras()
	req.Periodo = 13
	if _, err := svc.EnviarCompras(t.Context(), req); err == nil {
		t.Fatal("se esperaba error: periodo inválido")
	}

	req.Periodo = 0
	if _, err := svc.EnviarCompras(t.Context(), req); err == nil {
		t.Fatal("se esperaba error: periodo inválido")
	}
}

func TestEnviarComprasRechazaCodigosNegativos(t *testing.T) {
	svc := newTestService(t, "http://localhost:9999")

	req := validSolicitudCompras()
	req.CodigoPuntoVenta = -1
	if _, err := svc.EnviarCompras(t.Context(), req); err == nil {
		t.Fatal("se esperaba error: codigoPuntoVenta negativo")
	}
	req.CodigoPuntoVenta = 0
	req.CodigoSucursal = -1
	if _, err := svc.EnviarCompras(t.Context(), req); err == nil {
		t.Fatal("se esperaba error: codigoSucursal negativo")
	}
}

func validSolicitudCompras() SolicitudCompras {
	return SolicitudCompras{
		Descripcion:      "RECEPCIÓN - INTERNO/ACTIVIDADES GRAVADAS",
		TipoCompra:       1,
		CodigoAmbiente:   AmbientePruebas,
		CodigoSistema:    "SYS-123",
		Nit:              "1020304050",
		CodigoSucursal:   0,
		CodigoPuntoVenta: 0,
		Cuis:             "CUIS-TEST-001",
		Cufd:             "CUFD-TEST-001",
		Archivo:          "H4sIAAAAAAACA...",
		HashArchivo:      "8f4b2b3a9c1d2e3f4a5b6c7d8e9f0a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f",
		CantidadFacturas: 2,
		Gestion:          2026,
		Periodo:          8,
		FechaEnvio:       time.Now(),
	}
}
