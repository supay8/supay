# Prueba de extremo a extremo: sectores 51–55

Fecha: 7 de noviembre de 2026. Código local, no versión desplegada.

## Resultado

Los cinco sectores completan la integración local con respuesta SIN simulada.
La aceptación real en SIAT PILOTO sigue pendiente. Se encontró además una
validación ausente de compatibilidad entre actividad y sector explícito.
No se cambió el comportamiento de producción para corregirla en esta revisión.

## Recorrido ejecutado

La prueba `internal/app/sectors_e2e_test.go` arranca la aplicación real y usa
HTTP con JWT y membresía, PostgreSQL con migraciones, credenciales por empresa
cifradas, certificado P12 sintético, proveedor fiscal multitenant, SDK go-siat,
compresión SOAP, almacenamiento local y descargas públicas de XML y PDF.
Solo se sustituye el servidor externo del SIN por un receptor HTTP local.
La prueba no utiliza la implementación fiscal sandbox.

Se crea una base PostgreSQL desechable separada, con nombre
`supay_sector_e2e_*`. Los datos de cada modalidad se revierten al terminar.
Los archivos de firma y documentos quedan en directorios temporales de Go.

- Electrónica: 51, 52, 53, 54 y 55 completan emisión y consulta persistida.
- Computarizada: 51, 53, 54 y 55 completan el mismo recorrido.
- Sector 52 computarizado: HTTP 400 antes de enviar un documento al receptor.
- Cada una de las nueve combinaciones permitidas recibe primero una respuesta
  simulada `transaccion=true`, código 908: estado persistido `ACCEPTED`.
- Una segunda factura recibe `transaccion=false`, código 902 y mensaje 101:
  HTTP 422, código `SIAT_REJECTED`, factura persistida `REJECTED`.
- El XML almacenado coincide byte por byte con el documento comprimido enviado
  por SOAP y con la descarga HTTP. En electrónica se comprueba presencia de
  firma generada con el P12. No se ejecuta un verificador criptográfico externo.
- Las nueve combinaciones permiten descargar un PDF válido por su cabecera.
- El 53 conserva `cantidad_litros` y `monto_deduccion_iehd_ds25530` en el XML;
  el 55 conserva `placa_vehiculo`.

Estas comprobaciones no prueban validación XSD oficial, cálculos tributarios
especializados completos, aceptación SIN, anulación, paquetes o emisión masiva.

## Fallo reproducible: sector explícito sin habilitación

Después del recorrido anterior se reemplaza únicamente el catálogo de la
empresa sintética, dejando su actividad asociada al sector 1. Se intenta emitir
con `sector` explícito 51, 52, 53, 54 o 55, según la modalidad.

Esperado: rechazar antes del transporte fiscal por incompatibilidad de sector.
Observado: HTTP 200 y envío SOAP; el receptor simulado devuelve 908 y la factura
termina `ACCEPTED`. Ocurre en las nueve combinaciones permitidas por modalidad.
Esto no demuestra que el SIN aceptaría una operación no habilitada: demuestra
que Supay no la detiene localmente.

Los subtests `tenant_sector_permission` quedan **fallando deliberadamente**
como evidencia del defecto. La suite completa E2E sale con error. No se debe
interpretar el avance de los escenarios positivos como aprobación global.

En `InvoiceSimplifier.Preview` y `InvoiceUsecase.Create`, un código explícito
selecciona el perfil y valida su modalidad y campos. La resolución desde el
catálogo de actividades se aplica al código automático, sin una comprobación
equivalente del código explícito. La API de sectores sí publica `habilitado`.

## Comprobación con la cuenta del usuario

Se inició sesión correctamente y se seleccionó su empresa PILOTO existente.
El último catálogo almacenado habilita 1, 11, 24 y 47; para 51–55 devuelve
`soportado=true` y `habilitado=false`.

Los cinco intentos reales a `/v1/invoices/emit` devolvieron HTTP 409 por
catálogos de actividades vencidos/incompletos, antes del envío fiscal. Se
intentó sincronizar catálogos contra el SIAT: HTTP 200 con `success=false` y
operaciones rechazadas. Por tanto, los permisos enumerados corresponden al
catálogo local previo; no se logró refrescar su vigencia ante el SIN.
No se determinó la causa de los rechazos de sincronización.

No se crearon facturas para esa empresa durante la ejecución. No se modificaron
sus asociaciones de actividad y sector. La sincronización fallida sí registra
el intento y sus errores. No se creó un usuario temporal ni otro NIT.

## Repetición

Crear una base desechable llamada `supay_sector_e2e_<sufijo>` y suministrar su
conexión por entorno; nunca apuntar a la base de una instalación en uso:

```sh
SECTORS_E2E_DATABASE_URL="$TEST_DATABASE_URL" go test ./internal/app -run TestRecentSectorsEndToEnd -count=1 -v
```

La prueba aplica las migraciones en esa base. La conexión debe permitirlas.
Eliminar la base desechable después de conservar el resultado. Sin la variable,
la prueba se omite explícitamente; eso no cuenta como PASS de integración.

Para cerrar la validación real se necesita restaurar la sincronización PILOTO
y disponer de una empresa habilitada para cada sector. No basta cambiar las
marcas locales ni forzar el sector en la solicitud.
