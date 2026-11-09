package siat

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRegistrarEventoSignificativo(t *testing.T) {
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
    <registroEventoSignificativoResponse>
      <RespuestaListaEventos>
        <codigoRecepcionEventoSignificativo>998877</codigoRecepcionEventoSignificativo>
        <transaccion>true</transaccion>
      </RespuestaListaEventos>
    </registroEventoSignificativoResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	inicio := time.Date(2026, 8, 14, 9, 0, 0, 0, time.UTC)
	fin := time.Date(2026, 8, 14, 10, 30, 0, 0, time.UTC)

	result, err := svc.RegistrarEventoSignificativo(context.Background(), SolicitudEventoSignificativo{
		CodigoAmbiente: AmbientePruebas,
		// El caso de uso omite el codigo; debe salir de la configuracion global.
		CodigoSistema:         "",
		Nit:                   "1020304050",
		CodigoSucursal:        0,
		CodigoPuntoVenta:      1,
		Cuis:                  "CUIS-TEST-001",
		Cufd:                  "CUFD-TEST+/ñ==001",
		CufdEvento:            "CUFD-EVENTO+/¡==001",
		CodigoMotivoEvento:    MotivoCorteInternet,
		Descripcion:           "Corte del servicio de internet",
		FechaHoraInicioEvento: inicio,
		FechaHoraFinEvento:    fin,
	})
	if err != nil {
		t.Fatalf("RegistrarEventoSignificativo: %v", err)
	}

	if gotAPIKey != "TokenApi test-token" {
		t.Fatalf("unexpected apiKey header: %q", gotAPIKey)
	}
	if result.CodigoRecepcion != "998877" {
		t.Fatalf("unexpected codigoRecepcion: %q", result.CodigoRecepcion)
	}
	if !result.Transaccion {
		t.Fatal("se esperaba transaccion=true")
	}

	for _, want := range []string{
		"registroEventoSignificativo",
		"SolicitudEventoSignificativo",
		"<codigoMotivoEvento>1</codigoMotivoEvento>",
		"<codigoPuntoVenta>1</codigoPuntoVenta>",
		"<codigoSucursal>0</codigoSucursal>",
		"<cuis>CUIS-TEST-001</cuis>",
		// Los CUFD se transmiten íntegros, sin filtrar sus caracteres.
		"<cufd>CUFD-TEST+/ñ==001</cufd>",
		"<cufdEvento>CUFD-EVENTO+/¡==001</cufdEvento>",
		"<descripcion>Corte del servicio de internet</descripcion>",
		"<nit>1020304050</nit>",
		"<codigoSistema>SYS-123</codigoSistema>",
		"<codigoAmbiente>2</codigoAmbiente>",
		// Las fechas del evento deben viajar en hora local de Bolivia (UTC-4):
		// 09:00Z -> 05:00-04:00 y 10:30Z -> 06:30-04:00.
		"<fechaHoraInicioEvento>2026-08-14T05:00:00-04:00</fechaHoraInicioEvento>",
		"<fechaHoraFinEvento>2026-08-14T06:30:00-04:00</fechaHoraFinEvento>",
	} {
		if !strings.Contains(gotBody, want) {
			t.Errorf("el payload SOAP no contiene %q", want)
		}
	}

	for _, forbidden := range []string{
		"<fechaHoraInicioEvento>2026-08-14T09:00:00Z</fechaHoraInicioEvento>",
		"<fechaHoraFinEvento>2026-08-14T10:30:00Z</fechaHoraFinEvento>",
	} {
		if strings.Contains(gotBody, forbidden) {
			t.Errorf("el payload SOAP no debe enviar la fecha en UTC: %q", forbidden)
		}
	}
}

func TestRegistrarEventoSignificativoRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/">
  <soapenv:Body>
    <registroEventoSignificativoResponse>
      <RespuestaListaEventos>
        <transaccion>false</transaccion>
        <mensajesList>
          <codigo>981</codigo>
          <descripcion>Rango de fechas del evento significativo invalido</descripcion>
        </mensajesList>
      </RespuestaListaEventos>
    </registroEventoSignificativoResponse>
  </soapenv:Body>
</soapenv:Envelope>`))
	}))
	defer server.Close()

	svc := newTestService(t, server.URL)

	_, err := svc.RegistrarEventoSignificativo(context.Background(), SolicitudEventoSignificativo{
		CodigoAmbiente:        AmbientePruebas,
		CodigoSistema:         "SYS-123",
		Nit:                   "1020304050",
		Cuis:                  "CUIS-TEST-001",
		Cufd:                  "CUFD-TEST-001",
		CufdEvento:            "CUFD-EVENTO-001",
		CodigoMotivoEvento:    MotivoCorteInternet,
		Descripcion:           "Corte del servicio de internet",
		FechaHoraInicioEvento: time.Now(),
		FechaHoraFinEvento:    time.Now().Add(time.Hour),
	})
	if err == nil {
		t.Fatal("se esperaba error de rechazo del SIAT")
	}
	if !strings.Contains(err.Error(), "981") {
		t.Fatalf("el error debe incluir el código SIAT 981, got: %v", err)
	}
}

func TestRegistrarEventoSignificativoValidation(t *testing.T) {
	svc := newTestService(t, "http://localhost:9999")

	cases := []struct {
		name string
		req  SolicitudEventoSignificativo
	}{
		{
			name: "ambiente inválido",
			req:  SolicitudEventoSignificativo{CodigoAmbiente: 99},
		},
		{
			name: "sin cuis",
			req: SolicitudEventoSignificativo{
				CodigoAmbiente: AmbientePruebas, CodigoSistema: "SYS", Nit: "1",
				Cufd: "CUFD", CufdEvento: "CUFD-EVENTO", CodigoMotivoEvento: 1,
				Descripcion: "d", FechaHoraInicioEvento: time.Now(), FechaHoraFinEvento: time.Now().Add(time.Hour),
			},
		},
		{
			name: "sin cufdEvento",
			req: SolicitudEventoSignificativo{
				CodigoAmbiente: AmbientePruebas, CodigoSistema: "SYS", Nit: "1",
				Cuis: "CUIS", Cufd: "CUFD", CodigoMotivoEvento: 1,
				Descripcion: "d", FechaHoraInicioEvento: time.Now(), FechaHoraFinEvento: time.Now().Add(time.Hour),
			},
		},
		{
			name: "sin motivo",
			req: SolicitudEventoSignificativo{
				CodigoAmbiente: AmbientePruebas, CodigoSistema: "SYS", Nit: "1",
				Cuis: "CUIS", Cufd: "CUFD", CufdEvento: "CUFD-EVENTO",
				Descripcion: "d", FechaHoraInicioEvento: time.Now(), FechaHoraFinEvento: time.Now().Add(time.Hour),
			},
		},
		{
			name: "sin descripcion",
			req: SolicitudEventoSignificativo{
				CodigoAmbiente: AmbientePruebas, CodigoSistema: "SYS", Nit: "1",
				Cuis: "CUIS", Cufd: "CUFD", CufdEvento: "CUFD-EVENTO", CodigoMotivoEvento: 1,
				FechaHoraInicioEvento: time.Now(), FechaHoraFinEvento: time.Now().Add(time.Hour),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.RegistrarEventoSignificativo(context.Background(), tc.req); err == nil {
				t.Fatalf("se esperaba error de validación para %s", tc.name)
			}
		})
	}
}

func TestFindSignificantEventMatchesExactInterval(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		wantCode       string
		wantErr        bool
	}{
		{"matching event", `<transaccion>true</transaccion><listaCodigos><codigoEvento>2</codigoEvento><codigoRecepcionEventoSignificativo>8765</codigoRecepcionEventoSignificativo><fechaInicio>2026-08-14T05:00:00.000</fechaInicio><fechaFin>2026-08-14T06:30:00.000</fechaFin></listaCodigos>`, "8765", false},
		{"different interval", `<transaccion>true</transaccion><listaCodigos><codigoEvento>2</codigoEvento><codigoRecepcionEventoSignificativo>8765</codigoRecepcionEventoSignificativo><fechaInicio>2026-08-14T05:01:00.000</fechaInicio><fechaFin>2026-08-14T06:30:00.000</fechaFin></listaCodigos>`, "", false},
		{"no registered events", `<transaccion>false</transaccion><mensajesList><codigo>957</codigo><descripcion>No existe registro de evento significativo</descripcion></mensajesList>`, "", false},
		{"invalid CUFD", `<transaccion>false</transaccion><mensajesList><codigo>914</codigo><descripcion>CUFD INVALIDO</descripcion></mensajesList>`, "", true},
		{"invalid token", `<transaccion>false</transaccion><mensajesList><codigo>989</codigo><descripcion>Token invalido</descripcion></mensajesList>`, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var payload string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				payload = string(data)
				w.Header().Set("Content-Type", "application/xml")
				_, _ = io.WriteString(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><consultaEventoSignificativoResponse><RespuestaListaEventos>`+tc.response+`</RespuestaListaEventos></consultaEventoSignificativoResponse></soap:Body></soap:Envelope>`)
			}))
			defer server.Close()
			svc := newTestService(t, server.URL)
			got, err := svc.FindSignificantEvent(context.Background(), SolicitudEventoSignificativo{CodigoAmbiente: 2, Nit: "1020304050", CodigoSucursal: 0, CodigoPuntoVenta: 1, Cuis: "CUIS-TEST", Cufd: "CUFD-VIGENTE+/¡==123", CodigoMotivoEvento: 2, FechaHoraInicioEvento: time.Date(2026, 8, 14, 9, 0, 0, 0, time.UTC), FechaHoraFinEvento: time.Date(2026, 8, 14, 10, 30, 0, 0, time.UTC)})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v", err)
			}
			if tc.wantCode != "" && (got == nil || got.CodigoRecepcion != tc.wantCode) {
				t.Fatalf("result=%+v", got)
			}
			if tc.wantCode == "" && got != nil {
				t.Fatalf("unexpected event=%+v", got)
			}
			if !strings.Contains(payload, "consultaEventoSignificativo") || !strings.Contains(payload, "<codigoPuntoVenta>1</codigoPuntoVenta>") {
				t.Fatal("missing query identity")
			}
			if !strings.Contains(payload, "<cufd>CUFD-VIGENTE+/¡==123</cufd>") {
				t.Fatal("consulta de eventos sin CUFD vigente")
			}
		})
	}
}

func TestSignificantEventDateOrderIsRejectedBySINNotLocally(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		w.Header().Set("Content-Type", "application/xml")
		io.WriteString(w, `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><registroEventoSignificativoResponse><RespuestaListaEventos><transaccion>false</transaccion><mensajesList><codigo>981</codigo><descripcion>Rango de fechas del evento significativo invalido</descripcion></mensajesList></RespuestaListaEventos></registroEventoSignificativoResponse></soap:Body></soap:Envelope>`)
	}))
	defer server.Close()
	start := time.Date(2026, 11, 8, 16, 45, 0, 0, LaPaz)
	end := time.Date(2026, 11, 8, 16, 35, 0, 0, LaPaz)
	_, err := newTestService(t, server.URL).RegistrarEventoSignificativo(context.Background(), SolicitudEventoSignificativo{CodigoAmbiente: 2, CodigoSistema: "SYS-123", Nit: "1020304050", Cuis: "CUIS", Cufd: "CUFD", CufdEvento: "HISTORICAL", CodigoMotivoEvento: 5, Descripcion: "Prueba", FechaHoraInicioEvento: start, FechaHoraFinEvento: end})
	if err == nil || !strings.Contains(err.Error(), "981") || !strings.Contains(body, "<fechaHoraInicioEvento>2026-11-08T16:45:00-04:00</fechaHoraInicioEvento>") || !strings.Contains(body, "<fechaHoraFinEvento>2026-11-08T16:35:00-04:00</fechaHoraFinEvento>") {
		t.Fatalf("the exact interval never reached SIN or its rejection was lost: body=%s err=%v", body, err)
	}
}
