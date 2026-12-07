# Supay

**Plataforma open source para facturación electrónica en Bolivia.**

Supay reúne una API fiscal, un dashboard web y un motor de integración con el SIAT/SIN para aplicaciones de facturación, ERP y POS.

![Go](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white)
![License](https://img.shields.io/badge/license-SupayAPI%20v1.0-blue)

> [!IMPORTANT]
> Supay es software experimental y todavía no está homologado oficialmente por el SIN. Las pruebas de homologación pueden ejecutarse en ambiente PILOTO, pero el contador oficial del portal del SIN es la fuente de verdad.

## Qué incluye

- API HTTP versionada bajo `/v1`, con API keys por empresa y JWT para el dashboard.
- Emisión fiscal individual, anulación, reversión, consulta de estado y descarga de XML/PDF.
- Adaptador SIAT basado en `go-siat`, con perfiles sectoriales, firmas XAdES, CUIS/CUFD y catálogos sincronizados.
- CUFD/CUIS y certificados con renovación y alertas programadas.
- Contingencia offline, recuperación automática y procesamiento de lotes.
- Compras, documento de ajuste, eventos significativos y auditoría de operaciones fiscales.
- Dashboard reutilizable en `@supay/dashboard`, disponible para despliegues self-hosted y cloud.
- PostgreSQL 16, migraciones con `golang-migrate`, cola River y almacenamiento local o Cloudflare R2.
- Prometheus, Grafana, logs estructurados y observabilidad por request.

## Arquitectura

```mermaid
flowchart LR
    Client["POS / ERP"] -->|X-API-Key| API
    Dashboard["Dashboard React"] -->|Bearer JWT + X-Company-ID| API

    API["Supay API - Go / Chi"] --> Auth["Auth y tenancy"]
    API --> Domain["Use cases"]
    Domain --> Fiscal{{"FiscalService"}}
    Fiscal --> SIAT["Adaptador SIAT"]
    Fiscal -.-> Sandbox["Sandbox fiscal"]
    SIAT --> SIN["Servicios SOAP del SIN"]

    Domain --> PG["PostgreSQL"]
    Domain --> River["River queue"]
    Domain --> Storage["XML/PDF local o R2"]
    Domain --> Email["Email / Cloud Tasks"]
```

El módulo Go se encuentra en `backend/`; las capas principales siguen el flujo `domain -> usecase -> port -> adapter/delivery`. El frontend empaqueta el paquete compartido `@supay/dashboard`.

## Requisitos

- Docker y Docker Compose, o PostgreSQL 16 local.
- Go 1.25 o superior para ejecutar el backend sin Docker.
- Node.js 22 y pnpm 11.9 o superior para frontend y paquete de dashboard.
- Credenciales y acceso a los servicios SIAT para operaciones fiscales reales.

## Inicio rápido con Docker

Desde la raíz del repositorio:

```bash
git clone https://github.com/supay8/supay.git
cd supay

cp backend/.env.example backend/.env
cp .env.example .env
```

Edita `backend/.env` y configura al menos:

```env
DATABASE_URL=postgresql://postgres:password@localhost:5432/supay?sslmode=disable
JWT_SECRET=<secreto-aleatorio-de-al-menos-32-caracteres>
JWT_ISSUER=supay-selfhosted
CORS_ALLOWED_ORIGINS=http://localhost:3000,http://127.0.0.1:3000
ENCRYPTION_KEY=<clave-AES-GCM-base64>
DEPLOYMENT_MODE=selfhosted
STORAGE_DRIVER=local
STORAGE_SIGNING_SECRET=<secreto-aleatorio-de-al-menos-32-caracteres>
SIAT_AMBIENTE=2
SIAT_MODALIDAD=1
SIAT_CODIGO_SISTEMA=<codigo-asignado>
AUTO_MIGRATE=true
```

Levanta el stack self-hosted:

```bash
docker compose --profile selfhosted up -d --build
```

Servicios disponibles por defecto:

| Servicio | URL |
|---|---|
| Dashboard | <http://localhost:3000> |
| API | <http://127.0.0.1:8081> |
| Health | <http://127.0.0.1:8081/health> |
| Métricas | <http://127.0.0.1:8081/metrics> |
| PostgreSQL | `127.0.0.1:5432` |

Compose publica PostgreSQL y la API solo en loopback. Las variables de publicación se pueden ajustar en `.env`.

Para despliegue cloud con Cloudflare R2 y migraciones gestionadas, consulta [Cloud Run](./backend/deploy/cloudrun/README.md).

## Desarrollo local

Backend:

```bash
cd backend
go mod download
go run ./cmd/server
```

Frontend y dashboard:

```bash
pnpm install
pnpm dev
```

El comando `pnpm dev` usa Turborepo; para ejecutar solo el host puedes usar:

```bash
pnpm --filter frontend dev
```

## Configuración inicial

En self-hosted puedes registrar el usuario y crear una empresa desde la API:

```bash
BASE=http://127.0.0.1:8081

TOKEN=$(curl -sS -X POST "$BASE/v1/auth/signup" \
  -H "Content-Type: application/json" \
  -d '{"name":"Ada Lovelace","email":"ada@example.com","password":"una-clave-segura"}' \
  | jq -r '.accessToken')

COMPANY_ID=$(curl -sS -X POST "$BASE/v1/auth/companies" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"nit":"123456789","businessName":"Mi Empresa","ambiente":"PILOTO","modalidad":1,"municipio":"La Paz"}' \
  | jq -r '.id')

API_KEY=$(curl -sS -X POST "$BASE/v1/companies/$COMPANY_ID/api-keys" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"name":"integracion-principal"}' \
  | jq -r '.apiKey')

curl -H "X-API-Key: $API_KEY" "$BASE/v1/invoices/sectors"
```

La API key se muestra una sola vez y queda asociada a una empresa. Después del bootstrap, el flujo operativo habitual es:

1. Crear sucursal.
2. Crear punto de venta.
3. Cargar el certificado P12.
4. Ejecutar el setup SIAT del POS.
5. Sincronizar catálogos.
6. Emitir una factura.

## Uso de la API

Las integraciones utilizan `X-API-Key`. El dashboard utiliza `Authorization: Bearer <JWT>` y `X-Company-ID`.

Ejemplo mínimo de emisión:

```bash
curl -X POST "$BASE/v1/invoices/emit" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "posId": "<pos-id>",
    "customer": {
      "documentType": "ci",
      "documentNumber": "1234567",
      "name": "Ada Lovelace"
    },
    "items": [{
      "sku": "PLAN-PRO",
      "description": "Plan profesional",
      "codigoProductoSin": 5113100,
      "unidadMedida": 58,
      "quantity": 1,
      "price": 150
    }],
    "invoiceType": "sale",
    "sector": "auto",
    "data": {}
  }'
```

### Endpoints principales

| Área | Ruta |
|---|---|
| Auth | `POST /v1/auth/signup`, `POST /v1/auth/login`, `GET /v1/auth/me` |
| Empresas | `POST/GET /v1/auth/companies`, `GET/PATCH /v1/companies/{id}` |
| API keys | `POST/GET/DELETE /v1/companies/{id}/api-keys` |
| Facturas | `POST /v1/invoices/emit`, `GET /v1/invoices`, `GET /v1/invoices/{id}` |
| Documentos | `GET /v1/invoices/{id}/xml`, `GET /v1/invoices/{id}/pdf` |
| SIAT | `POST /v1/siat/setup/{posId}`, `POST /v1/siat/sync/{posId}` |
| Sectores | `GET /v1/invoices/sectors` |
| Lotes y contingencias | `GET /v1/siat/batches`, `GET /v1/siat/contingencies` |
| Uso de API | `GET /v1/api/usage`, `GET /v1/api/requests` |

Las rutas sin prefijo `/v1` pueden existir temporalmente por compatibilidad, pero no forman parte del contrato público estable.

Consulta el [contrato completo de la API](./backend/docs/api-v1.md) y el [detalle de sectores](./backend/docs/invoicing-sectors.md).

## Flujo de emisión

```text
POST /v1/invoices/emit
  -> valida tenant, snapshot y datos sectoriales
  -> reutiliza CUFD vigente o lo renueva
  -> genera CUF, XML y firma XAdES
  -> intenta emitir contra el SIAT
      -> ACCEPTED / OBSERVED
      -> SIAT_REJECTED con details[]
      -> OFFLINE ante caída/timeout, con contingencia para reenvío
```

Los documentos XML/PDF se guardan en disco o R2 según `STORAGE_DRIVER`. Las descargas requieren pertenecer a la empresa dueña de la factura.

## Almacenamiento y respaldos

El modo self-hosted usa `STORAGE_DRIVER=local` por defecto. Los XML/PDF quedan en el volumen Docker `filedata`; los PDF legacy también pueden existir bajo `storage/`.

Un respaldo completo debe incluir:

1. El dump de PostgreSQL.
2. El volumen `filedata`.
3. Las variables secretas necesarias para restaurar cifrado y autenticación.

Ejemplo de respaldo PostgreSQL:

```bash
POSTGRES_PASSWORD=postgres \
BACKUP_DIR=./backups/postgres \
./scripts/self-hosted-backup.sh
```

Después de desplegar puedes ejecutar el smoke test:

```bash
API_URL=http://127.0.0.1:8081 \
SMOKE_API_KEY=<api-key> \
SMOKE_INVOICE_JSON='<payload-json>' \
./scripts/self-hosted-smoke.sh
```

R2 se habilita con `STORAGE_DRIVER=r2` y las variables `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET` y, opcionalmente, `R2_ENDPOINT`.

## Tests

Backend:

```bash
cd backend
go test -race ./...
go vet ./...
```

Las pruebas de integración de PostgreSQL usan `TEST_DATABASE_URL`:

```bash
TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/supay_test?sslmode=disable \
go test ./...
```

Frontend y dashboard:

```bash
pnpm typecheck
pnpm lint
pnpm test
pnpm build
```

Homologación local de paquetes:

```bash
node --test tests/paquetes_vi.test.mjs tests/paquetes_vi_validacion.test.mjs
```

CI del backend ejecuta tests con race detector, vet, verificación de SDK generado y linter de arquitectura en `.github/workflows/backend-ci.yml`.

## Estado del proyecto

| Área | Estado |
|---|---|
| Multi-tenancy y API keys | Implementado |
| JWT self-hosted y Better Auth cloud | Implementado |
| Emisión, anulación y reversión | Implementado |
| CUIS, CUFD y certificados | Implementado |
| Contingencia y recuperación | Implementado |
| Paquetes, compras y ajustes | Implementado |
| Observabilidad y auditoría | Implementado |
| Storage local y R2 | Implementado |
| Dashboard React | Implementado |
| SDK TypeScript | Pendiente |
| Homologación oficial del SIN | Pendiente |

## Estructura

```text
.
├── backend/
│   ├── cmd/                  # server, migrate, seed y trabajos operativos
│   ├── internal/
│   │   ├── domain/           # entidades y reglas fiscales
│   │   ├── usecase/          # casos de uso
│   │   ├── ports/            # puertos del dominio
│   │   ├── adapters/siat/    # integración con el SIAT
│   │   ├── delivery/http/    # router, middleware y módulos HTTP
│   │   ├── repository/       # PostgreSQL y migraciones
│   │   └── storage/          # almacenamiento local y R2
│   ├── deploy/               # Cloud Run y observabilidad
│   └── docs/                 # API, arquitectura y operación
├── frontend/                 # host Vite
├── packages/dashboard/       # paquete compartido @supay/dashboard
├── docs/                     # runbooks de self-hosted, cloud y piloto
├── scripts/                  # ejecución, smoke tests y backups
└── docker-compose.yml        # perfiles selfhosted, cloud y storage-test
```

## Documentación

- [API v1](./backend/docs/api-v1.md)
- [Sectores e invoicing](./backend/docs/invoicing-sectors.md)
- [Arquitectura](./backend/docs/architecture.md)
- [Diseño de base de datos](./backend/docs/database-design.md)
- [Contingencia automática](./backend/docs/contingencia-automatica.md)
- [Monitoreo y API usage](./backend/docs/api-monitoring.md)
- [Despliegue self-hosted](./docs/SELF_HOSTED.md)
- [Despliegue cloud](./backend/deploy/cloudrun/README.md)
- [Observabilidad](./backend/docs/observability.md)
- [Plan y roadmap](./backend/PLAN.md)

## Contribuir

```bash
git checkout -b feature/nueva-funcionalidad
# realiza y verifica los cambios
git commit -m "feat: describe el cambio"
git push origin feature/nueva-funcionalidad
```

Antes de enviar una integración o cambio fiscal, ejecuta las pruebas relevantes y evita incluir datos reales de certificados, NITs, firmas o respuestas fiscales en fixtures o logs.

Los aportes se distribuyen bajo [SupayAPI License v1.0](./LICENSE.md).

## Licencia

Supay se distribuye bajo **SupayAPI License v1.0**.

Se permite usar, copiar, modificar y distribuir el software, incluso dentro de productos comerciales. No se permite ofrecer Supay o derivados como un servicio/API de facturación competidor para terceros, ni remover avisos de copyright o licencia.

Texto completo: [LICENSE.md](./LICENSE.md).

---

<div align="center">

Hecho en Bolivia para desarrolladores bolivianos.

</div>
