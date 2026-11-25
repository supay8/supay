# Supay API v1

`/v1` es el contrato público estable de Supay. Esta revisión previa al lanzamiento introduce cambios incompatibles: se usa
`camelCase`, `posId`, `/pos` y una sola operación de emisión. Regenerar los SDK
y actualizar las integraciones anteriores es obligatorio. Las rutas históricas sin versión se
mantienen temporalmente por compatibilidad, pero no forman parte del contrato
estable.

Las rutas de negocio aceptan dos mecanismos de autenticación:

- Integraciones: `X-API-Key`, vinculada directamente a una empresa.
- Frontend: `Authorization: Bearer <jwt>` junto con `X-Company-ID` para elegir
  una de las empresas a las que pertenece el usuario.

La identidad fiscal es el CUF. Cada operación de creación genera una factura nueva;
para consultar o reintentar una existente, conserve su ID y su CUF.

## Autenticación del frontend

El usuario es una identidad independiente de las empresas. El JWT solo contiene
la identidad del usuario; la membresía de `X-Company-ID` se valida contra la base
de datos en cada request. Así una misma cuenta puede administrar múltiples
empresas sin emitir un token diferente para cada una.

### `POST /v1/auth/signup`

```json
{
  "name": "Ada Lovelace",
  "email": "ada@example.com",
  "password": "una-clave-segura"
}
```

Crea el usuario y devuelve `201 Created` con `user`, `accessToken`,
`tokenType: "Bearer"` y `expiresAt`.

### `POST /v1/auth/login`

Acepta `email` y `password`; devuelve el mismo payload de sesión que signup.
Credenciales incorrectas siempre responden `401 UNAUTHORIZED` con un mensaje
genérico. El logout es local: el frontend elimina el token almacenado.

### Endpoints de cuenta

Requieren únicamente `Authorization: Bearer <jwt>`:

- `GET /v1/auth/me`: usuario autenticado.
- `GET /v1/auth/companies`: empresas y rol del usuario.
- `POST /v1/auth/companies`: crea una empresa y asigna al usuario como `owner`.

Después de seleccionar una empresa, el frontend debe añadir
`X-Company-ID: <uuid>` a las rutas que no incluyen la empresa en su URL. En
rutas explícitas `/companies/{id}/...`, el backend toma el tenant de `{id}` y
solo exige el Bearer token. En ambos casos valida la membresía y rechaza con
`403` cualquier empresa ajena.

Por ejemplo, inmediatamente después de crear una empresa el usuario puede crear
su primera API key sin presentar otra API key:

```http
POST /v1/companies/{companyId}/api-keys
Authorization: Bearer <jwt>
Content-Type: application/json

{"name":"integración principal"}
```

Cada API key pertenece a una sola empresa. El JWT del usuario es la credencial
que le permite administrar varias empresas y generar una key distinta para cada
integración o tenant.

## Facturas: contrato mínimo

`POST /v1/invoices/emit` valida, crea y emite en una sola operación:

```json
{
  "posId": "5226da47-74da-4b27-a26d-892c62fa6d26",
  "customer": {
    "documentType": "ci",
    "documentNumber": "1234567",
    "name": "Ada Lovelace",
    "email": "ada@example.com"
  },
  "items": [
    {
      "sku": "PLAN-PRO",
      "description": "Plan profesional",
      "codigoActividad": "101010",
      "codigoProductoSin": 5113100,
      "unidadMedida": 58,
      "quantity": 1,
      "price": 150,
      "discount": 0
    }
  ],
  "invoiceType": "sale",
  "sector": "auto",
  "data": {}
}
```

`posId`, el snapshot de `customer` y `items` son obligatorios.
Cada ítem debe incluir `sku`, `description`, `codigoProductoSin`,
`unidadMedida`, `quantity` y `price`; `codigoActividad` puede omitirse solo
cuando la empresa tiene una actividad principal configurada. `invoiceType`
usa `sale` por defecto, `sector` usa `auto` y `data` contiene los campos
adicionales exigidos por sectores especializados. Cada ítem puede incluir su
propio objeto `data`.

Opciones adicionales:

- `layout`: obligatorio para el sector 24; `nota_credito_debito` o
  `nota_fiscal_credito_debito`.
- `referenceInvoiceId`: factura original para los ajustes 24, 29, 47 y 48.
  Debe pertenecer a la misma empresa y cliente y tener CUF y número de factura.
- `payment`: objeto con `methodCode`, `currencyCode` y `exchangeRate`, todos
  mayores a cero. Si se omite, se usan 1, 1 y 1.
- `total`: importe para el sector 30 cuando no se envían `items`. No se permite
  sobrescribir con él el total calculado de un documento con detalle.

En ajustes se pueden omitir `items` para copiar las líneas originales; en el
sector 29 los montos de conciliación por línea se deben proporcionar mediante
`items[].data`. Los demás sectores con detalle requieren al menos un ítem;
los prevalorados 23 y 36 requieren exactamente uno.

No envíe `customer.id`: use `documentType`, `documentNumber`, `name` y,
opcionalmente, `email`/`complement`. Supay reutiliza el cliente que coincida con
esa identidad fiscal. Los datos del ítem no se resuelven únicamente por `sku`;
la descripción y los códigos SIAT enviados se congelan como snapshot fiscal.

En documentos de ajuste, los códigos fiscales y la descripción se obtienen de
las líneas de la factura original. No se necesita un mapeo adicional del
producto al sector de la nota. Un SKU que no aparece en la factura referenciada
se rechaza. No duplique líneas para representar original/devolución: el backend
construye ambos grupos; las líneas repetidas del payload se conservan.

Aliases aceptados:

- Documento: `ci`, `cédula`, `cex`, `extranjero`, `pasaporte`, `nit`, `otro`.
- Tipo de factura: `sale`, `venta`, `compraventa`, `education`, `educación`,
  `credit_note`, `nota_credito`, `debit_note`, `nota_debito`. Las notas sin sector
  explícito seleccionan el 24 y requieren `layout`.
- Sector: `auto`, `sale`, `compraventa`, `education`, `educación`, o cualquier
  código numérico SIAT soportado.

Los campos no declarados se rechazan para evitar que un error tipográfico se
ignore silenciosamente.

## Endpoints

### `POST /v1/invoices/emit`

Valida, crea la factura e intenta emitirla al SIAT dentro del mismo request. Devuelve
`200 OK` con la factura `ACCEPTED`/`OBSERVED`; si el SIAT no responde por timeout
o caída de red, devuelve `200 OK` con la factura `OFFLINE`, su XML firmado y el
`contingencyEventId` local que permitirá enviarla posteriormente por paquete.
Repetir esta creación inicia otra factura. Para comprobar una emisión incierta,
consulte `/v1/invoices/{id}/siat-status` sobre la factura existente.
Si la factura ya fue creada y la emisión falla, el error incluye `invoiceId`
y el header `Location` para consultar ese documento sin duplicarlo.
Al restablecerse la conexión, el registro del evento significativo completa ese
mismo evento local con su fecha de fin y el código de recepción del SIAT.

Limitación de la beta: una factura `REJECTED` no se reencola. Corrija el payload
y cree una factura nueva; la factura rechazada se conserva para auditoría.
Los reintentos operativos usan el ID existente; outbox deduplica únicamente
emisiones pendientes, conservando el historial de eventos publicados.

El sector 30 no admite emisión individual: use
`POST /v1/siat/bulk/{posId}` y su operación de validación.
Intentar emitirlo por `/v1/invoices/emit` devuelve una validación local.

### Sectores y campos disponibles

`GET /v1/invoices/sectors` devuelve los perfiles de la versión instalada de
`go-siat`, incluyendo `camposDatosSector` para `data` y
`camposDatosSectorDetalle` para `items[].data`. Cada campo incluye tipo,
obligatoriedad y etiqueta. El esquema se completa con los setters del SDK; no
es necesario añadir manualmente cada campo a un DTO distinto por sector.

`estado` clasifica cada perfil como `soportado` o `experimental` para la beta.
El booleano `soportado` se conserva por compatibilidad y significa cobertura
técnica del constructor, no homologación. Un sector `experimental` forma parte
del catálogo y puede evolucionar a partir del feedback de integración, pero no
se presenta como homologado.
`emisionIndividual` y `emisionMasiva` indican los canales posibles.
`habilitado` se calcula siempre para el tenant autenticado y refleja su catálogo
sincronizado de actividades/documentos. El endpoint ignora selectores de tenant
en query string.

Hay 50 códigos con constructor y 51 perfiles (dos layouts del sector 24).
El 33 sigue requiriendo XML externo mediante `/invoices` con `archivo`,
`hashArchivo` y `cuf`: el SDK instalado no tiene constructor para él.
El 52 solo admite modalidad electrónica. No se sustituyen sectores entre sí.

Ejemplos y límites: [Integración multisector](invoicing-sectors.md).

### Listado de facturas del espacio autenticado

`GET /v1/invoices` devuelve una sola página del tenant autorizado por la sesión
o API key. `posId` es opcional; omitirlo incluye todos sus puntos de venta.

```http
GET /v1/invoices?status=PENDING,SENDING&q=Cliente&limit=20&offset=0
```

`status` acepta uno o varios estados separados por coma. `q` busca en número de
factura, CUF, nombre y documento del receptor. `from`/`to` conservan el formato
RFC3339. La paginación se ejecuta en el servidor: `limit` tiene un valor por
defecto de 50 y un máximo de 200; `total` corresponde al filtro completo. El panel
solicita solo su página visible y nunca recorre el historial ni enumera los POS
para reconstruir un listado. Mantener backend y panel actualizados juntos para
usar este contrato; los clientes existentes que envían `posId` siguen funcionando.

### Compatibilidad

Las operaciones existentes de consulta, XML, estado SIAT, anulación están disponibles con el prefijo `/v1`, por ejemplo:

- `GET /v1/invoices/{id}`
- `GET /v1/invoices/{id}/xml`
- `GET /v1/invoices/{id}/siat-status`
- `POST /v1/invoices/{id}/annul`

Los demás módulos registrados también están disponibles bajo `/v1`.

## Errores accionables

Las respuestas de error conservan un envelope estable. `field` se incluye
cuando Supay puede identificar el dato que debe corregirse:

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "el sku es obligatorio",
    "field": "items[].sku",
    "sugerencias": [
      "Revise el tipo, formato y valor del campo indicado.",
      "Revise los campos indicados antes de volver a emitir la factura."
    ],
    "accion": "Corrija el payload y vuelva a enviar la solicitud."
  }
}
```

Los clientes deben programar contra `code`; `message`, `sugerencias` y
`accion` son texto explicativo y pueden evolucionar sin romper el contrato.

## Convenciones para integradores

Los cuerpos JSON, respuestas y parámetros de consulta usan `camelCase`.
El identificador del punto de venta es siempre `posId`; `companyId`, `branchId`,
`customerId`, `invoiceId` y `batchId` siguen la misma convención. El tenant se
resuelve con la credencial; las operaciones SIAT no piden `companyId` en la ruta.
Los nombres sectoriales dentro de `data` e `items[].data` conservan el contrato SIAT.

Las rutas de operaciones SIAT usan `/sync`, `/events`, `/sign`, `/packages`,
`/bulk` y `/adjustments`. El registro de compras/RCV queda fuera del MVP y sus rutas `/purchases` y variantes legadas ya no se exponen. Se eliminaron los endpoints de borrador,
preview y emisión por ID, junto con `/internal/companies` y `BACKEND_SECRET`.
En self-hosted, cree una empresa con `POST /v1/auth/companies` usando Bearer y
después cree su API key en `/v1/companies/{id}/api-keys`.
En cloud, el caller administrativo usa `POST /v1/internal/companies` con un
ID token Google de la cuenta autorizada. Este contrato interno conserva
`auth_organization_id` y `business_name` en snake_case; no es una ruta pública
de registro de usuarios. Consulte [el contrato cloud](better-auth-cloud.md).
