# Plan de preparación para producción — Supay en Google Cloud Run

> **Objetivo:** preparar nuestro backend administrado para producción en **Google Cloud Run**, conservando la instalación **self-hosted** que cualquier usuario puede operar en su propia infraestructura.
> **Estado:** plan de trabajo y criterios de aceptación. La existencia de código, tests o manifiestos no demuestra por sí sola que un despliegue esté listo para producción.
> **Alcance:** priorizar el lanzamiento en Google Cloud Run y conservar self-hosted. La implementación local verificada y la validación remota pendiente se registran por separado; no equivalen a una aprobación de producción.

## Implementación prioritaria para el lanzamiento

Implementado en código:

- Aprovisionamiento cloud por `POST /v1/internal/companies`, protegido con ID token Google de una cuenta de servicio autorizada. Transacción y lock por organización evitan empresas/claves duplicadas; los reintentos no repiten el secreto inicial.
- Neon externo con TLS obligatorio y secreto de conexión directa separado para el migrador. Sin dependencias de Cloud SQL ni VPC connector.
- CPU fuera de requests y mínimo una instancia; presupuesto de apagado compartido HTTP/River de ocho segundos; startup `/ready` y liveness `/health`.
- Métricas cerradas por defecto en cloud y R2 público rechazado. JWT propio, almacenamiento local y migración automática de una réplica se conservan en self-hosted.
- Target de imagen `cloudrun` sin root y target predeterminado compatible con volúmenes self-hosted. Cloud Build selecciona explícitamente el primero.
- CI construye la imagen cloud y valida manifiestos y orden de release, además de las pruebas Go con PostgreSQL.
- Ingreso directo `run.app` para el primer lanzamiento; balanceador opcional mediante `INGRESS`. El backend verifica autenticación y autorización por ruta.

Verificación local realizada: `go build ./...`, `go vet ./...`, batería completa `go test -race ./...` con PostgreSQL aislado, seis pruebas del release y arranque del contenedor cloud con PostgreSQL TLS, migrador, métricas cerradas y apagado por señal. También se construyó y probó el contenedor self-hosted: migración automática, JWT local, almacenamiento local y ruta administrativa cloud ausente. Ambos contenedores cerraron por SIGTERM en menos de un segundo en el smoke de arranque. Estas comprobaciones no usan Neon/R2 reales ni SIAT de producción.

Pendiente para abrir el servicio: proyecto y región definitivos, secretos reales, configuración del emisor Better Auth y adaptación del caller del dashboard al contrato ID token, integración fiscal/R2 en staging, recuperación/alertas y cierre de los gates F1–F5 para los flujos ofrecidos. Email continúa desactivado. El resto del documento conserva los criterios de aceptación que deben comprobarse antes de aprobar producción.

## F0 — Contrato de despliegue

### `DEPLOYMENT_MODE=cloud`: nuestro servicio en Google Cloud Run

- `cloud` identifica exclusivamente el servicio administrado por nosotros en **Google Cloud Run**. No es un modo genérico para cualquier proveedor de nube.
- Nuestra operación comprende el servicio HTTP, Jobs de Cloud Run, PostgreSQL externo, R2 privado, identidad con Better Auth y los recursos de Google Cloud necesarios para desplegarlos.
- Los manifiestos y scripts operativos viven en [`deploy/cloudrun/`](deploy/cloudrun/README.md). R2 sigue siendo el almacenamiento elegido aunque la ejecución sea en Google Cloud Run.
- `STORAGE_DRIVER=r2` es obligatorio; `AUTO_MIGRATE=false` en los servicios. Las migraciones de aplicación y River se ejecutan con `/app/supay-migrate` mediante un Job antes del release.
- Better Auth/JWKS autentica usuarios del dashboard cloud y PostgreSQL valida su membresía en la organización vinculada al tenant. El emisor de identidad debe estar desplegado y probado junto con el backend.
- Los secretos operativos se suministran mediante Secret Manager y cuentas de servicio con los permisos necesarios.

### `DEPLOYMENT_MODE=selfhosted`: infraestructura administrada por el usuario

- Es el modo normal y predeterminado para cualquier usuario que instala Supay en su servidor, VPS, centro de datos o cuenta de nube, sea Google Cloud, AWS, Azure u otro proveedor. Usar una nube no convierte la instalación en `cloud`.
- La guía de instalación es [`docs/SELF_HOSTED.md`](../docs/SELF_HOSTED.md); Docker Compose es la ruta de referencia. El usuario administra red, PostgreSQL, persistencia, secretos, backups y actualizaciones.
- Conserva autenticación JWT propia y `STORAGE_DRIVER=local` por defecto. R2 es opcional si el operador lo configura explícitamente; elegir R2 tampoco cambia el modo de despliegue.
- Puede usar `AUTO_MIGRATE=true` con una sola réplica. Con varias réplicas, el operador debe coordinar las migraciones antes del arranque.
- No requiere cuenta de Google Cloud, IAM, Secret Manager, Cloud Tasks ni Better Auth para funcionar. Sí necesita salida a internet para SIAT y los servicios externos que el usuario elija.
- Deben conservarse los volúmenes `./storage` y `filedata`, sus permisos y la compatibilidad de las variables existentes.

### Reglas para mantener la separación

1. Compartir dominio fiscal, casos de uso, repositorios y contratos de API. Seleccionar los adaptadores de autenticación, almacenamiento y servicios operativos al componer la aplicación según `DEPLOYMENT_MODE`.
2. Activar requisitos exclusivos de nuestro Cloud Run únicamente con `DEPLOYMENT_MODE=cloud`. No deducir el modo de `GOOGLE_CLOUD_PROJECT`, `PORT`, hostname, proveedor de PostgreSQL ni driver de almacenamiento.
3. Mantener `selfhosted` como default. `RUN_MODE` decide qué procesos se ejecutan; no selecciona proveedor ni sustituye a `DEPLOYMENT_MODE`.
4. Aplicar correcciones de seguridad, aislamiento tenant, precisión monetaria, persistencia fiscal e idempotencia a **ambos modos**. Self-hosted no habilita omisiones de autenticación ni de pertenencia.
5. Separar ejemplos, instrucciones de release y pruebas operativas de cada modo. Una mejora para Cloud Run debe conservar el arranque y la operación self-hosted.
6. Tratar los profiles Compose llamados `cloud` como compatibilidad histórica, no como despliegue productivo cloud. Planificar su deprecación y corregir las guías antes de retirarlos; no romper instalaciones existentes sin transición.

### Base existente que debe conservarse

La revisión del código actual confirma estas piezas, pero falta validarlas como un sistema desplegado:

- `internal/config/config.go`: `Load` usa `selfhosted` por defecto; `ValidateStorage` exige R2 en cloud; `ValidateAutoMigrate` rechaza migración automática en cloud; `ValidateAuth` separa JWT propio de Better Auth/JWKS.
- `internal/app/factory.go`: `cloudAuth` y `selfHostedAuth` seleccionan identidad; solo self-hosted registra las rutas de autenticación local.
- `internal/repository/database/db.go`: pool cloud por defecto `10/5`, con rechazo de `DB_MAX_OPEN > 15`; self-hosted mantiene `60/15` si no se configura.
- `Dockerfile`: empaqueta servidor, migrador y dispatcher de email. El target `cloudrun` usa `10001:10001`; el target predeterminado conserva compatibilidad con los volúmenes self-hosted.
- `../docker-compose.yml`: ya configura migración automática por defecto, puerto interno `8080`, publicación predeterminada `8081` y volúmenes locales. La copia y edición de `backend/.env.example` ya están documentadas.
- `deploy/cloudrun/service.yaml`: usa `RUN_MODE=both`, CPU fuera de requests, `minScale=1`, máximo inicial configurable de tres instancias, concurrencia `40` y timeout de plataforma `120s`. La aprobación productiva exige validar el despliegue real.

## F1 — Seguridad y aislamiento tenant compartidos

**Aplica a:** cloud y self-hosted. **Gate:** antes de exponer datos de clientes.

**Áreas:** `internal/repository/postgres/`, `internal/ports/repositories.go`, `internal/usecase/`, `internal/delivery/http/` y sus módulos.

- Verificar que lectura, listado, emisión, cambios de estado, anulación, reversión y descarga de facturas usen el tenant autenticado. Cubrir lotes y workers, no solo handlers HTTP.
- Exigir tenant en filtros y operaciones de repositorio que accedan a datos de empresa. Verificar también pertenencia de sucursales y puntos de venta.
- Rechazar ausencia de identidad y responder `404` al acceso a un recurso ajeno sin revelar su existencia. Los tests aislados pueden usar configuración explícita de test; producción no puede omitir el lookup de API keys.
- Extender la verificación a empresas, sucursales, puntos de venta, clientes, catálogos, certificados, CUIS/CUFD y demás recursos por tenant. El barrido completo deja de diferirse automáticamente a v1.1.
- Conservar controles de membresía en ambos proveedores de identidad. Probar rechazo de tokens inválidos o vencidos y usuarios sin membresía vigente.
- Revisar límites de peticiones y logs para evitar exposición de secretos, tokens, certificados y datos fiscales sensibles. Comprobar los hallazgos históricos contra el código vigente antes de modificarlos.
- Si cambian firmas de interfaces, actualizar callers, workers y fakes. Los checks de handler son defensa adicional; no sustituyen aislamiento en capas compartidas.

**Aceptación:** matriz tenant A/B para todos los recursos; acceso cruzado rechazado por JWT, API key y procesos de fondo. Ejecutar integración con PostgreSQL real. No aprobar producción con huecos conocidos de aislamiento.

## F2 — Ejecución confiable en Cloud Run

**Aplica a:** infraestructura cloud y recuperación compartida de trabajos.

### Modelo objetivo inicial para producción

- Mantener inicialmente un servicio `RUN_MODE=both` si las pruebas de capacidad lo permiten, con **CPU durante toda la vida de la instancia y mínimo una instancia** para River, outbox y mantenimiento. Configurar facturación por instancia y `run.googleapis.com/cpu-throttling: "false"` en los manifiestos productivos.
- La base beta de CPU por request no garantiza progreso de procesos de fondo sin tráfico. `minScale=1` por sí solo no resuelve esa limitación. Ver [configuración de facturación de Cloud Run](https://docs.cloud.google.com/run/docs/configuring/billing-settings).
- Si la carga exige separar API y worker, usar `RUN_MODE=web` y `RUN_MODE=worker`, con CPU y mínimo de instancias adecuados para el worker. Diseñar su ciclo de vida, arranque y probes antes de habilitarlo; el modo worker por sí solo no crea un servicio desplegable.
- Reservar `minScale=0` y CPU por request para una beta síncrona explícitamente limitada o una arquitectura con otro mecanismo probado de ejecución. No prometer reintentos ni renovaciones puntuales basándose en tráfico futuro.

### Recuperación y apagado

- Coordinar HTTP, River, dispatcher, reaper y mantenimiento tras `SIGTERM`/`SIGINT` con un presupuesto **total** que deje margen dentro de la ventana de 10 segundos de Cloud Run. No sumar timeouts independientes de 10 segundos.
- `internal/app/server.go` comparte el presupuesto de apagado con River: ocho segundos en cloud y treinta para HTTP self-hosted. Validar el comportamiento ante terminación real en Cloud Run.
- Persistir trabajos antes de confirmarlos y recuperar locks vencidos sin duplicar efectos fiscales. Verificar outbox, unicidad River, transiciones e idempotencia después de interrupciones.
- Probar renovación CUFD/CUIS, reintentos y recuperación sin requests de usuarios. Una instancia mínima también puede reiniciarse; toda tarea debe tolerarlo.
- Mantener emisión POS síncrona mientras ese sea el contrato público. Incorporar `EmitAsync 202` solo con seguimiento de estado y pruebas de recuperación completos.

Cloud Run envía `SIGTERM` antes de la terminación forzada; consultar el [contrato del contenedor](https://docs.cloud.google.com/run/docs/container-contract).

**Aceptación:** pendientes progresan sin tráfico; reemplazar una instancia durante emisión no pierde trabajos ni duplica facturas. Medir y documentar el tiempo de recuperación y alertar cuando se incumpla.

## F3 — Release productivo exclusivo de Google Cloud Run

**Áreas:** `deploy/cloudrun/*`, `Dockerfile`, `cmd/migrate/`, configuración y runbooks operativos.

### Identidad y onboarding cloud

- Desplegar Better Auth en `AUTH_HOST`; verificar JWKS, issuer, audience, rotación y membresías desde el backend. El JWT local de self-hosted no sustituye este flujo.
- Cerrar aprovisionamiento organización → tenant → primera API key. El antiguo `POST /internal/companies` sigue ausente. El endpoint versionado `/v1/internal/companies` está implementado exclusivamente en cloud con ID token Google; validar su integración con el dashboard.
- Definir e implementar un mecanismo administrativo seguro e idempotente que reutilice `BootstrapCompany` y vincule `auth_organization_id`: endpoint interno con identidad de servicio o comando administrativo documentado. Verificar autenticación, autorización, reintentos y auditoría.
- Sincronizar el contrato con el servicio cloud que consume el backend y con [`docs/better-auth-cloud.md`](docs/better-auth-cloud.md). Las rutas locales `/v1/auth/*` corresponden a self-hosted.

### Red, base de datos y capacidad

- Usar Neon externo en Brasil con TLS obligatorio. Mantener conexiones de servicio y migración separadas; la del migrador debe ser directa. Cloud Run puede desplegarse en Brasil o Chile según la latencia medida; no requiere Cloud SQL ni conector VPC.
- Aplicar la misma conectividad al servicio, Job de migración y cualquier Job/worker que use la base. Un secreto `DATABASE_URL` no configura por sí solo la red.
- Presupuestar conexiones agregadas: pools × instancias, más Jobs, identidad y solapamiento de revisiones durante releases. Ajustar `maxScale` y pools a la capacidad de PostgreSQL.
- Configurar dominio, TLS, balanceador y Serverless NEG si se mantiene `internal-and-cloud-load-balancing`. Ese ingress necesita un punto de entrada provisionado.
- Bloquear `/metrics` y `/v1/metrics` desde internet y verificar monitoreo interno. IAM de servicio protege el servicio completo; no asumir protección selectiva de rutas solo por habilitar IAM.
- Escuchar en `0.0.0.0:$PORT` y configurar probes de Cloud Run; el `HEALTHCHECK` del Dockerfile no configura esas probes.
- Alinear tiempos de cliente, middleware HTTP, servidor, SIAT, firma, PDF y R2. El timeout `120s` de Cloud Run no amplía el middleware actual de `60s`.
- Separar startup/liveness de comprobación de dependencias. No reiniciar continuamente instancias por una caída transitoria de PostgreSQL; `/health` por sí solo no demuestra disponibilidad de toda la operación.

### Persistencia, secretos y artefactos

- Exigir R2 privado completo en cloud y fallo de arranque si falta configuración. XML/PDF deben persistir antes de considerar completa la operación; ninguna ruta puede degradar a almacenamiento noop.
- Conservar `local` y sus secretos de firma para self-hosted, y R2 como opción explícita. Validar requisitos del driver elegido en ambos modos.
- Configurar Secret Manager, permisos y rotación compatible con el cifrado de credenciales fiscales existentes. Eliminar secretos e instrucciones obsoletos después de cerrar onboarding.
- Preparar ejecución sin root para cloud con un target de imagen o configuración específica y permisos probados. Conservar compatibles bind mounts y volúmenes self-hosted.
- Construir desde una revisión identificable, con tag inmutable o digest. Excluir secretos, temporales y resultados locales del contexto de build.
- Ejecutar migración exitosa antes del cambio de servicio y validar la revisión antes de abrir tráfico. Adaptar el script de release si se requiere despliegue sin tráfico; no asumir que ya lo implementa.
- Usar migraciones compatibles con revisiones solapadas y documentar rollback. No revertir destructivamente la base como parte de rollback automático.
- Validar backups y restauración de PostgreSQL y artefactos, alertas y acceso operativo. El almacenamiento externo no reemplaza una prueba de recuperación.

### Servicios opcionales

- El template beta desactiva email. Si el release mantiene esa decisión, declararlo expresamente en producto y runbook.
- Si se habilita email cloud, desplegar Cloud Tasks, worker privado, identidad OIDC y Job de recuperación; probar duplicados y reintentos según [`docs/invoice-email-cloud.md`](docs/invoice-email-cloud.md).
- Estas dependencias no se convierten en requisitos para iniciar self-hosted.

**Aceptación:** staging reproducible, migraciones exitosas, login cloud, onboarding real, API key, emisión PILOTO, estado, XML/PDF privados en R2, anulación y rechazo entre tenants. Verificar métricas bloqueadas desde internet y recuperación sin tráfico.

## F4 — Consistencia fiscal y monetaria compartida

**Aplica a:** cloud y self-hosted. **Gate:** antes de facturación real.

- Verificar que estados persistidos y transiciones de emisión individual, paquetes y contingencias coincidan. Revisar `SENT` y recuperación de envíos interrumpidos.
- Usar estrategia decimal consistente desde entrada hasta base de datos, cálculos SIAT y PDF. Una conversión final de `float64` a string no demuestra precisión de todo el flujo.
- Exigir `total PDF == total DB == total SIAT` con fixtures de redondeo, descuentos, moneda, conversión y sectores habilitados.
- Revisar unicidad del outbox para permitir intentos legítimos tras rechazo sin duplicar emisiones aceptadas. Resolver mediante migración y contrato de intentos si el esquema vigente lo impide.
- Publicar sectores soportados o experimentales según evidencia. No presentar compilación exitosa o rechazo SIAT como homologación.
- Registrar rechazos sanitizados para reproducirlos mediante fixtures. Los errores de integridad fiscal se tratan como incidentes operativos.

**Aceptación:** pruebas fiscales y monetarias, lotes, contingencias, reintentos y reconciliación aprobadas para los flujos ofrecidos. La autorización/homologación SIAT para producción fiscal se verifica por separado de la infraestructura.

## F5 — Contrato frontend por modalidad

- **Self-hosted:** conservar frontend con JWT propio y `X-Company-ID`, descargas autenticadas PDF/XML, snapshot completo y protección contra doble envío. Revalidar evidencia histórica cuando cambien capas compartidas.
- **Cloud:** validar el dashboard con Better Auth, selección de empresa con membresía vigente, onboarding y las mismas operaciones fiscales contra Google Cloud Run. Forma parte del release cloud.
- Las API keys por empresa deben preservar el mismo aislamiento en ambos modos.
- Probar que reintentar una factura conserve su identidad fiscal y que una emisión nueva no reutilice accidentalmente esa identidad.
- Separar ejemplos de autenticación. No declarar completo el frontend cloud por haber pasado checks del frontend self-hosted.

## Verificación y cierre

### Comprobaciones locales y de integración

Desde `backend/`, usando una base de pruebas aislada:

```bash
# Confirmar que TEST_DATABASE_URL esté definida antes de ejecutar integración.
: "${TEST_DATABASE_URL:?Configure una base PostgreSQL de pruebas aislada}"
export TEST_DATABASE_URL
go build ./...
go vet ./...
go test -race ./... -count=1
docker build -t supay:preflight .
```

Confirmar que los tests de PostgreSQL se ejecuten realmente. Tests omitidos no cierran el gate de integración. Añadir al pipeline construcción de imagen y validación de manifiestos renderizados.

### Regresión self-hosted

- Instalación nueva siguiendo [`docs/SELF_HOSTED.md`](../docs/SELF_HOSTED.md): PostgreSQL, JWT propio, migración de una réplica y almacenamiento local.
- Emisión PILOTO, XML/PDF, anulación y aislamiento tenant; usar [`self-hosted-smoke.sh`](../scripts/self-hosted-smoke.sh) para el flujo fiscal y completar los checks de seguridad.
- Reinicio conservando volúmenes y actualización de una instalación existente. Probar R2 opcional si cambia almacenamiento.
- Arranque sin credenciales Google Cloud ni configuración Better Auth.

### Gate de producción cloud

- F1–F5 cerradas para los flujos habilitados, con evidencia de integración y staging de la revisión a desplegar.
- Infraestructura, identidad y onboarding operativos; persistencia y aislamiento probados; trabajos de fondo progresan sin tráfico.
- Smoke PILOTO, restauración y rollback ensayados, alertas configuradas y responsables operativos definidos.
- Guías alineadas: este plan, [`deploy/cloudrun/README.md`](deploy/cloudrun/README.md), [`docs/better-auth-cloud.md`](docs/better-auth-cloud.md), `.env.example` y guía self-hosted. Corregir referencias históricas que llaman `cloud` a cualquier infraestructura administrada o a un profile Compose productivo.
- Aprobar por separado el uso del ambiente fiscal de producción. Staging puede usar SIAT PILOTO aunque ejecute en Google Cloud Run.

**Orden:** F0 → seguridad F1 → ejecución F2 y release F3 → consistencia F4 y frontend F5 → staging + regresión self-hosted → gate de producción.

Una beta limitada puede tener alcance y restricciones propios. No sustituye estos criterios ni permite llamar «listo para producción» al resultado. Worker separado por capacidad, `EmitAsync` y canary avanzado pueden priorizarse después; seguridad, integridad fiscal y recuperación necesarias para los flujos ofrecidos no se difieren por etiquetar el release como beta.
