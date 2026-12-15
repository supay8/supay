# Monitoreo de integraciones

Aplicar `000025_api_usage` y actualizar la API y el paquete del dashboard. La
migración agrega `api_requests`, índices por empresa/fecha y clave/fecha, y una
clave foránea compuesta que impide asociar una solicitud con una API key ajena.

El panel **API** tiene tres vistas:

- **Resumen:** solicitudes, éxito HTTP, errores 4xx/5xx, latencia p95, tráfico por
  hora o día, consumo por clave y endpoints más usados. Ventanas de 24 horas,
  7 días, 30 días o un período personalizado sin tope de duración. Incluye
  claves revocadas y claves sin consumo.
- **Solicitudes:** historial paginado con filtros por clave, estado HTTP, método,
  Request ID, endpoint o UUID del recurso. Exporta la página visible como CSV.
  El detalle permite copiar identificadores y abrir la factura relacionada.
- **Recursos SDK:** empresa, URL base, POS y sucursales con UUIDs copiables,
  separados de los códigos numéricos del SIAT. La configuración descargable
  contiene identificadores y URL; no contiene secretos. Los detalles de las
  facturas también muestran `invoiceId`, `posId` y `branchId`.

## Qué se registra

Solo se atribuyen solicitudes autenticadas con una API key válida. La empresa
y el ID de la clave se resuelven de la credencial verificada, nunca de un header
proporcionado para seleccionar otro tenant. Las peticiones del dashboard con
JWT no incrementan el consumo. Las credenciales inválidas no pueden atribuirse
a una empresa; las métricas globales de Prometheus siguen contando esos HTTP.

Se guardan método, patrón de ruta, estado, duración de procesamiento en
milisegundos, bytes de respuesta, fecha, Request ID e identificador de recurso
cuando está disponible. No se leen cuerpos, query strings, IPs ni secretos.
El recurso se obtiene de parámetros UUID conocidos o del header `Location` de
la respuesta de creación, incluyendo emisiones que devolvieron una factura
junto con un error. `X-Request-ID` se devuelve y expone por CORS.

La escritura ocurre al finalizar el handler con un timeout de 500 ms y contexto
independiente de una desconexión del cliente. No requiere otro worker ni CPU en
segundo plano después de la respuesta en Cloud Run. Un fallo de telemetría se
registra en logs y no cambia el resultado fiscal ni provoca otra emisión. La
latencia almacenada incluye autenticación y ejecución hasta producir la
respuesta, antes de persistir su propio metadato.

El historial empieza con las nuevas solicitudes: no se reconstruyen peticiones
anteriores desde `last_used_at`. El almacenamiento persiste en PostgreSQL; esta
migración no elimina automáticamente metadatos antiguos.

## Endpoints

Los dos endpoints requieren autenticación y usan exclusivamente la empresa del
contexto autorizado. El panel los consulta con JWT y membresía de empresa.

```text
GET /v1/api/usage?range=24h&keyId=<UUID opcional>
GET /v1/api/requests?range=7d&keyId=<UUID>&status=4xx&method=POST&q=<búsqueda>&limit=25&offset=0
GET /v1/api/usage?from=<YYYY-MM-DD>&to=<YYYY-MM-DD>
```

`range`: `24h`, `7d`, `30d`. Para un período personalizado se envían juntos
`from` y `to` en formato `YYYY-MM-DD`; ambos se interpretan como días calendario
de Bolivia, incluyendo el día indicado en `to`. No hay un límite artificial de
duración para el rango personalizado; el día final no puede estar en el futuro.
Límite máximo: 100 solicitudes por página. Se validan UUIDs, estados y métodos.
El resumen calcula p50/p95 mediante percentiles de PostgreSQL en una lectura
consistente. Los buckets diarios corresponden a Bolivia. Una respuesta HTTP
exitosa no implica aceptación fiscal: la confirmación del SIAT sigue
consultándose en facturas y lotes.

Los métodos opcionales del contrato `DashboardHost` son `getAPIUsage`,
`listAPIRequests` y `getAPIBaseUrl`. Los hosts Cloud pueden implementarlos sin
modificar los componentes compartidos. `createSelfHostedHost` los incluye.
