# E2E contra el SIAT piloto

`internal/app/siat_pilot_e2e_test.go` recorre, por el router de producción y
contra el SIAT piloto real, el flujo mínimo de una empresa fiscal:

1. Registro de usuario y empresa (`PILOTO`), token delegado y certificado P12.
2. Sucursal 0 / punto de venta 0 y `POST /siat/setup/{posId}`: CUIS, catálogos,
   CUFD y asignación automática de la actividad principal (`tipoActividad = P`).
3. API key `sup_live_` y `POST /invoices/emit` (compra-venta) → `ACCEPTED`.
4. Verificación directa en el SIAT (`verificacionEstadoFactura` → 690), XML y PDF.
5. Anulación: un motivo fuera del catálogo responde 400; uno del catálogo
   `motivoAnulacion` anula (SIAT → 691).
6. Reversión de la anulación (SIAT → 690).

```bash
scripts/e2e-siat-pilot.sh /ruta/segura/pilot.env
```

`pilot.env` (fuera del repositorio):

```
SIAT_NIT=...
SIAT_TOKEN=...
SIAT_CODIGO_SISTEMA=...
SIAT_P12_PATH=/ruta/firma.p12
SIAT_P12_PASSWORD=...
```

Sin `SIAT_PILOT_E2E_ENV` y `SIAT_PILOT_E2E_DATABASE_URL` el test se omite, por
lo que `go test ./...` no llama al SIAT.

## Códigos de `verificacionEstadoFactura`

La verificación devuelve códigos distintos a los de recepción/anulación:
`690` = factura válida y `691` = factura anulada. Supay los concilia como
`ACCEPTED` y `CANCELLED` respectivamente.
