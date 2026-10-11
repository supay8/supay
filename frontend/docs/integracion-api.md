# Panel administrativo y API v1

El panel self-hosted usa `VITE_API_URL` como base de la API. Admite una URL absoluta o un prefijo del proxy, por ejemplo `/api`. El adaptador agrega `/v1`; la base no debe incluirlo.

La sesión humana usa Bearer y la empresa activa usa `X-Company-ID`. Las API keys se generan en Seguridad para integraciones externas: no deben incluirse en variables `VITE_`, que se publican en el JavaScript del navegador. El host reutilizable permite API key para integraciones, pero prioriza la sesión humana cuando existe. Token y claves del host se conservan en `sessionStorage`; se eliminan las credenciales antiguas de `localStorage`. Cerrar sesión limpia ambas credenciales y la empresa seleccionada.

El modelo compartido del dashboard conserva sus nombres `snake_case` para compatibilidad con otros hosts. El adaptador self-hosted transforma los cuerpos y consultas a `camelCase` y las respuestas al modelo del panel. `point_of_sale_id` corresponde a `posId`. Los diccionarios fiscales `data` de emisión no se transforman; multipart mantiene `p12_file` y `p12_password` según el contrato del backend.

Las vistas de facturas de toda la empresa consultan sus puntos de venta y agregan las páginas, porque `/v1/invoices` exige `posId`. La búsqueda y la selección de varios estados se aplican sobre esos resultados. Los filtros de día usan Bolivia (UTC−4). Esta agregación puede resultar costosa con grandes volúmenes: una futura consulta paginada de toda la empresa en el backend permitiría evitarla.

El panel incluye catálogos paramétricos, actividades CAEB, documentos sectoriales, productos SIN paginados, registro de eventos, firma XML, paquetes, masiva y compras TAR.GZ. Los lotes se validan por `batchId`, no por código de recepción; el adaptador conserva todos los IDs cuando una selección genera varios lotes y rechaza respuestas con errores parciales. Compras envía archivo Base64 y SHA-256 junto con gestión, periodo y cantidad de facturas.

El host expone también eliminación de empresa, renovación de certificado y consulta de perfiles y catálogos SIAT. La operación de ajustes se conserva para compatibilidad con la ruta deprecada del backend; las integraciones nuevas deben emitir ajustes por `/v1/invoices/emit`. Las operaciones retiradas de borrador, previsualización, emisión por ID y bootstrap interno fallan localmente con `NOT_SUPPORTED`.

## Verificación

- `pnpm --filter frontend test`: contratos HTTP con transporte simulado, cuerpos, rutas, paginación, errores, descargas y almacenamiento de sesión.
- `pnpm --filter @supay/dashboard test`: validaciones y nombres visibles.
- `pnpm --filter @supay/dashboard typecheck` y `lint`.
- Compilar dashboard antes del frontend: `pnpm --filter @supay/dashboard build` y `pnpm --filter frontend build`.
- Backend: `go test ./internal/delivery/http/... ./internal/usecase/...` desde `backend`.

Estas verificaciones no sustituyen una prueba de aceptación con una empresa piloto, su certificado y credenciales SIAT. La verificación visual requiere un navegador disponible.
