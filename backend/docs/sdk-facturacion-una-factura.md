# Emitir una factura con una sola operación

Autentique la integración con `X-API-Key` y envíe `POST /v1/invoices/emit`:

```json
{
  "posId": "5226da47-74da-4b27-a26d-892c62fa6d26",
  "customer": {"documentType": "ci", "documentNumber": "1234567", "name": "Ada Lovelace"},
  "items": [{"sku": "PLAN-PRO", "description": "Plan profesional", "codigoActividad": "101010", "codigoProductoSin": 5113100, "unidadMedida": 58, "quantity": 1, "price": 150}]
}
```

La misma llamada valida el payload, guarda el snapshot fiscal y emite. Consulte
el resultado con `GET /v1/invoices/{id}`; descargue XML o PDF con `/{id}/xml`
o `/{id}/pdf`. `Location` contiene la URL de consulta de la factura.

Cada emisión crea una factura nueva. Ante un resultado incierto, consulte la
factura existente y su `/{id}/siat-status` antes de repetir la operación.
Los estados `OFFLINE` se concilian mediante eventos y paquetes.

No hay preview, creación de borrador ni emisión por ID en el contrato público.
El catálogo de perfiles está en `GET /v1/invoices/sectors`.
Los filtros del listado usan `GET /v1/invoices?posId=<uuid>`. `posId` es opcional: sin él se pagina todo el espacio autenticado. Se pueden enviar `status=PENDING,SENDING`, `q`, `limit` y `offset`; cada consulta devuelve una sola página.

Consulte [API v1](api-v1.md) para pagos, ajustes, sectores y autenticación.
