# Evaluación de despliegue en Google Cloud Run — Supay Backend

**Estado:** borrador de implementación. Este documento resume lo investigado y los trabajos pendientes para desplegar el backend en Cloud Run.

## Resumen ejecutivo

El backend está listo para un **smoke deploy condicionado**, pero NO está listo para una beta cerrada con pilotos ni para producción.

| Escenario | Decisión |
|---|---|
| Smoke técnico (imagen, Job migrate, servicio, `/health`, métricas internas) | GO condicionado |
| Beta cerrada con 2-3 pilotos | NO-GO hasta cerrar P0.1–P0.5 |
| Producción / SIAT producción / beta abierta | NO-GO (además falta alcance v1.1 y homologación oficial) |

## Evidencia verificada

Todos los comandos se ejecutaron en `backend/` sin modificar nada:

- `go build ./...` → OK.
- `go vet ./...` → OK.
- `go test ./...` → OK en todos los paquetes.
- Los tests de integración de PostgreSQL se omiten si no hay `TEST_DATABASE_URL` (`backend/internal/repository/postgres/invoice_repo_test.go:26-29`). Ejecutarlos con base real antes del deploy.
- `golangci-lint` no está instalado localmente; CI lo ejecuta.
- `docker build` no se ejecutó; la CI tampoco construye la imagen. Es una verificación pendiente.

La configuración cloud ya está implementada y correcta:

- `DEPLOYMENT_MODE=cloud` exige `STORAGE_DRIVER=r2` (`config.go:ValidateStorage`).
- `AUTO_MIGRATE=true` se rechaza en cloud; el Job de migración es obligatorio (`config.go:ValidateAutoMigrate`).
- Cloud exige Better Auth/JWKS, issuer y audience (`config.go:ValidateAuth`).
- Pool por defecto 10/5 y límite duro de 15 conexiones abiertas (`backend/internal/repository/database/db.go:110-130`).
- El Dockerfile es multi-stage y empaqueta `supay`, `supay-migrate` y `supay-email-dispatcher` (`backend/Dockerfile`).

## Bloqueadores P0

### P0.1 — No existe endpoint para aprovisionar tenants en cloud

Es el bloqueador más importante.

- En modo cloud, `cloudAuth` no registra rutas de auth; solo valida tokens y membresías (`backend/internal/app/factory.go:50-56`).
- Las rutas `/v1/auth/*` solo existen en self-hosted (`factory.go:58-61`, `router.go:86-89`).
- `POST /internal/companies` y `/v1/internal/companies` fueron eliminados intencionalmente; hay un test que exige `404` (`backend/internal/delivery/http/router_v1_test.go:137-146`).
- Existe `BootstrapCompany`, pero sin ruta HTTP (`backend/internal/usecase/apikey_usecase.go:148-235`).
- `supay-cloud` documenta y espera `POST /v1/internal/companies` con `auth_organization_id`.

**Impacto:** en cloud no se puede crear empresa, enlazarla con Better Auth ni generar la primera API key por API. Sin provisioning manual por SQL, no hay onboarding de pilotos.

**Corrección:** exponer un endpoint interno seguro que reutilice `BootstrapCompany`, protegido por IAM/ingress interno o token de servicio, con tests y actualización de `supay-cloud` y documentación.

### P0.2 — Conectividad a PostgreSQL/Cloud SQL no codificada

`service.yaml` no tiene:
- `run.googleapis.com/cloudsql-instances`
- VPC connector (`run.googleapis.com/vpc-access-connector`)
- reglas de egress

Tampoco `bootstrap-gcp.sh` otorga `roles/cloudsql.client` a `supay-runtime`; solo crea secretos (`backend/deploy/cloudrun/bootstrap-gcp.sh:22-45`). No hay referencias a Cloud SQL o VPC en `deploy/` ni en `docs/beta-cloud.md`.

**Impacto:** funciona solo si la base es accesible por IP pública con SSL y red autorizada. Si se usa Cloud SQL con IP privada o conector, el Job `supay-migrate` y el servicio fallan al conectar.

**Corrección:** decidir el modelo de conectividad y reflejarlo en manifiestos, bootstrap y runbook.

### P0.3 — Falta punto de entrada público y protección de `/metrics`

El servicio usa `run.googleapis.com/ingress: internal-and-cloud-load-balancing` (`service.yaml:8-9`). Eso exige un External Application Load Balancer + Serverless NEG que no está en el repositorio ni en los scripts.

Además, `/metrics` y `/v1/metrics` son públicos a nivel de aplicación (`router.go:149,163`). La protección depende de que el LB los bloquee explícitamente.

**Impacto:** sin LB el servicio no es alcanzable desde internet; si el LB enruta `/*`, las métricas quedan expuestas.

**Corrección:** provisionar/documentar LB, certificado, dominio y regla que excluya `/metrics` y `/v1/metrics`; verificar desde internet y desde el scraper interno.

### P0.4 — Better Auth / `supay-cloud` no forma parte de este deploy

El backend cloud valida JWTs de Better Auth contra `BETTER_AUTH_URL/api/auth/jwks`, pero el emisor de esos tokens es `supay-cloud` (Next.js), que no está en este repositorio ni en los manifiestos. El `frontend` de este repo es Vite y no implementa Better Auth.

**Impacto:** sin `supay-cloud` desplegado en `AUTH_HOST`, el dashboard cloud no puede autenticarse. Las integraciones con `X-API-Key` podrían funcionar solo si el tenant y la key se aprovisionan manualmente.

### P0.5 — `RUN_MODE=both` con CPU throttling no garantiza workers de fondo

`service.yaml:16` tiene `run.googleapis.com/cpu-throttling: "true"`. Con facturación por request, la CPU se asigna durante requests; `minScale=1` mantiene la instancia caliente, pero no garantiza CPU para River, outbox, reintentos ni renovación de CUFD/CUIS.

**Impacto:** la emisión POS síncrona funciona, pero la cola asíncrona y el mantenimiento pueden quedarse sin procesar cuando no hay tráfico.

**Corrección:** decidir explícitamente:
- beta solo síncrona, aceptando la limitación, o
- CPU always-allocated con `minScale>=1`, o
- worker dedicado separado.

## Riesgos altos (P1)

1. **Conexiones a base de datos:** `DB_MAX_OPEN=10` × `maxScale=10` = hasta 100 conexiones. Cloud SQL de gama baja puede no soportarlo. Ajustar `maxScale`, pool o usar PgBouncer.
2. **Apagado:** el servidor espera hasta 30 s (`backend/internal/app/server.go:39`), pero Cloud Run da una ventana de gracia de ~10 s tras SIGTERM. Requests de hasta 60 s pueden cortarse en un despliegue.
3. **Health check:** `/health` siempre responde 200 y no comprueba PostgreSQL (`router.go:40-44`). No hay readiness real ante caída de base.
4. **Contenedor root:** el Dockerfile mantiene root deliberadamente (`Dockerfile:19-20`). Para cloud conviene una imagen no-root; para self-hosted hay que resolver permisos de volúmenes.
5. **Secretos y documentación obsoletos:** `supay-backend-secret` se crea y se exige en `check-gcp.sh`, pero ya no lo consume `service.yaml`; sigue documentado en `beta-scope.md`, `api-v1.md` y `docs/beta-cloud.md`, y ya no existe el endpoint.
6. **Trazabilidad del deploy:** hay cambios sin commitear y 11 commits sin push. El tag de imagen basado en `git rev-parse --short HEAD` no representaría el código real. Antes de desplegar: commit, push, tests y tag limpio.
7. **CI:** no construye la imagen Docker ni valida los manifiestos renderizados. El primer `docker build` real sería en el deploy.
8. **Contexto de build:** `.dockerignore` no excluye `tmp/` ni `output/`; hay ~61 MB en `backend/tmp` y PDFs de muestra que se suben al contexto de Cloud Build.
9. **Herramientas del runbook:** `render.sh` requiere `envsubst` y Python con PyYAML; no están listados como prerequisitos.
10. **Tests de integración:** localmente se omitieron. Antes del Go final deben correr con `TEST_DATABASE_URL` y `-race`, como en CI.

## Plan recomendado para llegar al deploy

### Fase 0 — Baseline reproducible (0.5 día)
- Commitear los cambios actuales y pushear `main`.
- Ejecutar con PostgreSQL real:
  - `TEST_DATABASE_URL=... go test -race ./...`
  - `go vet ./...`
  - `docker build -t supay:preflight backend`
- Generar tag inmutable y documentar commit desplegado.

### Fase 1 — Cerrar aprovisionamiento cloud (1-2 días)
- Exponer un endpoint interno seguro para `BootstrapCompany` o un comando administrativo equivalente.
- Incluir `auth_organization_id`, NIT, ambiente, modalidad y creación de API key.
- Tests de tenant A/B y de membresía Better Auth.
- Actualizar `supay-cloud`, `beta-scope.md`, `api-v1.md`, `better-auth-cloud.md` y `docs/beta-cloud.md`.

### Fase 2 — Infraestructura GCP (1 día)
- Definir Cloud SQL público con SSL o privado con VPC connector.
- Añadir al manifiesto la anotación/conector correspondiente.
- Otorgar `roles/cloudsql.client` a `supay-runtime`.
- Provisionar Artifact Registry y dejar documentado el LB + Serverless NEG.
- Añadir al LB la regla que bloquea `/metrics` y `/v1/metrics`.

### Fase 3 — Hardening de ejecución (0.5-1 día)
- Decidir CPU always-allocated/worker dedicado o aceptar beta síncrona.
- Ajustar `maxScale` vs `DB_MAX_OPEN`.
- Bajar el shutdown HTTP a <=10 s o justificar el riesgo.
- Añadir readiness con `SELECT 1` si se requiere no enviar tráfico con DB caída.
- Imagen no-root para cloud y `.dockerignore` con `tmp/`, `output/`.

### Fase 4 — Staging y piloto (0.5-1 día)
- Crear R2 privado y secretos SMTP solo si se habilita email.
- Renderizar manifiestos, ejecutar `supay-migrate` y desplegar.
- Smoke: health, bloqueo de métricas, bootstrap de tenant, API key, emitir, XML/PDF en R2, anular.
- Recién entonces ejecutar `scripts/pilot-smoke.sh` por piloto.

**Estimación total: 3-5 días de foco**, sin contar el despliegue de `supay-cloud`.

## Archivos clave revisados

| Archivo | Relevancia |
|---|---|
| `backend/Dockerfile` | Imagen multi-stage; root; healthcheck |
| `backend/internal/config/config.go` | Validaciones cloud (`ValidateStorage`, `ValidateAutoMigrate`, `ValidateAuth`) |
| `backend/internal/repository/database/db.go` | Pool 10/5 cloud, límite 15 conexiones |
| `backend/internal/app/factory.go` | `cloudAuth` sin rutas; `selfHostedAuth` con rutas |
| `backend/internal/app/server.go` | Shutdown 30 s |
| `backend/internal/delivery/http/router.go` | `/metrics` públicos, routes |
| `backend/internal/delivery/http/router_v1_test.go:137-146` | `/internal/companies` eliminado |
| `backend/internal/usecase/apikey_usecase.go:148-235` | `BootstrapCompany` sin ruta |
| `backend/deploy/cloudrun/service.yaml` | Servicio Cloud Run; CPU throttling; minScale |
| `backend/deploy/cloudrun/migrate-job.yaml` | Job de migración |
| `backend/deploy/cloudrun/bootstrap-gcp.sh` | Secretos y cuenta de servicio |
| `backend/deploy/cloudrun/check-gcp.sh` | Preflight de secretos |
| `backend/deploy/cloudrun/deploy.sh` | Migra antes de desplazar servicio |
| `backend/deploy/cloudrun/render.sh` | Render y validación de manifiestos |
| `docs/beta-cloud.md` | Runbook operativo beta cloud |
| `docs/beta-launch-checklist.md` | Checklist de lanzamiento |
