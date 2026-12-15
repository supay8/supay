# Supay Cloud — Google Cloud Run + Neon

`DEPLOYMENT_MODE=cloud` corresponde exclusivamente a nuestro servicio administrado
sobre Google Cloud Run. Las instalaciones que un usuario opera en cualquier nube
usan `DEPLOYMENT_MODE=selfhosted` y la [guía self-hosted](../../../docs/SELF_HOSTED.md).

## Contrato del release

- API, River y mantenimiento corren juntos (`RUN_MODE=both`), con facturación por
  instancia, CPU fuera de requests y mínimo una instancia. `minScale=1` sin CPU
  asignada fuera de requests no asegura progreso de River ni renovaciones.
- El máximo inicial es tres instancias, configurable con `MAX_INSTANCES`.
  El pool es `10/5` por instancia. Presupueste las conexiones de revisiones
  solapadas, migrador y Better Auth antes de aumentar el máximo.
- La imagen `cloudrun` ejecuta como `10001:10001`. La imagen predeterminada
  conserva compatibilidad con los volúmenes self-hosted.
- Startup prueba PostgreSQL mediante `/ready`; liveness usa `/health` sin
  depender de la base. HTTP y River comparten ocho segundos para apagarse.
- R2 privado es obligatorio, `R2_PUBLIC_URL` está prohibido y las migraciones
  automáticas están desactivadas. Email es opcional: `ENABLE_EMAIL=false` lo mantiene desactivado; `true` despliega el flujo completo con Azure como proveedor predeterminado.
- La región se decide con `REGION`: `southamerica-east1` (Brasil) o
  `southamerica-west1` (Chile). Neon estará en Brasil; mida latencia de los
  flujos fiscales antes de elegir región definitivamente.

## Neon externo

No se requiere Cloud SQL, conector VPC ni permisos `cloudsql.client`.
Configure dos secretos, ambos apuntando a **la misma base y branch de Neon**:

- `supay-database-url`: conexión del servicio. Para el primer release se
  recomienda conexión directa con el pool pequeño ya configurado; valide el
  comportamiento completo de River y GORM antes de optar por un pooler externo.
- `supay-migration-database-url`: conexión **directa**, sin `-pooler` en el
  hostname, con el rol propietario del esquema para el Job de migración.

Ambas URLs deben forzar TLS (`sslmode=require`, preferiblemente `verify-full`),
incluir un `connect_timeout` apropiado y permitir salida HTTPS/PostgreSQL desde
Cloud Run. El backend rechaza TLS oportunista con fallback a texto plano. El
migrador rechaza expresamente el endpoint pooled de Neon porque usa locks de
sesión. Conserve los parámetros de seguridad de la URL entregada por Neon.

Use un rol de runtime con los permisos que necesitan tablas fiscales, `auth`
y River; Better Auth debe usar su propio rol según
[el contrato de identidad](../../docs/better-auth-cloud.md). La base de pruebas
siempre debe estar separada de la base productiva. No cargue `.env` self-hosted
como configuración cloud.

## Preparar y verificar artefactos

Herramientas locales: Google Cloud CLI autenticado, Docker/Cloud Build,
`envsubst` (paquete gettext), Python 3 y PyYAML. Los tests de renderizado no
requieren credenciales de Google.

Desde la raíz del repositorio:

```bash
export PROJECT_ID="mi-proyecto"
export REGION="southamerica-east1" # o southamerica-west1
export PROJECT_NUMBER="$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')"
export SERVICE_NAME="supay-api"
export TAG="$(git rev-parse --short HEAD)"
export IMAGE="${REGION}-docker.pkg.dev/${PROJECT_ID}/supay/backend:${TAG}"
export AUTH_HOST="auth.example.com"
export APP_HOST="app.example.com"
export API_HOST="api.example.com"
export R2_BUCKET="supay-fiscal-private"

# Crear APIs, Artifact Registry, identidades y contenedores de secretos.
APPLY_GCP=yes backend/deploy/cloudrun/bootstrap-gcp.sh

# Usar una revisión identificable y un tag nuevo por build; nunca latest.
# Este build selecciona explícitamente el target cloudrun sin root.
gcloud builds submit backend --config backend/cloudbuild.yaml \
  --substitutions "_IMAGE=$IMAGE"

backend/deploy/cloudrun/render.sh
python3 -m unittest discover -s backend/deploy/cloudrun -p 'test_*.py'
```

`API_HOST` fija la audiencia HTTPS del ID token administrativo. Puede ser un
dominio estable previsto para la API aunque el primer smoke use la URL
`run.app`; el backend comprueba esa audiencia explícita. No configure el
hostname del dashboard como audiencia por error. El emisor Better Auth tiene
su propia audiencia, separada de la identidad administrativa.

Agregue versiones habilitadas a los secretos antes del deploy. El bootstrap no
recibe ni imprime sus valores:

- `supay-database-url` y `supay-migration-database-url`;
- `supay-encryption-key` (32 bytes aleatorios en base64, conservar para descifrar);
- `supay-r2-account-id`, `supay-r2-access-key-id`, `supay-r2-secret-access-key`;
- `supay-siat-codigo-sistema`.

La identidad `supay-runtime` recibe acceso a esos secretos. La identidad
`supay-cloud` se crea como caller administrativo; asígnela al servicio del
dashboard cloud o configure `PROVISIONING_SERVICE_ACCOUNT` con la identidad
que realmente lo ejecuta. La cuenta que envía builds necesita permisos para
publicar imágenes en Artifact Registry; el operador necesita permisos para
desplegar y asignar identidades.

## Deploy y entrada pública

Inspeccione `backend/deploy/cloudrun/rendered/` antes de aplicar. El mismo
artefacto debe usarse para migración y servicio.

```bash
backend/deploy/cloudrun/check-gcp.sh
APPLY_GCP=yes backend/deploy/cloudrun/deploy.sh
export SVC="$(gcloud run services describe "$SERVICE_NAME" \
  --project "$PROJECT_ID" --region "$REGION" --format='value(status.url)')"
```

El script ejecuta `jobs replace` → `jobs execute --wait` → `services replace`
→ permiso de invocación pública. Si falla la migración, no cambia el servicio.
Para actualizar una instalación anterior llamada `supay-beta`, exporte ese
`SERVICE_NAME` antes de renderizar y desplegar.

El ingreso predeterminado es `all`, para lanzar directamente por `run.app`
sin exigir un balanceador. Go comprueba JWT de Better Auth, API keys y la
identidad administrativa por ruta; el acceso público de Cloud Run permite que
esas credenciales lleguen a la aplicación. Nunca confunda el permiso de
invocación con autorización a datos de empresas.

`/metrics` y `/v1/metrics` responden **404** en cloud por defecto. Use logs de
Cloud Run y métricas de plataforma para el lanzamiento. Para scraping privado
hay que configurar la red/protección y habilitar conscientemente
`CLOUD_METRICS_ENABLED`; los manifiestos productivos lo mantienen desactivado.

Si incorpora un balanceador con dominio/TLS y Serverless NEG, renderice con
`INGRESS=internal-and-cloud-load-balancing`. Debe provisionar ese balanceador
antes de usar dicho ingress; la URL directa dejará de servir como entrada
pública. También se admite `INGRESS=internal` para redes privadas.

`deploy.sh` actualiza el servicio y puede mover tráfico a la revisión nueva;
no implementa promoción por canary. Use primero staging separado, migraciones
compatibles con ambas revisiones y un procedimiento probado de retorno de
tráfico. El timeout de Cloud Run de 120 segundos no amplía el límite HTTP
actual de 60 segundos de la aplicación.

## Onboarding administrativo cloud

El backend registra **solo en cloud** `POST /v1/internal/companies`. No acepta
`X-Backend-Token`, JWT de usuario ni una API key para aprovisionar empresas.
El antiguo `/internal/companies` sin versión sigue ausente.

El caller server-side del dashboard obtiene un **ID token de Google** para
`CLOUD_PROVISIONING_AUDIENCE=https://$API_HOST` usando la identidad de servicio
configurada. En Cloud Run puede obtenerlo del metadata server, con formato
completo que incluya el email. El backend valida firma, expiración, audiencia,
emisor Google, subject, email verificado y la cuenta de servicio exacta.

Después de crear la organización Better Auth y su membresía owner, envíe:

```http
POST /v1/internal/companies
Authorization: Bearer <Google ID token de la cuenta autorizada>
Content-Type: application/json

{
  "auth_organization_id": "fb0324c1-15f8-470a-81d6-28b4b851b031",
  "nit": "990000001",
  "business_name": "Empresa Piloto",
  "ambiente": "PILOTO",
  "modalidad": 1
}
```

- Primera creación: `201`, `company` y API key inicial. La clave se entrega una
  sola vez y nunca debe registrarse en logs ni enviarse al navegador por accidente.
- Reintento de la misma organización y NIT: `200` con la misma empresa, sin
  crear otra clave ni repetir el secreto. Los datos existentes no se actualizan.
- Organización inexistente, UUID/payload inválido: `400`; NIT ya registrado,
  organización vinculada a otro NIT o empresa desactivada: `409`.
- Las escrituras son transaccionales y los reintentos concurrentes se
  serializan en PostgreSQL; no dependen de la memoria de una instancia.

Si se pierde la primera respuesta, un usuario con membresía puede crear otra
clave por `POST /v1/companies/{id}/api-keys` y revocar la anterior. No reintente
creando otra organización. El hook del dashboard debe adoptar este contrato;
la implementación de otro repositorio no se despliega con este backend.

## Smoke y gate de apertura

```bash
curl -fsS "$SVC/health"
curl -fsS "$SVC/ready"
# Verificar 404, no contenido Prometheus.
curl -sS -o /dev/null -w '%{http_code}\\n' "$SVC/metrics"
curl -sS -o /dev/null -w '%{http_code}\\n' "$SVC/v1/metrics"
```

Verifique rechazo del onboarding sin ID token, login Better Auth, organización
con owner, aprovisionamiento, reintento, primera API key y autorización tenant A/B.
Continúe con [`scripts/pilot-smoke.sh`](../../../scripts/pilot-smoke.sh): crear,
emitir en PILOTO, estado, XML/PDF privados en R2 y anular. El flujo cloud no usa
`/v1/auth/login` ni `/v1/auth/companies` de self-hosted.

Pruebe reintentos y renovaciones **sin tráfico**, reemplazo de instancias,
restauración y alertas por fallos HTTP, cola pendiente y errores fiscales.
La prueba local no sustituye evidencia real en staging ni habilita por sí sola
facturación en SIAT producción. Para activar email con Azure o cambiar de proveedor, seguir el
[despliegue opcional](../../docs/invoice-email-cloud.md), configurar los secretos
y validar entrega real en staging antes de habilitarlo para clientes.

Referencias: [contrato Cloud Run](https://docs.cloud.google.com/run/docs/container-contract),
[facturación y CPU](https://docs.cloud.google.com/run/docs/configuring/billing-settings),
[identidad entre servicios](https://docs.cloud.google.com/run/docs/authenticating/service-to-service),
[conexión Neon](https://neon.com/docs/get-started/connect-neon).
