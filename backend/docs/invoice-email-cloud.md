# Email de factura cloud — Azure principal y proveedores intercambiables

Esta función opera con `DEPLOYMENT_MODE=cloud`. El procesamiento fiscal y la
cola no dependen del proveedor de salida. Azure Communication Services Email
es el predeterminado; otro SMTP se selecciona con `EMAIL_PROVIDER=smtp`.
Consulte [la arquitectura y configuración de proveedores](email-providers.md).

Hay dos niveles de activación: `INVOICE_EMAIL_ENABLED=true` para los procesos
cloud y la preferencia `invoiceEmailEnabled` por empresa. El JSON público para
actualizar una empresa es:

```json
{"invoiceEmailEnabled": true}
```

Su valor inicial es `false`. El snapshot de la factura debe contener un email
no vacío. Al pasar a `ACCEPTED` u `OBSERVED`, tanto individualmente como por
paquete/lote, la transacción fiscal crea la notificación persistida. Los datos
de esa notificación son neutrales: tenant, factura, destinatario y estado.

La API intenta publicarla en Cloud Tasks. Si la publicación falla, la emisión
fiscal exitosa se conserva y el Job de recuperación vuelve a intentarlo.
Cloud Tasks invoca un trabajador privado con identidad OIDC:

```http
POST /internal/tasks/send-invoice-email
Authorization: Bearer <ID token de supay-email-tasks>
Content-Type: application/json

{"notificacion_id":"<uuid>"}
```

El trabajador genera el PDF, lee el XML privado y envía ambos por el proveedor
configurado. Solo confirma la tarea después de la aceptación del correo y el
registro `SENT`. Los errores devuelven `5xx` y conservan los reintentos.

## Preparar Azure

Seguir [los requisitos oficiales de Microsoft](https://learn.microsoft.com/en-us/azure/communication-services/quickstarts/email/send-email-smtp/smtp-authentication):
dominio/remitente verificados y vinculados al recurso ACS, aplicación Entra
con los permisos indicados, SMTP Username listo para usar y un client secret
vigente. No se necesita mover el backend de Google Cloud Run a Azure.

Configurar el worker con `smtp.azurecomm.net`, puerto `587`, STARTTLS y LOGIN.
No colocar secretos en archivos versionados ni en los manifiestos. Los nombres
en Secret Manager siguen siendo `supay-smtp-username` y `supay-smtp-password`.
El valor de contraseña corresponde al client secret de Entra.

## Preparar Google Cloud

Desde la raíz del repositorio, con las variables del
[runbook de Cloud Run](../deploy/cloudrun/README.md) ya exportadas:

```bash
export ENABLE_EMAIL=true
export EMAIL_PROVIDER=azure
export EMAIL_FROM=facturas@tu-dominio-verificado.example
export EMAIL_WORKER_URL=https://URL-REAL-DEL-WORKER.run.app

APPLY_GCP=yes backend/deploy/cloudrun/bootstrap-gcp.sh
```

El bootstrap crea o actualiza la infraestructura opcional:

- APIs de Cloud Tasks y Scheduler;
- cuentas `supay-email-worker`, `supay-email-tasks` y `supay-scheduler`;
- secretos SMTP y permisos de lectura solo para el worker;
- permisos del worker sobre PostgreSQL/R2;
- cola `invoice-emails`, con 12 intentos y backoff de 10 a 3600 segundos;
- permisos para que el runtime publique tareas y use la identidad OIDC prevista.

Agregue versiones habilitadas a ambos secretos SMTP. El bootstrap no recibe,
almacena en el repositorio ni imprime sus valores. El usuario de Azure puede
ser un nombre SMTP libre, no necesariamente la dirección del remitente.

`EMAIL_WORKER_URL` debe coincidir con el URL `run.app` real del servicio
`supay-email-worker`. En una primera instalación, si aún no conoce ese URL,
renderice los cuatro manifiestos con un origen HTTPS provisional y despliegue
**solo el worker**, sin permitir invocación pública:

```bash
backend/deploy/cloudrun/render.sh
# Primero aplicar el Job de migración si la base todavía no tiene esquema.
gcloud run services replace backend/deploy/cloudrun/rendered/email-worker.yaml \
  --project "$PROJECT_ID" --region "$REGION"
export EMAIL_WORKER_URL="$(gcloud run services describe supay-email-worker \
  --project "$PROJECT_ID" --region "$REGION" --format='value(status.url)')"
```

No habilite aún la API con email usando el origen provisional. El render final
sustituye ese valor en el publicador, worker y Job; el deploy valida que coincida
con el URL del worker antes de habilitar la API.

## Render y release

```bash
backend/deploy/cloudrun/render.sh
python3 -m unittest discover -s backend/deploy/cloudrun -p 'test_*.py'
APPLY_GCP=yes backend/deploy/cloudrun/deploy.sh
```

`ENABLE_EMAIL=true` ahora habilita efectivamente el publicador en la API y
prepara el worker/Job, con la misma imagen inmutable. El orden de release es:

1. Preflight de cuentas, cola y secretos, antes de cualquier migración.
2. Migraciones exitosas de aplicación/River.
3. Actualizar worker privado, retirar bindings públicos si existían y conceder
   invocación a `supay-email-tasks`.
4. Validar URL y audiencia.
5. Actualizar el Job de recuperación y su permiso `run.invoker` para Scheduler.
6. Crear/actualizar su ejecución cada minuto con token OAuth contra la API de
   Cloud Run Jobs, reanudándola si estaba pausada.
7. Actualizar la API con el publicador de email habilitado.

Un fallo del worker o de la recuperación detiene el release antes de actualizar
la API. El trabajador usa ingress interno e IAM; no se le concede `allUsers` ni
`allAuthenticatedUsers`. La identidad OIDC se comprueba además en el handler.

Para otro SMTP, configure `EMAIL_PROVIDER=smtp`, `SMTP_HOST`, `SMTP_PORT` y
`SMTP_AUTH` según [el contrato de proveedores](email-providers.md), cambie los
valores de los secretos y haga un release. No se migran notificaciones ni datos
fiscales para cambiar de proveedor.

## Desactivar y operar

Al renderizar con `ENABLE_EMAIL=false` la API deja de publicar inmediatamente
nuevos correos y el deploy pausa el Scheduler de recuperación existente.
No elimina notificaciones ni purga tareas: las ya publicadas todavía pueden
completarse. Deshabilitar la preferencia de una empresa evita crear futuras
notificaciones automáticas para esa empresa.

La tarea tiene nombre determinista por notificación; `AlreadyExists` al
publicar se considera éxito. Vigilar filas `PENDING` vencidas, locks antiguos,
intentos de publicación/entrega y errores SMTP. No incluir secretos ni datos
fiscales completos en logs.

El envío sigue siendo al menos una vez. Un crash entre la aceptación remota y
el commit `SENT` puede duplicar un correo. No se hace fallback automático a
otro proveedor tras un error ambiguo. La aceptación SMTP tampoco garantiza
entrega al buzón: contrastar fallos, rebotes y entregabilidad con Azure.

## Verificación antes de abrir

Las pruebas locales cubren LOGIN/PLAIN, TLS explícito e implícito, certificado
no confiable, credenciales rechazadas, cancelación, MIME PDF/XML, continuidad
de estados al cambiar de proveedor y contratos del release con Google simulado.
No necesitan cuentas ni envían correos reales.

Para aprobar el entorno real, emitir una factura PILOTO con destinatario de
prueba, recibir PDF/XML completos, comprobar `SENT`, rechazar llamadas al worker
sin la identidad correcta y ensayar recuperación tras un fallo SMTP. Verificar
que self-hosted arranque sin configuración Azure o SMTP.

Referencias: [Cloud Tasks con autenticación](https://docs.cloud.google.com/tasks/docs/creating-http-target-tasks),
[Scheduler para Cloud Run Jobs](https://docs.cloud.google.com/run/docs/execute/jobs-on-schedule).
