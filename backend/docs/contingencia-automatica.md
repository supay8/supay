# Recuperación automática del SIAT

La API emite de forma síncrona. Si se pierde la respuesta después de enviar un
XML firmado, la factura conserva su CUF, XML y solicitud fiscal original en
`SENDING`. Volver a llamar a emitir esa misma factura devuelve un conflicto;
no se crea otra identidad fiscal para esa venta.

Un fallo de conectividad abre un evento local por punto de venta. Las siguientes
ventas utilizan el CUIS y CUFD históricos disponibles y se emiten `OFFLINE` sin
esperar otro timeout. La indisponibilidad del servicio del SIN se registra con
motivo 2; un evento declarado como corte de Internet conserva motivo 1. No se
puede iniciar esta continuidad sin credenciales fiscales utilizables. El CUFD
que era válido al comenzar una caída del SIN se limita a 72 horas desde su
inicio de vigencia. Si se supera ese límite, se requiere atención.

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

## Referencias

- [Contingencias y eventos significativos del SIN](https://siatanexo.impuestos.gob.bo/index.php/emision-y-envio-de-facturas/contingencia/contingencia-y-eventos-significativos).
- [Ingreso a contingencia](https://siatanexo.impuestos.gob.bo/index.php/emision-y-envio-de-facturas/contingencia/ingreso-a-contingencia).
- [Consulta de eventos](https://siatinfo.impuestos.gob.bo/index.php/facturacion-en-linea/implementacion-servicios-facturacion/operaciones/consulta-evento-significativo).
- [Códigos de respuesta del SIN](https://siatinfo.impuestos.gob.bo/index.php/facturacion-en-linea/implementacion-servicios-facturacion/codigos-error-siat).
