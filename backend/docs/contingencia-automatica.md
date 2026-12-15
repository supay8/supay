# Recuperación automática del SIAT

La API emite de forma síncrona. Si se pierde la respuesta después de enviar un
XML firmado, la factura conserva su CUF, XML y solicitud fiscal original en
`SENDING`. Volver a llamar a emitir esa misma factura devuelve un conflicto;
no se crea otra identidad fiscal para esa venta.

El PDF también se genera y persiste para una factura `SENDING` cuyo XML firmado
ya está guardado. Incluye la leyenda «PENDIENTE DE CONFIRMACIÓN DEL SIAT» y puede
descargarse mientras se concilia el CUF. Cada estado conserva una versión PDF
inmutable; al confirmar la factura se publica la representación actualizada,
sin modificar el XML ni enviar un correo de aceptación antes de tiempo.

Un fallo de conectividad abre un evento local por punto de venta. Las siguientes
ventas utilizan el CUIS y CUFD históricos disponibles y se emiten `OFFLINE` sin
esperar otro timeout. La indisponibilidad del servicio del SIN se registra con
motivo 2; un evento declarado como corte de Internet conserva motivo 1. No se
puede iniciar esta continuidad sin credenciales fiscales utilizables. El CUFD
que era válido al comenzar una caída del SIN se limita a 72 horas desde su
inicio de vigencia. Si se supera ese límite, se requiere atención.

Las respuestas SOAP que contienen fallas internas del SIN, como la imposibilidad
de obtener una conexión de su `DataSource` o de inicializar
`PoolableConnectionFactory`, también abren la contingencia aunque el HTTP sea
exitoso y el código SIAT sea `-1`. El envío online ya realizado conserva su CUF
en `SENDING` para conciliación automática; las siguientes ventas se emiten
`OFFLINE` mientras el evento siga abierto. Las observaciones fiscales siguen
produciendo un rechazo y no activan contingencia.

## Proceso de recuperación

El proceso `RUN_MODE=worker` o `RUN_MODE=both` ejecuta la recuperación al arrancar
y luego cada 30 segundos. Usa PostgreSQL para descubrir trabajo pendiente,
conservar reintentos y obtener una reserva exclusiva por empresa/punto de venta.
Los fallos aumentan la espera hasta un máximo de 10 minutos. La reserva vence
tras dos minutos y cada ejecución del punto de venta tiene un timeout de un
minuto, de modo que otro proceso puede recuperar el trabajo tras un reinicio.
El trabajo manual de registro de eventos comparte esa reserva.

1. Comprueba comunicación y obtiene credenciales actuales. Conserva separado
   el CUFD histórico con el que se emitieron las facturas de contingencia.
   La comprobación de comunicación no exige el payload de catálogos ni CUIS.
   Para sincronizar catálogos, el adaptador completa la identidad desde la
   configuración del SDK antes de validar; el código de sistema proviene de
   `SIAT_CODIGO_SISTEMA` y el cliente se resuelve por empresa.
2. Consulta el CUF original de las emisiones `SENDING` con más de dos minutos.
   Una aceptación confirmada reconcilia la misma factura. Solo una respuesta
   explícita 924/946 permite sustituirla por una factura fuera de línea.
3. Antes de esa sustitución, archiva las referencias del XML y, si existía, del
   PDF original en `invoice_documents`. Conserva sus objetos inmutables; no los
   elimina del almacenamiento. Usa la solicitud fiscal congelada antes del
   envío original para preparar el documento fuera de línea.
4. Cierra el evento cuando el servicio vuelve a responder y no hay emisiones
   en curso. Las nuevas emisiones y el cierre se coordinan bajo un bloqueo del
   evento. Su intervalo queda fijo para poder recuperar respuestas perdidas.
5. Consulta eventos registrados antes de registrar uno nuevo. Un registro cuya
   respuesta se perdió puede recuperarse por motivo e intervalo exactos.
6. Envía los XML originales fuera de línea, agrupados por evento, CUFD, sector,
   tipo y modalidad, en paquetes de hasta 500 facturas. Consulta su validación.
   Una factura no se marca aceptada por el mero envío del paquete.

Si se pierde la recepción de un paquete, conserva su reserva y verifica los CUF.
Si todos están confirmados, reconcilia el lote sin reenviarlo. Los resultados
mixtos o sin confirmación requieren revisión: nunca se reenvía a ciegas.
Los mensajes y el próximo reintento se guardan en `siat_recovery_tasks` y los
fallos se registran en los logs del worker. Un evento fuera del plazo de 48 horas
posterior a su finalización se mantiene para atención, sin un envío automático
fuera de plazo.

## Activación

Aplicar la migración `000023_contingency_recovery` antes de arrancar el código
nuevo, y mantener al menos un proceso `worker` o `both` activo. Con `web` solamente
la API puede emitir fuera de línea, pero la regularización no se ejecuta.
En Cloud Run, el worker requiere CPU disponible para procesos en segundo plano;
no debe depender únicamente de peticiones HTTP para mantenerse ejecutándose.

Los eventos anteriores reciben su CUFD histórico cuando las facturas vinculadas
permiten identificarlo. Una emisión incierta anterior que carezca de la solicitud
fiscal congelada puede confirmarse si el SIN reconoce su CUF; si no lo reconoce,
requiere conciliación asistida para evitar reconstruir datos fiscales distintos.

## Consulta desde el panel

El detalle de facturas solicita `include=pos,cufd` para mostrar el punto de venta
y el CUFD original de emisión, tanto online como en contingencia.
`GET /v1/siat/events/{posId}/context` devuelve el CUFD vigente y, si existe una
contingencia pendiente, su CUFD histórico e intervalo. Esta consulta verifica
la empresa propietaria del POS y no renueva credenciales ni registra eventos.
El formulario conserva las horas de Bolivia y los milisegundos del intervalo.
El contexto incluye la cantidad de facturas vinculadas y sus fechas mínima y
máxima, incluidas las ya enviadas o aceptadas. En el registro manual, las fechas explícitas se transmiten al SIAT sin
compararlas con las fechas de las facturas ni ampliar el intervalo. El SIAT
decide su validez fiscal y sus códigos/mensajes se conservan en la respuesta.
Los límites de las facturas son información para el operador. El cierre manual
mantiene el bloqueo de emisiones concurrentes; la recuperación automática
conserva sus comprobaciones de cobertura.

Para eventos abiertos, el formulario utiliza por defecto la hora del registro
como fin, salvo que se ingrese una hora manualmente. Vuelve a consultar las
fechas de las facturas antes de enviar. Un evento cerrado pendiente de
confirmación conserva su intervalo para consultar una recepción perdida.
Si un evento registrado con una versión anterior dejó facturas fuera, el
reintento muestra su número y las fechas en Bolivia. Cambiar solo el intervalo
local no modifica lo que recibió el SIN: requiere conciliación del caso.

La consulta SOAP de eventos incluye el CUFD vigente. Como go-siat v2.1.1 no
expone ese campo en su modelo de consulta, el adaptador lo agrega mediante un
transporte limitado a esa operación. Los rechazos de consulta y registro se
devuelven como `422 SIAT_REJECTED`, con los códigos y mensajes del SIN; el 914
incluye orientación para revisar el CUFD vigente sin sustituir el histórico.

## Historial y validación desde el frontend

Operación → Lotes conserva los envíos del POS aunque ya no haya facturas por
enviar. «Ver y validar» abre la recepción, la pertenencia original del lote,
los CUF, el CUFD, los estados actuales de las facturas y las consultas al SIN.
«Consultar validación SIAT» usa el ID del lote almacenado, sin confundirlo con
el código de recepción. Un 901 continúa pendiente y un 904 muestra las
observaciones sin marcar automáticamente todas las facturas como aceptadas.
Solo una validación confirmada 908 produce la aceptación del lote.

Operación → Contingencia lista también los eventos registrados y las facturas
aceptadas. El registro del evento se muestra separado de la aceptación fiscal.
Permite filtrar por POS, registro y recepción, revisar todas las facturas del
evento y abrir sus lotes. Ambos historiales tienen paginación y exportación CSV;
el detalle del lote ofrece una descarga JSON de su auditoría. Las horas visibles
corresponden a Bolivia, con año y segundos.

Aplicar `000024_batch_validation_audit` antes de desplegar esta versión. Las
nuevas consultas de validación se guardan en `sent_package_checks` dentro de la
misma transacción que actualiza el lote y sus facturas. El historial es de solo
inserción y se consulta siempre por tenant. No se reconstruyen consultas que
no se guardaron en versiones anteriores: esos lotes conservan su estado,
pertenencia y última consulta conocida.

Los endpoints de lectura son `GET /v1/siat/batches`,
`GET /v1/siat/batches/{id}`, `GET /v1/siat/contingencies` y
`GET /v1/siat/contingencies/{id}`. Consultar el historial no contacta al SIAT.

## Referencias

- [Contingencias y eventos significativos del SIN](https://siatanexo.impuestos.gob.bo/index.php/emision-y-envio-de-facturas/contingencia/contingencia-y-eventos-significativos).
- [Ingreso a contingencia](https://siatanexo.impuestos.gob.bo/index.php/emision-y-envio-de-facturas/contingencia/ingreso-a-contingencia).
- [Consulta de eventos](https://siatinfo.impuestos.gob.bo/index.php/facturacion-en-linea/implementacion-servicios-facturacion/operaciones/consulta-evento-significativo).
- [Códigos de respuesta del SIN](https://siatinfo.impuestos.gob.bo/index.php/facturacion-en-linea/implementacion-servicios-facturacion/codigos-error-siat).
