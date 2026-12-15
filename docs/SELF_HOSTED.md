# Supay Self-Hosted

## Resumen

- **selfhosted** = Bring Your Own Infra, con salida a internet (obligatorio para SIAT SOAP). `DEPLOYMENT_MODE=selfhosted` (default).
- **cloud** = exclusivamente nuestro servicio administrado en Google Cloud Run, con Neon externo y R2 privado. `DEPLOYMENT_MODE=cloud`.

Una instalación que el usuario administra en su cuenta de Google Cloud, AWS,
Azure u otro proveedor sigue usando `selfhosted`. Elegir R2 o PostgreSQL externo
no cambia el modo y no obliga a configurar Better Auth ni servicios de Google.

PDFs/XML: `STORAGE_DRIVER=local` es el default self-hosted. `r2` queda disponible como opción explícita; el SaaS cloud lo exige. La aplicación falla al arrancar si el driver elegido está incompleto.

## Quickstart selfhosted (disco por defecto)

```bash
cp backend/.env.example backend/.env
# Edita backend/.env: JWT_SECRET, ENCRYPTION_KEY, STORAGE_SIGNING_SECRET y SIAT_*.
# DATABASE_URL dentro de Compose es configurado por docker-compose.yml.
docker compose --profile selfhosted up --build
# o con wrapper legacy:
./scripts/run.sh --build
# PDF queda en ./storage/pdfs/{id}.pdf tras POST /invoices/{id}/emit
```

`docker-compose.yml` ya configura `AUTO_MIGRATE=true` para la única réplica, escucha internamente en `8080` y publica `8081` por defecto. También mapea `./storage:/app/storage` y fija `STORAGE_PATH=/app/storage` (certificados `.p12` cifrados, XML y PDF).

## R2 opcional

```bash
# backend/.env
STORAGE_DRIVER=r2
R2_ACCOUNT_ID=...
R2_ACCESS_KEY_ID=...
R2_SECRET_ACCESS_KEY=...
R2_BUCKET=supay-pdfs
# R2_ENDPOINT opcional, default https://<account>.r2.cloudflarestorage.com
```

```bash
docker compose --profile selfhosted up --build
```

## Backup nocturno

Ejecute `scripts/self-hosted-backup.sh` desde el host con `pg_dump` instalado. El
script crea dumps custom con timestamp en `./backups/postgres` y falla si no se
define `POSTGRES_PASSWORD`.

Ejemplo de cron a las 02:00 UTC:

```cron
0 2 * * * cd /srv/supay && POSTGRES_PASSWORD='...' BACKUP_DIR=/srv/backups/supay ./scripts/self-hosted-backup.sh >>/var/log/supay-backup.log 2>&1
```

Proteja el archivo de cron y el directorio de backups; el dump contiene NITs y
credenciales relacionadas con la operación fiscal.

## Smoke después del despliegue

Con el backend levantado, `scripts/self-hosted-smoke.sh` comprueba health, emite
una factura, descarga XML/PDF desde el almacenamiento local y anula la factura.
El script obtiene el ID de la respuesta de emisión y verifica el contenido de
ambas descargas. Use una API key, un POS con CUFD vigente en PILOTO y datos de
prueba; no lo ejecute con NITs reales. Requiere `curl` y `jq` en el host.

```sh
API_URL=http://localhost:8081 \
SMOKE_INVOICE_JSON='...' \
SMOKE_API_KEY='...' \
./scripts/self-hosted-smoke.sh
```

Opcionalmente defina `SMOKE_ANNUL_REASON` (default `1`) para seleccionar el
motivo SIAT. Cada ejecución del smoke crea una factura nueva.

`internal/pdf/storage_r2.go` usa la API S3 compatible. Configurar `r2` nunca degrada silenciosamente a almacenamiento noop: credenciales o bucket faltantes detienen el arranque.

El despliegue SaaS en Cloud Run está documentado en `backend/deploy/cloudrun/README.md`; allí `DEPLOYMENT_MODE=cloud` exige R2 y las migraciones se ejecutan mediante un Job separado.

## Compose profiles

El profile `cloud` se conserva por compatibilidad histórica. No representa el
despliegue productivo administrado: para Google Cloud Run use exclusivamente
[`backend/deploy/cloudrun/README.md`](../backend/deploy/cloudrun/README.md).

- Único `docker-compose.yml` con `profiles: ["selfhosted","cloud"]`.
- `postgres` y `api` llevan ambos profiles, comparten definición (no duplicación).
- Fuente de verdad en Go: `internal/config/config.go:Load()`.

## Variables

| Var | Default | Notas |
|-----|---------|-------|
| `DEPLOYMENT_MODE` | `selfhosted` | `selfhosted|cloud` |
| `SELF_HOSTED` | - | Legacy alias `true|1` => `selfhosted` |
| `STORAGE_DRIVER` | `local` | `local|r2`; cloud exige `r2` |
| `STORAGE_PATH` | `/app/storage/pdfs` (container) | Solo `local` |
| `R2_*` | - | Necesario cuando `STORAGE_DRIVER=r2` |
| `AUTO_MIGRATE` | `true` en Compose | Válido solo para self-hosted de una réplica |
| `DB_MAX_OPEN` | `60` self-hosted | Opcional; Cloud Run usa `10` y rechaza valores mayores a `15` |

## Verificación

```bash
go vet ./...
go test ./internal/pdf -v
# Emitir genera PDF en disco automáticamente:
curl -X POST -H "X-API-Key: $API_KEY" http://localhost:8081/invoices/{id}/emit
ls ./storage/pdfs/{id}.pdf
curl -H "X-API-Key: $API_KEY" http://localhost:8081/invoices/{id}/pdf --output factura.pdf
```
