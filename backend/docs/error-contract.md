# Contrato de errores compartido

Backend y dashboard usan el mismo problema estructurado. Los cambios son
aditivos: se mantienen los códigos, `details`, `invoiceId`, `accion` y
`sugerencias` existentes. Los clientes deben decidir por códigos y campos,
no comparando textos en español.

```json
{
  "error": {
    "code": "CONFLICT",
    "reason": "CATALOG_NOT_READY",
    "message": "No se puede crear la factura: el catálogo actividades no tiene una sincronización exitosa vigente (máximo 24 horas).",
    "operation": "invoice.create",
    "field": "catalogs.actividades",
    "accion": "Sincronice el catálogo indicado para este punto de venta y revise sus observaciones si el SIAT lo rechaza.",
    "sugerencias": ["Revise el estado de sincronización de los catálogos."],
    "requestId": "referencia-de-la-solicitud",
    "retryable": false
  }
}
```

## Significado y responsabilidades

- `code`: categoría estable: `VALIDATION_ERROR`, `CONFLICT`, `NOT_FOUND`,
  `UNAUTHORIZED`, `FORBIDDEN`, `SIAT_REJECTED`, `SIAT_UNAVAILABLE`, `INTERNAL`,
  `RATE_LIMITED` o `METHOD_NOT_ALLOWED`.
- `reason`: motivo específico para diagnóstico. Si no hay uno más preciso,
  coincide con `code`. Actualmente distingue `CATALOG_NOT_READY`,
  `SIAT_SYNC_REJECTED`, `DATABASE_SCHEMA_MISMATCH`, `DATABASE_ERROR`,
  `DUPLICATE_RECORD`, `RELATED_RECORD_CONFLICT`, `OPERATION_TIMEOUT`, `FISCAL_PREPARATION_FAILED` y
  `CREDENTIAL_PERSISTENCE_FAILED`.
- `message`: explicación pública de lo ocurrido; nunca una consulta SQL,
  credencial, cuerpo XML o excepción interna arbitraria.
- `operation` y `field`: opcionales, publicados cuando la capa que conoce el
  contexto puede identificarlos. No deducir una causa fiscal no informada.
- `accion` y `sugerencias`: siguiente paso y comprobaciones sugeridas. Una
  sugerencia de revisar credenciales no afirma que hayan vencido.
- `details`: observaciones del proveedor con `{code: number, message: string}`.
  Conservar códigos y mensajes conocidos; no inventarlos cuando el SDK no los
  expone. El cliente acepta también mapas de errores por campo para hosts
  anteriores.
- `requestId`: la misma referencia de `X-Request-ID`, visible en respuesta,
  panel y registros del servidor. El middleware de la API la asigna.
- `invoiceId`: factura ya creada/identificada, cuando exista. Ante respuesta
  incierta, consultar ese recurso antes de emitir otra factura.
- `retryable`: indicación de disponibilidad temporal, no permiso para repetir
  una mutación. Vale `true` para indisponibilidad SIAT y límite de solicitudes;
  consultar estado antes de repetir una operación fiscal. `false` no impide
  volver a consultar después de corregir los datos o la configuración.

Los fallos HTTP sin JSON —por ejemplo, los de un proxy— se normalizan en el
cliente como `HTTP_ERROR`, con estado y referencia del encabezado. Los fallos
de conexión conservan `NETWORK_ERROR`; no se puede obtener un request ID de
una respuesta que nunca llegó.

## Fallos parciales y SIAT

Sincronización y setup mantienen su respuesta de resultados. Cuando hay
fallos, cada entrada de `errors[]` contiene `operation`, el texto compatible
`error` y `problem` con el mismo esquema del problema HTTP. La respuesta
superior incluye `requestId`. HTTP 200 **no implica** que todas las operaciones
fueron correctas: revisar `success`, `errors[]` y las transacciones fiscales.

El adaptador del dashboard convierte esos problemas a `HostError`, conserva
observaciones y acciones, y los presenta incluso en consumidores que solo
leen `error.message`. `summary` conserva el mensaje principal sin formato;
las propiedades `reason`, `operation`, `requestId`, `observations`, `field`,
`action`, `suggestions`, `invoiceId` y `retryable` permiten vistas específicas.
El formato se comparte entre el panel self-hosted y los hosts que utilizan
la clase común `HostError` del paquete dashboard. Otros hosts deben entregar
ese contexto al construirla.

En sincronizaciones rechazadas cuyo modelo SDK no expone el motivo, se indica
explícitamente esa limitación, la operación afectada y qué comprobar. No se
atribuye automáticamente el rechazo a un token, CUIS o ambiente incorrectos.

## Diagnóstico del servidor

Buscar por `request_id`. El registro de error conserva `error_code`, `reason`,
`operation`, la cadena de tipos `cause_types`, `sql_state` cuando existe y una
huella `failure_fingerprint` de la causa para agrupar fallos iguales. Estos
campos sobreviven al filtro de datos sensibles. No se eliminó ese filtro ni
se registran textos internos arbitrarios. Los errores desconocidos mantienen
una explicación pública genérica y una referencia; añadir contexto seguro al
punto donde se conoce la operación permite mejorar su diagnóstico.

Los casos de negocio que necesiten contexto deben envolver su causa en
`domain.OperationError`, con motivo estable, mensaje público y acción. No
reempaquetar todas las excepciones como `error interno` ni exponer `err.Error()`
de dependencias sin clasificar. Las causas permanecen accesibles con
`errors.Is/As`.

## Comprobaciones

Las pruebas cubren correlación cuerpo/registro, clasificación de base de datos
y timeout, causas envueltas, ausencia de datos sensibles, recuperación JSON de
panic, errores parciales y conservación de observaciones y acciones en el
cliente. La suite de sectores E2E tiene un fallo previo independiente sobre
habilitación de sectores; no se modificó como parte de este contrato.
