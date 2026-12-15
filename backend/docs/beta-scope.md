# Alcance congelado de la beta

Este documento fija el contrato operativo de la beta abierta. Cambiar este
alcance requiere una decisión explícita de producto; no debe ocurrir como efecto
colateral de un cambio técnico.

## Flujo soportado el día 1

El camino crítico de una integración es:

1. Crear el tenant por el flujo de su modalidad: self-hosted usa
   `POST /v1/auth/companies` con sesión JWT; nuestro cloud en Google Cloud Run
   usa el aprovisionamiento administrativo `POST /v1/internal/companies` con
   ID token Google. Ver [contrato cloud](better-auth-cloud.md).
2. Conservar la API key devuelta y enviarla como `X-API-Key`.
3. Crear una factura con `POST /v1/invoices` o crearla y emitirla de forma
   síncrona con `POST /v1/invoices/emit`.
4. Consultar la factura con `GET /v1/invoices/{id}` y su estado fiscal con
   `GET /v1/invoices/{id}/siat-status`.
5. Descargar sus artefactos con `GET /v1/invoices/{id}/xml` y
   `GET /v1/invoices/{id}/pdf`.
6. Anularla con `POST /v1/invoices/{id}/annul`.

`GET /v1/invoices/sectores` publica todos los perfiles que compila la versión
instalada. El campo `estado` siempre vale `soportado` o `experimental`;
`soportado` se mantiene además como booleano por compatibilidad. Esta marca
describe cobertura técnica, no homologación ni habilitación tributaria de un
tenant. Los fallos SIAT de perfiles experimentales son feedback de producto.

## Matriz de despliegue

### Self-hosted

- `DEPLOYMENT_MODE=selfhosted` es el valor predeterminado.
- `STORAGE_DRIVER=local` es el valor predeterminado.
- Los secretos pueden seguir viniendo de `.env`.
- `AUTO_MIGRATE=true` continúa siendo válido para una única réplica.
- La imagen debe seguir pudiendo ejecutar web y trabajos en un solo contenedor.

### SaaS beta

- Exclusivamente nuestro servicio administrado en Google Cloud Run, con Neon externo.
- Se despliega un único servicio con web y River juntos.
- Usa CPU asignada fuera de requests y mínimo una instancia para los trabajos de fondo.
- Usa `DEPLOYMENT_MODE=cloud` y almacenamiento privado Cloudflare R2.
- `AUTO_MIGRATE=false`; un Cloud Run Job ejecuta `/app/supay-migrate` antes de
  actualizar el servicio.
- El pool PostgreSQL usa 10 conexiones abiertas por instancia por defecto y no
  acepta más de 15 en modo cloud.
- Las restricciones exclusivas del SaaS solo pueden activarse con
  `DEPLOYMENT_MODE=cloud`; nunca deben endurecer globalmente el modo self-hosted.

## Fuera del alcance de la beta

- Worker dedicado con CPU siempre asignada.
- Emisión asíncrona pública con respuesta `202`.
- Observabilidad OTel completa.
- Migración decimal dual-write completa.
- Despliegue canary 90/10.
- Operación de instalaciones self-hosted de terceros.

Estos recortes históricos no sustituyen los criterios del
[plan de producción](../PLAN_FIXES_4_CRITICOS_CLOUDRUN.md). El aislamiento tenant,
la integridad fiscal y la recuperación de los flujos ofrecidos son obligatorios.
