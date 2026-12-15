# 👹 Supay

<div align="center">

### Plataforma Open Source para Facturación Electrónica en Bolivia 🇧🇴

**Multi-tenant · SIAT · SOAP · XML · CUIS · CUFD · Go · React · PostgreSQL · River**

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go"/>
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=for-the-badge&logo=react&logoColor=black" alt="React"/>
  <img src="https://img.shields.io/badge/PostgreSQL-4169E1?style=for-the-badge&logo=postgresql&logoColor=white" alt="PostgreSQL"/>
  <img src="https://img.shields.io/badge/go--siat-v1.0.0-00ADD8?style=for-the-badge" alt="go-siat"/>
  <img src="https://img.shields.io/badge/License-SupayAPI%20v1.0-blue?style=for-the-badge" alt="SupayAPI License v1.0"/>
  <a href="https://github.com/brandsrx/supay/actions/workflows/ci.yml"><img src="https://github.com/brandsrx/supay/actions/workflows/ci.yml/badge.svg" alt="CI"/></a>
</p>

---

**Supay es una plataforma SaaS multi-tenant y self-hostable que abstrae toda la complejidad del SIAT (SIN) para que integres facturación electrónica moderna sin pelearte con SOAP, XML, firmas XAdES, CUIS/CUFD ni contingencias.**

</div>

---

## ✨ ¿Qué es Supay?

Supay no es solo un SDK. Es **una API + Dashboard + motor fiscal** pensada para que cada empresa (tenant) emita sus propias facturas ante el SIAT con sus propias credenciales, certificados y puntos de venta.

<table>
<tr>
<td width="50%">

### 😵 Sin Supay

* XML manual por sector
* SOAP + WSDLs del SIN
* Gestión de CUIS/CUFD por POS
* Firmas XAdES-BES con P12
* CUF + hash + gzip + Base64
* Eventos significativos / contingencia
* 51 códigos sectoriales, cada uno con su XSD
* Catálogos SIN versionados
* Errores SIAT crípticos

</td>
<td width="50%">

### 😎 Con Supay

* `POST /v1/invoices/emit` en una sola operación
* Validación y errores accionables sin tocar SIAT
* CUIS/CUFD auto-renovados por POS
* P12 con cadena completa (AES-256)
* CUF, firma y compresión automáticos
* Emisión síncrona + fallback `OFFLINE` + paquetes
* 52 perfiles sectoriales vía `go-siat` v2
* Catálogos sincronizados por tenant
* Errores accionables con `code`/`field`/`acción`

</td>
</tr>
</table>

> **Estado:** todas las etapas de pruebas del proceso SIAT están completadas en el ambiente **PILOTO** (CUIS/CUFD, catálogos, emisión firmada, anulación, contingencia, paquetes y la etapa VI de 35.500 facturas). Lo único pendiente es la **homologación oficial del SIN**: hasta obtenerla, úsalo en PILOTO o bajo tu propia responsabilidad fiscal. Ver [Estado del proyecto](#-estado-del-proyecto).

> **Modelo de producto:** un usuario se registra en el dashboard (self-hosted: `POST /v1/auth/signup`; cloud: Better Auth) y crea una empresa (`POST /v1/auth/companies`), desde donde genera su `X-API-Key` (`POST /v1/companies/{id}/api-keys`). Todo se aísla por empresa: sucursales, puntos de venta, certificados, clientes, productos, facturas, CUIS/CUFD, auditoría y consumo de API. Las integraciones usan `X-API-Key`; el dashboard usa `Bearer JWT` + `X-Company-ID`.

El contrato público vigente está en [`backend/docs/api-v1.md`](./backend/docs/api-v1.md) y los runbooks operativos en [`docs/`](./docs/).

---

## 🏗️ Arquitectura

```mermaid
flowchart LR
    subgraph Clients
      POS[Tu POS / ERP]
      Dash[Dashboard React]
    end
    POS -- "X-API-Key" --> API
    Dash -- "Bearer JWT + X-Company-ID" --> API

    subgraph API [Supay API - Go + Chi]
      Router[Router Chi + Middleware]
      Auth[Auth<br/>API keys · JWT · Better Auth]
      UC[Usecases]
      FiscalPort{{"FiscalService (puerto)"}}
      Simplifier["InvoiceSimplifier<br/>(valida y normaliza el payload)"]
      Usage["API usage + auditoría"]
    end

    subgraph Adapters
      SIAT["Adapter SIAT<br/>(go-siat v2 + 52 perfiles)"]
      Sandbox["Sandbox (tests/CI)"]
      Storage{{"Storage XML/PDF<br/>(local/R2)"}}
      River["River queue<br/>(PostgreSQL)"]
      Email["Email<br/>(Cloud Tasks + SMTP)"]
    end

    Router --> Auth --> UC --> Simplifier --> FiscalPort
    FiscalPort --> SIAT --> SIN[(SIAT SOAP)]
    FiscalPort -.-> Sandbox
    UC --> River --> Worker[Worker]
    Worker --> SIAT
    UC --> Storage
    UC --> Email
    UC --> Usage

    subgraph DB [PostgreSQL]
      Tenants[(empresas / sucursales / pos)]
      Invoices[(invoices / items / events)]
      Creds[(cuis/cufd history<br/>certificates<br/>catalog_versions)]
      Ops[(api_requests / auditoría<br/>email_notifications / outbox)]
    end
    UC --- DB
    SIAT --- Creds
```

**Principios clave (ver [`backend/docs/architecture.md`](./backend/docs/architecture.md)):**

* **Multi-tenancy por diseño** — el tenant se resuelve desde la credencial: `X-API-Key` para integraciones o `Bearer JWT` + membresía validada contra `X-Company-ID` para el dashboard. Toda query filtra por empresa; nunca se mezclan datos entre tenants.
* **SIAT como adaptador externo** — el dominio no importa `go-siat`. El puerto `FiscalService` (`internal/ports/fiscal.go`) es la única frontera; el adaptador (`internal/adapters/siat`) es reemplazable y hay un `sandbox` determinístico para tests/CI.
* **Emisión síncrona con contingencia oficial** — `POST /v1/invoices/emit` intenta emitir en el mismo request; ante timeout/caída genera `OFFLINE` con `codigoEmision=2`, firma local y `contingency_event_id` para envío posterior por paquete. La recuperación automática reintenta contingencias al volver la conexión.
* **BD normalizada** — FK explícitas, `CHECK` constraints, `catalog_versions`/`catalog_items` versionados, `cufd_history`/`cuis_history`, `contingency_events`, `api_requests`, auditoría de lotes y `outbox` + River.

---

## 🚀 Características

### 🔌 Integración SIAT (vía `go-siat` v1.0.0)

* ✅ **Nueve documentos MVP**: compra-venta (1), alquiler (2), educación (11), servicios básicos (13), hoteles (16), hospitales/clínicas (17), nota crédito-débito (24, `nota_credito_debito`), exportación de servicios (28) y seguros (34). Los demás perfiles se identifican como experimentales. Ver `GET /v1/invoices/sectors`.
* ✅ **CUIS/CUFD y catálogos automáticos** — renovación anticipada en segundo plano y recuperación antes de emitir, incluso tras un reinicio. CUIS según su vigencia; CUFD ~4h antes de vencer. [Funcionamiento y pruebas](./backend/docs/automatic-fiscal-renewal.md).
* ✅ **Firma XAdES-BES** con P12 legacy y moderno (AES-256/PBES2), selección de cert por cadena y normalización DER
* ✅ **CUF + XML + gzip + Base64 + hash** por `utils.CUF`/`CompressAndHash`
* ✅ **Sincronización de catálogos** versionados por tenant (productos SIN, actividades, leyendas, doc sectores, paramétricas)
* ✅ **Verificación de NIT**, **anulación/reversión**, **consulta de estado SIAT**
* ✅ **Rechazos clasificados** — `SIAT_REJECTED` con `details[]` (código y mensaje del SIN) e `invoiceId` cuando ya existe la factura; los códigos se registran sin PII para triage (`siat_rejection_feedback`)
* ✅ **Auditoría fiscal** — lotes, contingencias y validaciones con códigos SIAT, mensajes, hashes y facturas asociadas; detalle por `batchId`/`eventId`
* ✅ **Paquetes, documento de ajuste y contingencia** — se conserva el flujo fiscal existente. Emisión masiva queda fuera del alcance prioritario del MVP; se retiraron las rutas y la pantalla del registro de compras/RCV.
* ✅ **Contingencia automática** + recuperación al restablecerse la conexión + certificados con alertas a 30/15/7 días y auto-transición a `EXPIRED`

El backend consume `github.com/supay8/go-siat v1.0.0`. Esta actualización sustituye la dependencia e imports y conserva el flujo SIAT V2 existente. La versión del módulo Go es independiente de la versión del protocolo SIAT. Esta etapa no incorpora cambios de esquema ni migraciones SQL.

### 🔐 Autenticación y multi-tenancy

* **API keys por empresa** — hash en reposo, scopes, listado y revocación (`/v1/companies/{id}/api-keys`)
* **Usuarios del dashboard** — JWT propio en self-hosted; Better Auth vía JWKS en cloud; una cuenta puede administrar varias empresas
* **Membresías por empresa** — el rol se valida en cada request; nunca se confía en un `company_id` del cliente

### 🛠️ Backend

* **Go 1.26** + **Chi v5** + **clean architecture** (`domain` → `usecase` → `adapters`/`delivery`)
* **PostgreSQL 16** + **golang-migrate** + **GORM** + **Pgx v5**
* **River** (cola sobre PostgreSQL) — dispatcher outbox, workers con backoff, circuit breaker y rate limiting por tenant
* **Módulos HTTP autónomos** (`internal/delivery/http/modules/*`) bajo contrato `Module` + rutas versionadas `/v1`
* **Middlewares:** `TenantAccessMiddleware` (API key o JWT + membresía), `LimitBody` (10MB), CORS, RequestID, Prometheus, `RateLimitIP`
* **Comandos operativos:** `cmd/server`, `cmd/migrate`, `cmd/seed`, `cmd/email-dispatcher`, `cmd/backfill-invoice-xml`, `cmd/homologation-vi-fixtures`, `cmd/test`

### 🖥️ Frontend & Dashboard

* **Vite 8 + React 19 + TypeScript 6 + React Router 7 + TanStack Query**
* **Dashboard** como paquete reutilizable `@supay/dashboard` (`packages/dashboard`) — mismo núcleo para self-hosted y cloud
* **Asistente de configuración** en 4 pasos: datos de la empresa → credenciales (token delegado + certificado `.p12`) → sucursal y punto de venta → conexión con el SIAT (CUIS, catálogos, CUFD). Es reanudable: reutiliza sucursal y POS ya creados si un paso falla
* **Multiempresa** — selector de empresa en el encabezado, entrada de cuenta (`/companies`) y perfil/preferencias personales sin empresa activa
* **Sandbox personal** — integra y prueba sin NIT, token SIAT ni certificado; datos simulados sin validez fiscal (`/sandbox`)
* Páginas: actividad (consumo de API, latencia y estado fiscal), facturas con filtros y detalle, clientes, productos, empresa/sucursales/PDV/preferencias, sectores, catálogos, certificados, conexión SIAT, contingencia, lotes, API keys y cuenta; navegación con búsqueda global
* UI con **shadcn + Tailwind 4 + Base UI**

### 🧪 Calidad y operación

* **Contrato de emisión** — `POST /v1/invoices/emit` valida el snapshot completo (receptor e ítems), resuelve la empresa y persiste antes de tocar el SIAT
* **Errores que enseñan** — `code` + `field` + `sugerencias` + `acción` + `details[]` con las observaciones del SIAT (`internal/delivery/http/errors.go`)
* **Observabilidad** — métricas Prometheus (`/metrics`), logs JSON con request ID y redacción de PII, dashboards Grafana provisionados (`backend/deploy/observability`)
* **Trazabilidad HTTP** — `X-Request-ID` se devuelve y expone por CORS; `api_requests` lo conserva junto al recurso y la latencia
* **Consumo por tenant** — `api_requests` registra endpoint, estado, latencia y recurso sin cuerpos ni PII; el dashboard ofrece resumen, solicitudes y export CSV (`GET /v1/api/usage`, `/v1/api/requests`)
* **Feedback fiscal** — rechazos SIAT con códigos y mensajes accionables; log sanitizado `siat_rejection_feedback` y plantilla de issue para convertirlos en fixtures de regresión
* **Archivos fiscales** — XML y PDF en volumen local o bucket R2 privado, elegidos con `STORAGE_DRIVER`; descargas autenticadas hacen streaming y comprueban la empresa
* **Email de factura (cloud)** — Cloud Tasks publica al pasar a `ACCEPTED`/`OBSERVED`; worker SMTP independiente (`RUN_MODE=email-worker`)
* **Tests** — unitarios + integración (PostgreSQL vía `TEST_DATABASE_URL`) + contrato sandbox SIAT + concurrencia/cola/rate limiting + suites de homologación etapa VI (ver más abajo)

---

## 📁 Estructura del proyecto

```text
supay/
├── backend/                         # API Go (módulo github.com/brandsrx/supay)
│   ├── cmd/
│   │   ├── server/                  # bootstrap: config, DB, container, scheduler
│   │   ├── migrate/                 # migraciones explícitas (Cloud Run Job)
│   │   ├── seed/                    # datos de prueba SIAT
│   │   ├── email-dispatcher/        # recupera notificaciones pendientes (cloud)
│   │   ├── backfill-invoice-xml/    # migra XML legacy a storage externo
│   │   ├── homologation-vi-fixtures/ # prepara fixtures firmados para etapa VI
│   │   └── test/                    # utilidades de prueba
│   ├── internal/
│   │   ├── app/                     # composición, server, workers, storage, email
│   │   ├── architecture/            # reglas de dependencia entre capas
│   │   ├── auth/                    # JWT propio + validación Better Auth/JWKS
│   │   ├── config/                  # env → Config (SiatInfra, Storage, Queue, Email)
│   │   ├── domain/ + domain/fiscal/ # entidades y perfiles sectoriales puros
│   │   ├── ports/                   # FiscalService y puertos del dominio
│   │   ├── adapters/siat/           # go-siat v2 (sectores, CUIS/CUFD, firma, paquetes)
│   │   ├── adapters/notification/   # webhooks de certificados
│   │   ├── usecase/                 # lógica de aplicación (emisión, auth, usage, auditoría)
│   │   ├── delivery/http/           # router Chi + modules (auth/apikey/apiusage/invoice/...)
│   │   ├── repository/              # postgres (GORM), database/migrations, siat
│   │   ├── storage/                 # XML/PDF local o R2
│   │   ├── invoiceemail/            # Cloud Tasks + SMTP
│   │   ├── crypto/ / pdf/ / emissionqueue/ / observability/
│   │   ├── testutil/                # helpers de tests de integración
│   │   └── models/
│   ├── docs/                        # contrato /v1, arquitectura, monitoreo y homologación
│   ├── deploy/                      # observability + cloudrun
│   ├── Dockerfile                   # multi-stage Go 1.26
│   └── go.mod
│
├── frontend/                        # host Vite self-hosted (consume @supay/dashboard)
│   └── src/main.tsx + self-hosted-host.ts
│
├── packages/
│   └── dashboard/                   # núcleo del dashboard (open source reutilizable)
│
├── tests/                           # suites de homologación SIAT (VI) y stress
│   ├── stress_test_vi.mjs           # 12 escenarios × 10 repeticiones (live)
│   ├── paquetes_vi.test.mjs         # verificación local de fixtures
│   ├── stress_test_vi_validacion.mjs # 80 validaciones adicionales (live)
│   └── lib/                         # helpers compartidos
│
├── scripts/                         # run, smoke y backup self-hosted
├── docs/                            # runbooks de beta, self-hosted y cloud
├── storage/                         # certificados .p12 cifrados, XML y PDF (volumen local; no versionado)
├── docker-compose.yml               # profiles [selfhosted, cloud, storage-test]
├── turbo.json + pnpm-workspace.yaml # orquestación frontend/packages
└── README.md
```

---

## ⚡ Inicio rápido

### Requisitos

* **Go 1.26+**, **Node 22+** (Vite 8), **pnpm 11.9+**, **PostgreSQL 16** (o Docker), **Docker** opcional

### 1️⃣ Clonar

```bash
git clone https://github.com/brandsrx/supay.git
cd supay
```

### 2️⃣ Levantar el stack

Para levantar backend, frontend compilado y PostgreSQL con límites de CPU/memoria por servicio, sigue la [guía self-hosted](./docs/SELF_HOSTED.md). El despliegue cloud (Cloud Run + R2) está en [`backend/deploy/cloudrun/README.md`](./backend/deploy/cloudrun/README.md).

El compose es **único** con dos perfiles principales (`storage-test` se usa solo para probar S3 local). Para desarrollo local usa `selfhosted` (archivos en disco):

```bash
docker compose --profile selfhosted up -d --build
# cloud (R2 + DB gestionada):
# DEPLOYMENT_MODE=cloud docker compose --profile cloud up -d --build
```

Con Docker, la web queda en <http://localhost:3000> y la API en <http://localhost:8081>. Flujo de primer uso: **registrarte → completar el asistente de empresa (sube tu `.p12`) → copiar la API key → emitir**. Para probar sin certificado ni credenciales SIAT usa el **Sandbox** del panel.

> El compose fija `STORAGE_PATH=/app/storage` dentro del contenedor (bind mount `./storage`), sin importar lo que diga `backend/.env`. Ahí viven los certificados `.p12` cifrados, XML y PDF: **respalda `./storage` junto con PostgreSQL**.

### 3️⃣ Configurar entorno

```bash
cp backend/.env.example backend/.env   # si existe, o crea backend/.env
```

Variables mínimas (`backend/.env.example` tiene el listado completo):

```env
PORT=8081
RUN_MODE=both                 # web | worker | both | email-worker
DATABASE_URL=postgres://postgres:postgres@localhost:5432/supay?sslmode=disable
# DB_MAX_OPEN=10              # cloud limita a 15; self-hosted usa 60 por defecto
# DB_MAX_IDLE=5
JWT_SECRET=un-secreto-aleatorio-de-al-menos-32-caracteres
JWT_ISSUER=supay-selfhosted
JWT_ACCESS_TTL=24h
CORS_ALLOWED_ORIGINS=http://localhost:3000,http://127.0.0.1:3000
ENCRYPTION_KEY=clave-32-bytes-base64-o-hex-para-AES-GCM
# SIAT infra (piloto por defecto)
SIAT_AMBIENTE=2
SIAT_MODALIDAD=1             # 1 = electrónica en línea | 2 = computarizada
SIAT_CODIGO_SISTEMA=tu-codigo-sistema
SIAT_BASE_URL=https://pilotosiatservicios.impuestos.gob.bo/v2
# Storage / deploy
DEPLOYMENT_MODE=selfhosted   # selfhosted | cloud
STORAGE_DRIVER=local         # local | r2
STORAGE_PATH=./storage          # certificados .p12 cifrados, XML y PDF
STORAGE_SIGNING_SECRET=un-secreto-aleatorio-de-al-menos-32-caracteres
STORAGE_PRESIGN_TTL=5m
# STORAGE_PUBLIC_URL=https://api.example.com (para enlaces locales absolutos)
# Si STORAGE_DRIVER=r2: R2_ACCOUNT_ID, R2_ACCESS_KEY_ID,
# R2_SECRET_ACCESS_KEY, R2_BUCKET; R2_ENDPOINT es opcional.
# Cloud: BETTER_AUTH_URL / BETTER_AUTH_JWKS_URL / BETTER_AUTH_ISSUER /
# BETTER_AUTH_AUDIENCE y, para email, INVOICE_EMAIL_ENABLED + SMTP_*.
AUTO_MIGRATE=true
```

`GET /v1/invoices/{id}/xml` y `/pdf` requieren pertenecer a la empresa de la factura; una factura ajena devuelve 404. Los enlaces temporales locales apuntan a `/storage/download` y expiran por defecto en cinco minutos. R2 usa URLs prefirmadas de S3. No registre estas URLs en logs. El bucket R2 debe ser privado.

En Self-Hosted, `docker-compose.yml` monta `./storage` en `/app/storage` y fija `STORAGE_PATH=/app/storage` dentro del contenedor (sobrescribe lo que diga `backend/.env`). Ahí viven los certificados `.p12` cifrados, XML y PDF: respalde `./storage` junto con PostgreSQL. Restaurar solo la base de datos deja metadatos sin archivos y los certificados dejan de ser legibles (la API responde `409` con `reason: CERTIFICATE_UNAVAILABLE`; vuelva a subir el certificado). Para probar el contrato S3 localmente: `docker compose --profile storage-test up -d minio minio-init` y después `MINIO_ENDPOINT=http://localhost:9000 MINIO_ACCESS_KEY=minioadmin MINIO_SECRET_KEY=minioadmin MINIO_BUCKET=supay-test go test ./internal/storage -run TestMinIO`. MinIO no reproduce todas las particularidades de R2. La prueba real solo se activa con `R2_INTEGRATION_TEST=1` y las variables `R2_*`.

Con Compose, edite `backend/.env`; para R2 cambie allí `STORAGE_DRIVER=r2` y complete las credenciales. El servicio `api` solo sobrescribe `STORAGE_PATH`, `DATABASE_URL`, `PORT`, `RUN_MODE` y `DEPLOYMENT_MODE`.

> `ENCRYPTION_KEY` cifra tokens y P12 en reposo (AES-GCM). Sin ella la API arranca pero advierte y el multi-tenant seguro queda deshabilitado.

### 4️⃣ Migraciones

Con `AUTO_MIGRATE=true` se ejecutan al arrancar el server. Para ejecutarlas explícitamente (recomendado en cloud o antes de un despliegue):

```bash
cd backend
go run ./cmd/migrate
```

### 5️⃣ Backend

```bash
cd backend
go mod download
go run ./cmd/server
# → Servidor en http://localhost:8081  (health: /health , /v1/health, /metrics)
```

### 6️⃣ Frontend

```bash
pnpm install
pnpm dev              # turbo → frontend en http://localhost:3000
# o solo el host:
pnpm --filter frontend dev
```

### 7️⃣ Crear usuario, empresa y API key

```bash
BASE=http://localhost:8081

# 1. Registro del usuario del dashboard
TOKEN=$(curl -s -X POST "$BASE/v1/auth/signup" \
  -H "Content-Type: application/json" \
  -d '{"name":"Ada Lovelace","email":"ada@example.com","password":"una-clave-segura"}' | jq -r .accessToken)

# 2. Crear empresa (el usuario queda como owner)
CID=$(curl -s -X POST "$BASE/v1/auth/companies" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"nit":"123456789","businessName":"Mi Empresa","ambiente":"PILOTO","modalidad":1,"municipio":"La Paz"}' | jq -r .id)

# 3. Crear API key de integración — se muestra una sola vez
API_KEY=$(curl -s -X POST "$BASE/v1/companies/$CID/api-keys" \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"name":"integracion-principal"}' | jq -r .apiKey)

# 4. Usar la key en las rutas de negocio
curl -H "X-API-Key: $API_KEY" "$BASE/v1/invoices/sectors"
```

Flujo mínimo después del bootstrap: **crear sucursal (`/v1/branches`) → crear punto de venta (`/v1/pos`) → subir certificado P12 (`/v1/companies/{id}/certificates`) → setup SIAT (`/v1/siat/setup/{posId}`) → emitir (`/v1/invoices/emit`)**.

Después del setup inicial, el backend mantiene CUIS, CUFD y catálogos sin volver al panel. `/v1/siat/sync/{posId}` queda disponible para una actualización manual o diagnóstico.

### 8️⃣ Verificación y respaldo

```bash
# Smoke self-hosted: health, emisión, descarga XML/PDF y anulación
API_URL=http://localhost:8081 \
SMOKE_API_KEY=... \
SMOKE_INVOICE_JSON='...' \
./scripts/self-hosted-smoke.sh

# Respaldo de PostgreSQL (defina BACKUP_DIR y POSTGRES_PASSWORD)
POSTGRES_PASSWORD=... BACKUP_DIR=./backups/postgres ./scripts/self-hosted-backup.sh
```

Respaldar solo la base deja metadatos sin archivos: copiar también `./storage` (o el bucket R2). Ver [`docs/SELF_HOSTED.md`](./docs/SELF_HOSTED.md).

---

## 📖 API v1 — contrato estable

Todas las rutas de negocio viven bajo `/v1` y aceptan `X-API-Key` (integraciones) o `Authorization: Bearer <jwt>` + `X-Company-ID` (dashboard). La identidad fiscal es el CUF; cada creación genera una factura nueva y los reintentos operativos usan el ID existente. Las rutas sin versión se mantienen temporalmente por compatibilidad.

Los errores usan un envelope estable: `{ "error": { "code", "message", "field", "sugerencias", "accion", "invoiceId", "details" } }`. `SIAT_REJECTED` incluye `details[]` con los códigos y mensajes del SIN; `SIAT_UNAVAILABLE` indica timeout o caída. `X-Request-ID` se devuelve y se expone por CORS.

Contrato completo en [`backend/docs/api-v1.md`](./backend/docs/api-v1.md), detalle multisector en [`backend/docs/invoicing-sectors.md`](./backend/docs/invoicing-sectors.md) y monitoreo en [`backend/docs/api-monitoring.md`](./backend/docs/api-monitoring.md).

### Payload de emisión

```json
POST /v1/invoices/emit
{
  "posId": "5226da47-74da-4b27-a26d-892c62fa6d26",
  "customer": {
    "documentType": "ci",
    "documentNumber": "1234567",
    "name": "Ada Lovelace",
    "email": "ada@example.com"
  },
  "items": [{
    "sku": "PLAN-PRO",
    "description": "Plan profesional",
    "codigoActividad": "101010",
    "codigoProductoSin": 5113100,
    "unidadMedida": 58,
    "quantity": 1,
    "price": 150,
    "discount": 0
  }],
  "invoiceType": "sale",
  "sector": "auto",
  "data": {}
}
```

* `posId`, el snapshot de `customer` y `items` son obligatorios. Cada ítem incluye `sku`, `description`, `codigoProductoSin`, `unidadMedida`, `quantity` y `price`; `codigoActividad` puede omitirse si la empresa tiene actividad principal configurada.
* `invoiceType` por defecto `sale`; `sector` por defecto `auto`; `data` y `items[].data` llevan los campos sectoriales validados contra el perfil. Los cuerpos usan `camelCase`.
* Opciones: `layout` (sector 24), `referenceInvoiceId` (ajustes 24/29/47/48), `payment` y `total` (sector 30).
* `GET /v1/invoices/sectors` expone los 52 perfiles con `estado` (`soportado`/`experimental`), `emisionIndividual`/`emisionMasiva` y el esquema de `data` (tipo, obligatoriedad, etiqueta). Los perfiles fuera de los nueve documentos MVP son experimentales. La marca es cobertura técnica, no homologación.
* El sector 30 solo se emite por `POST /v1/siat/bulk/{posId}`.

### Endpoints principales

| Método | Ruta | Descripción |
|---|---|---|
| `POST` | `/v1/auth/signup` / `/login` | Registro e inicio de sesión del dashboard (solo self-hosted; cloud usa Better Auth) |
| `GET/POST` | `/v1/auth/me`, `/v1/auth/companies` | Usuario y empresas a las que pertenece |
| `POST` | `/v1/invoices/emit` | Valida, crea y emite (`ACCEPTED`/`OBSERVED` o `OFFLINE` con `contingencyEventId`) |
| `GET` | `/v1/invoices?posId=...` | Lista facturas por punto de venta |
| `GET` | `/v1/invoices/{id}` / `/xml` / `/pdf` / `/siat-status` | Consulta, XML firmado, PDF y estado SIAT |
| `POST` | `/v1/invoices/{id}/annul` / `/annul/revert` | Anulación y reversión |
| `GET` | `/v1/invoices/sectors` | Catálogo de sectores y campos |
| `POST` | `/v1/siat/setup/{posId}` | CUIS + CUFD idempotente |
| `POST` | `/v1/siat/sync/{posId}` | Sincronización de catálogos |
| `POST` | `/v1/siat/events/{posId}` | Registro de evento significativo (contingencia) |
| `GET` | `/v1/siat/events/{posId}/context` | Contexto de evento y CUFD para homologación |
| `POST` | `/v1/siat/sign/{posId}` | Firma de una factura existente |
| `POST` | `/v1/siat/packages/{posId}` / `/bulk/{posId}` | Paquetes y masiva (con `/validate`) |
| `GET` | `/v1/siat/batches` / `/batches/{batchId}` | Auditoría de lotes y detalle |
| `GET` | `/v1/siat/contingencies` / `/contingencies/{eventId}` | Auditoría de contingencias y detalle |
| `GET` | `/v1/api/usage` / `/v1/api/requests` | Consumo y solicitudes de las API keys |
| `POST` | `/v1/companies/{id}/api-keys` | Crear API key (JWT) |

Los módulos CRUD (`/v1/companies`, `/v1/branches`, `/v1/pos`, `/v1/customers`, `/v1/companies/{id}/certificates`, catálogos) siguen el mismo contrato.

---

## 🔄 Flujo de emisión

```text
POST /v1/invoices/emit (snapshot del comprobante)
        │
        ▼
InvoiceSimplifier → reutiliza customer por identidad fiscal, valida sector/data y calcula totales
        │
        ▼
Valida CUFD vigente → si falta, renueva antes de emitir
        │
        ▼
buildFacturaSDK → adapter sectorial → builder go-siat → SignXML (XAdES) → CUF
        │
        ├─► SIAT OK  →  ACCEPTED / OBSERVED (200 OK)
        │
        ├─► SIAT rechaza → SIAT_REJECTED (422) + details[]; la factura queda REJECTED para auditoría
        │
        └─► timeout/caída → firma local codigoEmision=2 → OFFLINE + evento significativo
                            (reenvío por paquete y recuperación automática al volver la red)
```

---

## 🩺 Solución de problemas

| Síntoma | Causa probable | Qué hacer |
|---|---|---|
| `409 CONFLICT` con `reason: CERTIFICATE_UNAVAILABLE` al emitir | El `.p12` está registrado pero no se puede leer de `STORAGE_PATH` (volumen mal montado, base de datos restaurada sin `./storage`, certificado subido desde otra máquina) | Sube el certificado de nuevo desde el panel y verifica que `./storage` sea el mismo volumen que usa la API |
| `SIAT_UNAVAILABLE` / factura `OFFLINE` | Timeout o caída del SIN | No reemitas: la contingencia firma localmente y la recuperación automática la envía al volver la conexión |
| `SIAT_REJECTED` con `details[]` | El SIN rechazó el documento | Revisa los códigos en `details[]`; la factura queda `REJECTED` para auditoría. Reporta rechazos con la [plantilla](./.github/ISSUE_TEMPLATE/siat-rejection.yml) |
| `500 INTERNAL` | Falla local no clasificada | Conserva el `X-Request-ID`, busca ese ID en los logs de la API y consulta el estado de la factura por `invoiceId` antes de reintentar |
| La API no arranca en Docker | `backend/.env` ausente o secretos vacíos | Copia `backend/.env.example` y define `JWT_SECRET`, `ENCRYPTION_KEY` y `STORAGE_SIGNING_SECRET` |

Importante: una falla de **configuración local** (certificado, storage) no abre contingencia. La contingencia cubre caídas del SIN, no facturas que no se pueden firmar.

---

## 🧪 Tests y validación

```bash
cd backend
go test ./... -coverprofile=/tmp/supay-cover.out && go tool cover -func=/tmp/supay-cover.out

# Integración con PostgreSQL (omitidos si no hay TEST_DATABASE_URL)
TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/supay_test?sslmode=disable go test ./...

# Frontend / dashboard
pnpm typecheck && pnpm lint && pnpm test && pnpm build

# Homologación etapa VI (local, sin credenciales reales)
node --test tests/paquetes_vi.test.mjs tests/paquetes_vi_validacion.test.mjs
```

* El CI (`.github/workflows/ci.yml`) ejecuta en cada PR `go test -race`, `go vet` y `golangci-lint` para el backend, y typecheck, lint, tests y build para el frontend, además de construir las imágenes de Docker Compose.
* El adaptador SIAT tiene **sandbox** determinístico (`internal/adapters/siat/sandbox`) para CI sin credenciales reales.
* Las suites live crean facturas reales en PILOTO y guardan `tests/artifacts/`; ese directorio está en `.gitignore` porque contiene identificadores fiscales.

---

## 🧾 Homologación y feedback SIAT

**Etapas del proceso SIAT:** completadas en PILOTO. **Pendiente:** la homologación oficial, que emite el SIN a través de un contador/representante autorizado.

La etapa VI se ejecuta con `tests/stress_test_vi.mjs` (12 escenarios × 10 repeticiones, 35.500 facturas PILOTO) y `tests/stress_test_vi_validacion.mjs` (80 validaciones adicionales). Requiere backend local, PostgreSQL, empresa PILOTO con firma y credenciales SIAT reales, POS 0/1 en sucursal 0 y catálogos sincronizados. El helper `backend/cmd/homologation-vi-fixtures` prepara fixtures firmados sin enviar documentos fiscales.

```bash
# desde la raíz del proyecto
cd backend && go build -o /tmp/supay-homologation-vi-fixtures ./cmd/homologation-vi-fixtures
cd ..
SIAT_HOMOLOGATION_LIVE=1 node tests/stress_test_vi.mjs
```

La aceptación de la API/SIAT no equivale a la homologación oficial: el contador del portal del SIN es la fuente de verdad. Los rechazos se registran como `event=siat_rejection_feedback` con códigos (sin descripciones ni PII) y pueden reportarse con la [plantilla de rechazo SIAT](./.github/ISSUE_TEMPLATE/siat-rejection.yml) para convertirlos en fixtures de regresión. Ver [`backend/docs/homologacion-etapa-vi.md`](./backend/docs/homologacion-etapa-vi.md).

---

## 📊 Estado del proyecto

Resumen honesto:

| Área | Estado | Notas |
|---|---|---|
| Multi-tenancy + API keys | 🟢 | `X-API-Key` por empresa, hash, scopes, revocación |
| Auth de usuarios + membresías | 🟢 | JWT self-hosted, Better Auth/JWKS en cloud, roles por empresa |
| Dominio desacoplado de SIAT | 🟢 | `FiscalService` + `adapters/siat` + sandbox |
| BD normalizada + migraciones | 🟢 | FK/CHECK, `catalog_versions`, `cufd/cuis_history`, `api_requests` |
| Emisión síncrona + contingencia | 🟢 | `POST /v1/invoices/emit` + fallback `OFFLINE` + recuperación |
| Contrato `/v1` estable | 🟢 | `camelCase`, `posId`, emisión única, aliases |
| Sectores vía `go-siat` | 🟢 | `GET /v1/invoices/sectors`, `data`/`items[].data`, sector 33 externo |
| Renovación CUIS/CUFD + alertas cert | 🟢 | Scheduler liviano + webhook `CERTIFICATE_ALERT_WEBHOOK_URL` |
| River queue + rate limit + breaker | 🟢 | Outbox, workers, token bucket por tenant, métricas |
| Consumo + auditoría operativa | 🟢 | `/v1/api/usage`, `/v1/api/requests`, lotes y contingencias |
| Rechazos SIAT clasificados | 🟢 | `SIAT_REJECTED` + `details[]`; feedback sanitizado sin PII |
| Auditoría de lotes/contingencias | 🟢 | Detalle por `batchId`/`eventId`, códigos y mensajes |
| Email de factura | 🟢 | Cloud Tasks + worker SMTP (`RUN_MODE=email-worker`) |
| Observabilidad | 🟢 | Prometheus `/metrics` + Grafana + logs JSON sin PII |
| Storage `local`/`r2` | 🟢 | `DEPLOYMENT_MODE` + `docker-compose` profiles |
| Dashboard React | 🟢 | `@supay/dashboard` + host `frontend` |
| Cobertura >70% | 🟡 | Objetivo; aún no se mide en CI |
| SDK TypeScript | 🔴 | Pendiente |
| Etapas de pruebas SIAT (hasta la VI) | 🟢 | Completadas en PILOTO: CUIS/CUFD, catálogos, emisión, anulación, contingencia, paquetes y 35.500 facturas |
| CI | 🟢 | Backend, frontend y build de imágenes en cada PR |
| Homologación SIN | 🟡 | **Único pendiente**: la homologación oficial del SIN, a través de contador autorizado |

> ⚠️ **Importante:** todas las etapas de prueba están completadas, pero Supay aún **no está homologado por el SIN**: la aceptación en PILOTO no equivale a la homologación oficial. Úsalo en PILOTO o bajo tu propia responsabilidad fiscal hasta obtenerla.

---

## 🌱 Código abierto, con límites claros

El código es público y cualquier desarrollador boliviano puede:

* 📚 Aprender cómo funciona la integración con el SIAT
* 🏢 Integrar Supay dentro de su ERP, POS o inventario
* 🖥️ Desplegar su propia instancia **self-hosted**
* 🔌 Construir módulos y adaptadores
* 🤝 Contribuir al ecosistema boliviano

Lo único que la licencia **no permite** es tomar Supay (o un derivado) y ofrecerlo como **servicio/API de facturación que compita directamente con Supay**, sea hospedado por terceros o self-hosted por el cliente. Ver [📜 Licencia](#-licencia).

---

## 🤝 Contribuir

```bash
git checkout -b feature/nueva-funcionalidad
git commit -m "feat: agregar soporte CUFD"
git push origin feature/nueva-funcionalidad
# luego abre un Pull Request
```

> Al contribuir aceptas que tu aporte se distribuye bajo la [SupayAPI License v1.0](./LICENSE.md).

---

## 📚 Stack visual

<div align="center">

| Backend | Base de datos | Infra & Observabilidad | Frontend |
|---|---|---|---|
| ![Go](https://skillicons.dev/icons?i=go) ![Chi](https://img.shields.io/badge/Chi-v5-00ADD8) | ![Postgres](https://skillicons.dev/icons?i=postgres) | ![Docker](https://skillicons.dev/icons?i=docker) ![Prometheus](https://skillicons.dev/icons?i=prometheus) ![Grafana](https://skillicons.dev/icons?i=grafana) | ![React](https://skillicons.dev/icons?i=react) ![TypeScript](https://skillicons.dev/icons?i=ts) ![Vite](https://skillicons.dev/icons?i=vite) ![Tailwind](https://skillicons.dev/icons?i=tailwind) |

**Go 1.26 · Chi v5 · go-siat v1.0.0 · PostgreSQL 16 · River · GORM/Pgx · Prometheus/Grafana · React 19 · Vite 8 · Tailwind 4**

</div>

---

## 📖 Documentación

* [`backend/docs/api-v1.md`](./backend/docs/api-v1.md) — contrato público `/v1`, auth y emisión
* [`backend/docs/invoicing-sectors.md`](./backend/docs/invoicing-sectors.md) — sectores y ejemplos
* [`backend/docs/api-monitoring.md`](./backend/docs/api-monitoring.md) — consumo por API key y auditoría
* [`backend/docs/architecture.md`](./backend/docs/architecture.md) — arquitectura del backend
* [`backend/docs/database-design.md`](./backend/docs/database-design.md) — modelo de datos
* [`backend/docs/contingencia-automatica.md`](./backend/docs/contingencia-automatica.md) — fallback y recuperación
* [`backend/docs/invoice-email-cloud.md`](./backend/docs/invoice-email-cloud.md) — email con Cloud Tasks
* [`backend/docs/better-auth-cloud.md`](./backend/docs/better-auth-cloud.md) — contrato Better Auth en cloud
* [`backend/docs/observability.md`](./backend/docs/observability.md) — métricas, logs y dashboards
* [`backend/docs/sdk-facturacion-una-factura.md`](./backend/docs/sdk-facturacion-una-factura.md) — emisión en una sola operación
* [`backend/docs/homologacion-etapa-vi.md`](./backend/docs/homologacion-etapa-vi.md) — suite y evidencia de homologación
* [`docs/SELF_HOSTED.md`](./docs/SELF_HOSTED.md) y [`docs/beta-selfhosted.md`](./docs/beta-selfhosted.md) — despliegue self-hosted
* [`SECURITY.md`](./SECURITY.md) y [`CONTRIBUTING.md`](./CONTRIBUTING.md) — reporte de vulnerabilidades y guía de contribución

---

## 📜 Licencia

Supay se distribuye bajo la **SupayAPI License v1.0**, inspirada en la Elastic License 2.0.

**Puedes:** usar, copiar, modificar, distribuir y usar comercialmente, incluso integrarlo en tu ERP/POS y vender ese producto (self-host incluido) y auto-alojarlo.

**No puedes:** ofrecer Supay como SaaS gestionado a terceros; distribuir Supay (o derivado) como tu propio producto/API de facturación competidor (hospedado o self-hosted por el cliente); ni remover avisos de copyright/licencia.

Texto completo en [`LICENSE.md`](./LICENSE.md).

```text
SupayAPI License v1.0 © 2026 Ramiro Brandon Mamani Quisbert
```

---

## 👹 ¿Por qué “Supay”?

En la cosmovisión andina, **Supay** es la fuerza del mundo subterráneo asociada a la transformación y el poder. El proyecto toma ese nombre porque busca **transformar una integración fiscal oscura y compleja en una experiencia de desarrollo moderna, clara y poderosa**.

---

<div align="center">

### 🇧🇴 Hecho en Bolivia para desarrolladores bolivianos

**Go · React · SIAT · Open Source**

⭐ **Si el proyecto te parece útil, dale una estrella.**

</div>
