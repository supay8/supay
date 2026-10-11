# Self-hosted con tu Agent de Datadog existente

`docker-compose.datadog.yml` reutiliza el contenedor `dd-agent` creado con
`docker run`. No crea otro Agent ni requiere la API key de Datadog en Supay.
Conserva la configuración de logs, el site y los mounts de tu Agent.

## Configurar y levantar

Requiere Docker Engine sobre Linux, Docker Compose 2.24+ (o 5.x), Python 3 y
un Agent en ejecución con acceso al socket Docker, `/proc`, cgroups y logs de
contenedores. Tu comando de `docker run` ya incluye esos mounts y habilita logs.
La opción `DD_DOGSTATSD_NON_LOCAL_TRAFFIC` no es necesaria para estos checks:
Nginx, PostgreSQL y OpenMetrics se recolectan por red y no usan DogStatsD.

Desde la raíz, copia los ejemplos **solo si todavía no tienes esos archivos**:

```bash
cp -n .env.example .env
cp -n backend/.env.example backend/.env
```

En `.env` configura `POSTGRES_PASSWORD` con la contraseña real del clúster,
`DD_POSTGRES_PASSWORD` con una contraseña independiente para el usuario de
monitoreo, `DD_ENV=selfhosted` y `SUPAY_VERSION`. Puedes generar la contraseña
con `openssl rand -hex 24`. No necesitas `DD_API_KEY`, `DD_SITE` ni
`DD_POSTGRES_PASSWORD` dentro del Agent. No guardes su API key en el repositorio.
Si compartiste una API key, revócala y reemplázala en el despliegue de tu Agent.

En `backend/.env`, configura los secretos de aplicación (`BACKEND_SECRET`,
`ENCRYPTION_KEY`, `JWT_SECRET`, `STORAGE_SIGNING_SECRET`) según su ejemplo y
mantén `STORAGE_DRIVER=local` y `DEPLOYMENT_MODE=selfhosted`.
Compose fija `DATABASE_URL`, `PORT`, `RUN_MODE`, `DEPLOYMENT_MODE`,
`AUTO_MIGRATE` y `STORAGE_LOCAL_PATH`; las demás variables de la API se leen de
`backend/.env`. Los límites y puertos del stack se leen del `.env` de la raíz.

```bash
docker compose -f docker-compose.yml -f docker-compose.datadog.yml \
  --profile selfhosted up -d --build
# Espera a que el usuario de monitoreo termine de crearse.
docker compose -f docker-compose.yml -f docker-compose.datadog.yml \
  --profile selfhosted wait postgres-monitor-init
python3 deploy/datadog/connect-agent.py
```

El script conecta `dd-agent` a la red real de Compose e instala un check
PostgreSQL con credenciales del usuario `datadog`, sin poner esa contraseña en
labels de Docker. El archivo tiene permisos `0600`, propietario `dd-agent` y un
nombre específico para este proyecto dentro de `postgres.d`; conserva los demás
checks. Nginx y OpenMetrics se descubren automáticamente desde los labels.

El script **reinicia el mismo Agent una vez si cambia el check PostgreSQL**.
Esto causa una interrupción breve del monitoreo del host y conserva su API key,
variables y mounts. Al repetirlo sin cambios no reinicia. No recrea ni elimina
el contenedor existente. Tu opción `CONTAINER_COLLECT_ALL=true` sigue vigente;
los labels añaden source y service a los logs de Supay sin crear otro recolector.

Si usas otro nombre o proyecto Compose, pasa los mismos valores:

```bash
python3 deploy/datadog/connect-agent.py --agent dd-agent --project-name mi-supay
```

Si arrancaste con un archivo de entorno alternativo, añade también
`--env-file ruta/al/archivo.env` al script.

Repite el script si recreas el Agent o la red de Supay: la conexión de red y el
archivo copiado sobreviven a `docker restart`, pero no a eliminar y recrear el
contenedor. Para una instalación permanente, respalda/monta el directorio
`/etc/datadog-agent/conf.d/postgres.d` de tu Agent y conecta la red tras su creación.

Frontend: <http://localhost:3000>. Nginx reenvía `/api` a `api:8080` y sirve el
frontend compilado, sin servidor de desarrollo ni API keys en el bundle.
API directa: <http://localhost:8081/health>. PostgreSQL y la API directa solo se
publican en loopback. Para pruebas desde otra máquina, cambia
`FRONTEND_BIND=0.0.0.0`; un despliegue real requiere TLS y backups.
Los volúmenes `pgdata`, `filedata` y `./storage` conservan los datos.

`postgres-monitor-init` crea/actualiza el usuario `datadog` con `pg_monitor`, sin
permisos de escritura de negocio, incluso con volúmenes ya existentes. Cambiar
`POSTGRES_PASSWORD` en `.env` no cambia la contraseña de un clúster ya creado.
Para rotar **la contraseña de monitoreo**:

```bash
# Edita DD_POSTGRES_PASSWORD en .env y después:
docker compose -f docker-compose.yml -f docker-compose.datadog.yml \
  --profile selfhosted up -d --force-recreate postgres-monitor-init
docker compose -f docker-compose.yml -f docker-compose.datadog.yml \
  --profile selfhosted wait postgres-monitor-init
python3 deploy/datadog/connect-agent.py
```

## Qué se mide

- CPU, memoria, red y E/S por contenedor mediante la integración Docker.
  Filtre por `service:supay-api`, `service:supay-frontend` y
  `service:supay-postgres`, junto con `env:selfhosted`.
- API: solicitudes, duración, solicitudes en vuelo, outbox pendiente,
  goroutines, heap de Go y memoria residente, desde `/metrics` mediante
  OpenMetrics. Las métricas se publican bajo `supay.*`; los contadores reciben
  el sufijo `.count` del check OpenMetrics. La lista es explícita para acotar
  cardinalidad y volumen de métricas personalizadas.
- PostgreSQL: conexiones, transacciones, bloqueos y estadísticas de la base
  mediante la integración `postgres`.
- Frontend: conexiones y solicitudes de Nginx mediante `stub_status` en el
  puerto interno 8081. El consumo de JavaScript en el navegador y Web Vitals
  requieren Datadog RUM, que no está instrumentado aquí.
- Logs de los tres servicios con etiquetas separadas. Nginx registra método,
  estado, duración y bytes, sin URL, query string ni credenciales. PostgreSQL no
  tiene logging de sentencias activado por esta configuración.

APM y Database Monitoring (DBM) no están habilitados. OpenMetrics y los logs
pueden generar cargos según su plan de Datadog. El Agent necesita acceso al
socket de Docker para descubrir contenedores; solo debe ejecutarse como
componente de confianza en el host.

## Verificación y medición

```bash
docker compose -f docker-compose.yml -f docker-compose.datadog.yml \
  --profile selfhosted ps -a
docker exec dd-agent agent status
docker exec dd-agent agent configcheck
docker compose --profile selfhosted stats api frontend postgres
curl -f http://localhost:3000/healthz
curl -f http://localhost:3000/api/health
```

En `agent status`, confirme checks `docker`, `postgres`, `nginx` y `openmetrics`
sin errores de autenticación o conectividad. En Datadog, abra Infrastructure /
Containers y Metrics Explorer y filtre por `env:selfhosted` y los servicios.
Si falla un check, puede ejecutarlo con `agent check postgres`,
`agent check nginx` o `agent check openmetrics` dentro del contenedor.

Los límites iniciales son API 1 CPU/512 MiB, PostgreSQL 1 CPU/1 GiB y frontend
0.5 CPU/128 MiB; son presupuestos para experimentar, no un dimensionamiento de
producción. El Agent existente conserva sus límites actuales. Ajuste las variables
`*_CPUS` y `*_MEMORY` tras medir una carga representativa. CPU limita
por throttling y exceder el límite de memoria puede provocar un OOM kill.

Mida primero en reposo y después repita el mismo flujo de navegación y llamadas
a la API con concurrencia creciente, en ambiente PILOTO del SIAT. Compare CPU,
memoria, E/S, duración HTTP y conexiones PostgreSQL durante el mismo intervalo.
El costo de los workers queda incluido en `supay-api`. Para detener el stack use
el mismo comando Compose con `stop`. Para eliminar los contenedores con `down`,
desconecte antes el Agent de la red (`docker network disconnect supay_default
dd-agent`, adaptando el nombre del proyecto) para que Compose pueda eliminarla.
Si retira Supay definitivamente, elimine también su archivo específico dentro
de `postgres.d` y reinicie el Agent para retirar el check.
**No use `down -v` si necesita conservar datos**. Respalde PostgreSQL,
`filedata` y `./storage` juntos.

Referencias oficiales: [Docker Agent](https://docs.datadoghq.com/containers/docker/),
[PostgreSQL](https://docs.datadoghq.com/integrations/postgres/),
[Nginx](https://docs.datadoghq.com/integrations/nginx/) y
[OpenMetrics](https://docs.datadoghq.com/integrations/openmetrics/).
