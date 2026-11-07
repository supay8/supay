# Proveedores de email

El envío fiscal usa un contrato estable, `ports.EmailProvider`, que recibe
`domain.EmailMessage` con destinatario, asunto, texto, HTML y adjuntos.
El proveedor se selecciona en el composition root; los casos de uso fiscales,
el outbox, Cloud Tasks y el procesador no conocen Azure ni SMTP.

```mermaid
flowchart LR
    Fiscal[Emisión aceptada u observada] --> Outbox[Notificación persistida]
    Outbox --> Tasks[Cloud Tasks]
    Tasks --> Processor[Procesador de factura]
    Processor --> Port[ports.EmailProvider]
    Port --> Azure[Azure ACS SMTP]
    Port --> SMTP[SMTP configurable]
```

## Selección y compatibilidad

- `EMAIL_PROVIDER=azure` es la opción predeterminada para instalaciones nuevas.
- `EMAIL_PROVIDER=smtp` selecciona otro servicio SMTP.
- Sin `EMAIL_PROVIDER`, una instalación antigua que ya define un `SMTP_HOST`
  distinto de `smtp.azurecomm.net` conserva el proveedor SMTP. Esta compatibilidad
  no invalida una selección explícita: `EMAIL_PROVIDER=azure` rechaza otro host.
- Un proveedor desconocido o una configuración incompleta del trabajador detiene
  el arranque. No se degrada a un proveedor ficticio que descarte mensajes.
- Los proveedores se cambian en configuración, no mediante fallback automático
  por error de envío. Tras una aceptación ambigua, enviar por otro servicio
  podría duplicar la factura en el buzón.

## Azure principal

La implementación sigue el flujo SMTP documentado por Microsoft:

```dotenv
EMAIL_PROVIDER=azure
SMTP_HOST=smtp.azurecomm.net
SMTP_PORT=587
SMTP_AUTH=login
EMAIL_FROM=facturas@dominio-verificado.example
EMAIL_FROM_NAME=Supay
```

`SMTP_HOST` puede omitirse en Azure; el adaptador fija el endpoint oficial.
El puerto es 587, STARTTLS es obligatorio y se valida el certificado con TLS
1.2 o superior. Azure utiliza `LOGIN`, sin intentar PLAIN si la autenticación
falla. No se usa `smtp.office365.com` ni una contraseña personal de Microsoft.

En Azure se necesita:

1. Un recurso Email Communication Services con dominio y remitente verificados.
   Para un dominio propio, completar validación DNS, SPF y DKIM.
2. Vincular el dominio al recurso Azure Communication Services.
3. Una aplicación/service principal de Microsoft Entra con los permisos sobre
   ese recurso descritos en la guía de Microsoft. Usar el rol documentado o un
   rol personalizado con las operaciones necesarias.
4. Crear un **SMTP Username** vinculado a la aplicación; su estado debe ser
   `Ready to use`.
5. Configurar `SMTP_USERNAME` con ese usuario y `SMTP_PASSWORD` con el **valor**
   de un client secret vigente de la aplicación, no con el ID del secreto.

En Google Cloud Run esas dos credenciales se leen de Secret Manager:
`supay-smtp-username` y `supay-smtp-password`. Solo el trabajador de email
necesita acceso a ellas. Planificar su renovación antes de que expire el
client secret. El backend sigue ejecutándose en Google Cloud Run.

La autenticación Entra de este flujo se realiza en el endpoint SMTP de Azure.
No hace falta instalar un SDK de otro lenguaje ni introducir credenciales de
Azure en el procesador fiscal.

Referencias oficiales:
[autenticación SMTP](https://learn.microsoft.com/en-us/azure/communication-services/quickstarts/email/send-email-smtp/smtp-authentication),
[dominios y autenticación de remitente](https://learn.microsoft.com/en-us/azure/communication-services/concepts/email/email-domain-and-sender-authentication).

Microsoft anunció el retiro de ACS Email para el 30 de septiembre de 2028.
Azure permanece como proveedor principal por decisión del proyecto; el contrato
permite sustituirlo sin migrar las notificaciones ni modificar la emisión.
Ver [guía de ciclo de vida](https://learn.microsoft.com/en-us/azure/communication-services/acs-retirement-and-breaking-changes-guide#acs-email).

## Otro SMTP

```dotenv
EMAIL_PROVIDER=smtp
SMTP_HOST=smtp.proveedor.example
SMTP_PORT=587
SMTP_AUTH=auto
EMAIL_FROM=facturas@dominio-verificado.example
```

Se conservan `SMTP_USERNAME`, `SMTP_PASSWORD`, `EMAIL_FROM_NAME` y
`SMTP_TIMEOUT` (30 segundos por defecto). `SMTP_AUTH=auto` selecciona PLAIN si
el servidor lo anuncia o LOGIN en su ausencia. También puede fijarse `plain`
o `login`; no se prueba otro mecanismo tras un rechazo de credenciales.

El puerto 465 usa TLS implícito; los demás exigen STARTTLS. No se permite
transporte sin cifrar ni certificados sin validar. Un relay autenticado debe
recibir usuario y contraseña juntos; el modo SMTP también admite relays TLS
sin autenticación cuando el operador los configura así.

## Añadir otro proveedor

1. Crear un adaptador que implemente `ports.EmailProvider.Send`.
2. Registrarlo en `internal/adapters/email/provider.go` con su validación y
   configuración. Si necesita campos nuevos, agregarlos en configuración y
   manifiestos, sin cambiar `domain.EmailMessage` por estructuras del SDK.
3. Añadir pruebas del contrato con destinatario, PDF/XML, errores y cancelación.
4. Revisar licencia y fijar versión de cualquier dependencia nueva. El proyecto
   admite nuevas dependencias de email MIT o Apache, sin cargos de licencia.

El proveedor devuelve éxito cuando el servicio acepta el mensaje, no cuando
llega a la bandeja de entrada. Solo entonces el procesador marca `SENT`.
El error después de una aceptación `DATA` al cerrar SMTP no dispara otro envío.
Errores previos mantienen el mecanismo existente de reintentos de Cloud Tasks.
Una notificación ya marcada `SENT` no se reenvía al cambiar de proveedor.
El transporte completo respeta la cancelación y el timeout configurado.

La garantía sigue siendo al menos una vez: una caída después de la aceptación
remota y antes del commit `SENT` puede producir un duplicado. Este cambio no
introduce promesas de entrega exactamente una vez.

## Dependencia y licencias

Se usa `github.com/emersion/go-sasl`, versión fijada
`v0.0.0-20241020182733-b788ff22d5a6`, para el mecanismo LOGIN. Tiene licencia
**MIT**, sin dependencias externas. Transporte, TLS y MIME usan las bibliotecas
estándar de Go que ya forman parte del proyecto.

Es una biblioteca comunitaria; no se presenta como SDK ni recomendación de
paquete de Microsoft. Las recomendaciones de Microsoft aplicadas aquí son la
configuración ACS, Entra y TLS. No se conserva la biblioteca SMTP más amplia
que se evaluó inicialmente.

[Licencia completa](../third_party/go-sasl.LICENSE), copiada también a
`/app/licenses/go-sasl.LICENSE` en las imágenes cloud y self-hosted.

## Separación de modalidades

El envío automático de facturas continúa siendo una función cloud. La creación
de adaptadores reutilizables no obliga a self-hosted a configurar Azure,
credenciales SMTP, Cloud Tasks ni otras dependencias administradas.
La preferencia por empresa y la habilitación global siguen siendo necesarias.
Para preparar el despliegue, consulte [el runbook de email cloud](invoice-email-cloud.md).
