# Homologación SIAT: etapa VI

La suite local `tests/stress_test_vi.mjs` ejecuta los 12 escenarios del adjunto,
10 veces cada uno. Usa sucursal 0, documento sector 1, tipo de factura 1 y
la modalidad configurada en la empresa. Los escenarios de 500 facturas usan
el POS 1; los menores de 500 usan el POS 0 y, por defecto, 10 facturas.
En total son 120 paquetes y 35.500 facturas PILOTO.

Cada ejecución registra un evento de **dos segundos** que ya terminó, separado
de los anteriores del mismo POS. Sus fechas se calculan en hora Bolivia y dentro
de la vigencia del CUFD. No se reutiliza la fecha fija del ejemplo de agosto ni
se omiten fechas, para evitar activar la ventana holgada del backend.

## Ejecución

Requiere el backend local, PostgreSQL y el almacenamiento configurados en
`backend/.env`. La empresa debe ser PILOTO, tener firma y credenciales SIAT
reales, los POS 0 y 1 en sucursal 0 y catálogos sincronizados. No habilitar sandbox.

```sh
cd backend
go build -o /tmp/supay-homologation-vi-fixtures ./cmd/homologation-vi-fixtures
```

Desde la raíz del proyecto, proporcionar `SIAT_EMAIL` y `SIAT_PASSWORD` por
entorno, sin escribirlos en scripts o reportes:

```sh
SIAT_HOMOLOGATION_LIVE=1 node tests/stress_test_vi.mjs
```

También admite `SESSION_FILE` con una sesión JSON devuelta por login. Opciones:

- `BASE_URL`: API, por defecto `http://localhost:8081`.
- `COMPANY_ID`: empresa de la sesión; solo acepta PILOTO y rol owner/admin.
- `CAFC`: código autorizado para el emisor/sector en PILOTO. Es necesario para
  los motivos 5, 6 y 7 (escenarios 7–12). Se incluye en cada XML antes de firmar;
  el backend lo lee de esos XML inmutables y lo propaga a la recepción. No se
  reemplaza el CAFC de una factura ya firmada para reintentar otro código.
- `REPORT_FILE`: checkpoint JSON, por defecto `tests/artifacts/etapa-vi/report.json`.
- `CASES=1,3`: ejecutar solo los escenarios indicados, conservando el checkpoint.
- `MAX_CASES=1`: limitar las ejecuciones pendientes para una comprobación inicial.
- `SMALL_COUNT`: entre 1 y 499; `REPETITIONS`: por defecto 10. Solo se aplican al
  crear un reporte nuevo; no alteran una ejecución existente.
- `VALIDATION_ATTEMPTS=24`, `VALIDATION_DELAY_MS=5000`: espera de aceptación fiscal.
- `STOP_ON_FAILURE=0`: continuar ante fallos; por defecto se detiene para revisarlos.

## Flujo y evidencia

1. La API autentica al usuario y comprueba su membresía en la empresa PILOTO.
2. `POST /v1/siat/events/{posId}` registra el intervalo y devuelve
   `codigo_recepcion`. Se comprueba que sea positivo antes de preparar facturas.
3. El helper local genera fixtures con los repositorios, la secuencia de
   facturas, el certificado y el firmador reales del backend. Conserva CUF,
   XML firmado y hash en el almacenamiento configurado; usa las transiciones
   `PENDING → SENDING → OFFLINE` y registra `source=HomologationVI` con el caso.
   Solo crea datos nuevos de prueba y no simula respuestas del SIAT.
4. Una reserva por POS impide que el worker envíe los fixtures mientras se
   preparan. Las fechas de todas las facturas pertenecen al evento corto.
5. `POST /v1/siat/packages/{posId}` recibe únicamente `invoiceIds`; el backend
   resuelve el evento guardado y utiliza su código de recepción como
   `codigoEvento`. No se habilita una ruta pública para inyectar XML o estados.
6. Se consulta `POST /v1/siat/packages/{batchId}/validate` hasta obtener
   `transaccion=true` y código **908**. Un HTTP 200 o recepción 901 no es PASS.
7. La auditoría debe confirmar el mismo evento, POS, sector, cantidad, hash,
   IDs y todas las facturas `ACCEPTED`.

El JSON conserva el avance, los códigos y el resultado por caso. El archivo
hermano `.ndjson` registra las llamadas HTTP con duración y X-Request-ID, sin
contraseñas, tokens ni archivos base64 completos. Los XML permanecen en el
almacenamiento del backend. Ambos reportes contienen identificadores fiscales
y deben mantenerse locales.

Al ejecutar nuevamente el comando se saltan los casos aprobados. Un envío cuya
respuesta se perdió se busca por el evento en la auditoría; no se reenvía a
ciegas. Los casos FAIL requieren revisión antes de cambiar su checkpoint.
Un error de consulta de eventos 914 puede indicar alteración del CUFD: los
códigos son opacos y se deben transmitir íntegros, incluidos signos y caracteres
no ASCII, recortando únicamente espacios/BOM externos.

Los escenarios que necesitan CAFC permanecen `BLOCKED` si falta el código o
ya consta como rechazado en el reporte. No se generan más eventos ni paquetes
con un código conocido como inválido. Un CAFC distinto se suministra por
entorno y se prueba con fixtures nuevos, conservando los intentos anteriores.

Registrar el evento (etapa V) no requiere CAFC. El campo es opcional en el
contrato general de recepción de paquetes; la guía de emisión/envío del SIN
describe su uso para las facturas manuales transcritas de los motivos 5, 6 y 7.
La matriz de parámetros de la etapa VI no enumera todos los campos del XML
contenido en `archivo`. En esta ejecución también se probó omitir `cafc` de
la solicitud y enviarlo con `xsi:nil` y namespace válido: el SIN mantuvo el
rechazo 902 para el motivo 5. Los motivos 6 y 7 también rechazaron la omisión.
Las respuestas originales están en `tests/artifacts/etapa-vi/diagnostics/`.

## Validaciones adicionales: 30 + 50 + 6

La suite adicional usa las recepciones aceptadas del reporte anterior para
ejecutar 30 consultas `validacionRecepcionPaqueteFactura` en POS 1 y 50 en
POS 0. Antes crea seis paquetes nuevos en POS 0, motivo 1 (corte de internet),
con 10 facturas cada uno y eventos independientes de dos segundos. Las seis
consultas de confirmación de esos envíos son adicionales a las 80 solicitadas.

```sh
SIAT_HOMOLOGATION_LIVE=1 node tests/stress_test_vi_validacion.mjs
node --test tests/paquetes_vi_validacion.test.mjs
```

Acepta `SESSION_FILE` o las credenciales por entorno descritas arriba.
`SOURCE_REPORT` selecciona el reporte previo y `EXTRA_REPORT_DIR` la carpeta
de evidencia, por defecto `tests/artifacts/etapa-vi-adicional`.
Reutiliza recepciones en las consultas: no exige 50 paquetes distintos para
las 50 validaciones del POS 0. Cada llamada pasa por la API y consulta al SIN,
incluidos los lotes que ya estaban aceptados. Un caso solo aprueba con código
908, transacción verdadera y el lote y código de recepción esperados.
El checkpoint omite casos aprobados al reanudar.

**Estas consultas repetidas no representan nuevas pruebas correctas en el
contador de homologación.** En la ejecución se observaron 43 correctas en el
caso 15 (POS 1) y 26 en el caso 16 (POS 0), ambos con objetivo 70. Para cubrir
el faltante se prepararon 27 y 44 paquetes nuevos, respectivamente, con una
factura nueva por paquete y una validación por cada recepción distinta. El
usuario confirmó durante esta ejecución que los contadores sí aumentaron.
Los checkpoints separados están en
`tests/artifacts/etapa-vi-recepciones-unicas/pos-1.json` y `pos-0.json`.
No se debe borrar un checkpoint para reintentar un envío cuya respuesta se
perdió; primero se concilia mediante su evento y auditoría.

Para reanudar cada POS, desde la raíz, usando su reporte existente:

```sh
SIAT_HOMOLOGATION_LIVE=1 REPORT_FILE=tests/artifacts/etapa-vi-recepciones-unicas/pos-1.json node tests/stress_test_vi.mjs
SIAT_HOMOLOGATION_LIVE=1 REPORT_FILE=tests/artifacts/etapa-vi-recepciones-unicas/pos-0.json node tests/stress_test_vi.mjs
```

El reporte adicional mantiene las 86 filas, sus códigos y tiempos; el archivo
`new-packages.json` conserva las seis emisiones con intervalos, facturas y hash.
`requests.ndjson` registra las 80 consultas y `new-packages.json.ndjson` el flujo
de los seis paquetes. El reporte original se conserva.

## Verificación local

```sh
node --test tests/paquetes_vi.test.mjs
cd backend
go test ./cmd/homologation-vi-fixtures ./internal/adapters/siat
```

Referencias: [recepción de paquetes](https://siatinfo.impuestos.gob.bo/index.php/facturacion-en-linea/implementacion-servicios-facturacion/facturacion-electronica/recepcion-paquete-factura-electronica)
y [emisión/envío por contingencia](https://siatinfo.impuestos.gob.bo/index.php/facturacion-en-linea/emision-y-envio-de-facturas/emision-y-envio),
además de la matriz de 12 escenarios proporcionada para esta ejecución. La aceptación
de la API/SIAT no sustituye la revisión del contador de pruebas en el portal de
homologación del SIN.
