# Renovación fiscal automática

Después de configurar empresa, token delegado, certificado y punto de venta,
ejecutar setup una vez. La integración puede usar `/v1/invoices/emit` sin
programar llamadas diarias al panel, CUIS, CUFD o sincronización.

## Antes de emitir

`FiscalReadinessService` comprueba los requisitos antes de crear la factura.
Si ya están vigentes, reutiliza lo guardado sin llamar al SIAT. Si faltan o
vencieron, prepara CUIS, CUFD y los siete catálogos críticos: actividades,
productos/servicios, relación actividad-sector, unidades de medida, monedas,
métodos de pago y leyendas.

La preparación también se aplica al emitir un borrador pendiente. Se omite
en documentos ya preparados y en contingencias que conservan su CUFD histórico:
renovar el código corriente no reescribe el XML ni el CUF de una factura.
Una previsualización puede actualizar requisitos fiscales; no crea facturas.

El CUIS se resuelve antes de usar o solicitar un CUFD. Si se refrescó después
de generar el CUFD anterior, se solicita otro. Ese control usa fechas guardadas
y sigue funcionando tras un reinicio, incluso si la solicitud anterior de CUFD
falló después de renovar el CUIS.

Los errores de lectura de PostgreSQL no se interpretan como códigos ausentes.
Un CUFD sin confirmación, código o vigencia futura tampoco se usa para emitir.
La respuesta CUIS 980 con un código todavía vigente sigue siendo compatible;
no se vuelve a pedir en cada venta durante la hora siguiente a la consulta.

## Mantenimiento anticipado

El proceso ejecuta mantenimiento al arrancar y periódicamente con
`MAINTENANCE_ENABLED=true` (predeterminado). Funciona en `RUN_MODE=web`,
`worker` y `both`; el proceso dedicado de email no lo ejecuta.

- Revisión: `CREDENTIAL_RENEWAL_INTERVAL=1h` por defecto.
- CUFD: anticipación `CUFD_RENEWAL_LEAD=4h`.
- CUIS: ventana `CUIS_RENEWAL_LEAD=720h`, respetando la vigencia persistida.
- Catálogos: renovación anticipada al alcanzar 20 horas; su límite de uso
  confirmado sigue siendo 24 horas. El mantenimiento también refresca los
  demás catálogos que setup haya inicializado, sin ejecutar como catálogos las
  consultas de hora o comunicación.

El mantenimiento aísla fallos por empresa/punto de venta. Cuando el proceso no
estuvo ejecutándose, la siguiente emisión recupera los requisitos vencidos.
En un servicio que suspende CPU mientras está inactivo, la preparación durante
la solicitud evita depender exclusivamente de que haya corrido el temporizador.

## Concurrencia y errores

La preparación y renovación de credenciales comparten un bloqueo PostgreSQL
por empresa/POS, válido entre réplicas. Después de adquirirlo se vuelve a leer
el estado: la segunda venta reutiliza lo que renovó la primera. Los que esperan
liberan conexiones entre intentos; el bloqueo se libera al terminar, fallar o
cancelarse. No se necesitan migraciones adicionales para este bloqueo.

Si el SIAT rechaza o no responde, el backend conserva el error estructurado y
aplica una espera de 30 segundos por POS/instancia antes de volver a intentar
la preparación fallida. No mantiene una venta abierta indefinidamente ni
promete emitir cuando el SIAT no entrega requisitos válidos.

Una actualización fallida conserva la fecha del último catálogo confirmado.
Ese catálogo sigue siendo utilizable dentro de las 24 horas originales, sin
marcar la actualización fallida como exitosa. La API sigue mostrando `FAILED`
y las observaciones del intento. Una respuesta vacía (`EMPTY`) o un catálogo
sin confirmación previa o vencido no habilita la emisión.

Los tokens delegados y certificados son material provisto por el titular:
si vencen o son revocados, se deben reemplazar. La renovación automática no
cambia las habilitaciones tributarias del contribuyente.

## Pruebas ejecutadas

- HTTP, PostgreSQL y SDK reales con el SIN simulado: se vencieron CUIS, CUFD y
  catálogos de una empresa sintética. La siguiente venta renovó un CUIS, un
  CUFD y siete catálogos y terminó aceptada por el receptor simulado.
- Se reinició la aplicación y una segunda venta reutilizó la renovación
  guardada sin nuevas llamadas de renovación. Se comprobó el historial CUFD.
- El recorrido anterior se ejecutó en modalidades electrónica y computarizada.
- Pruebas concurrentes con detector de carreras: 25 ventas preparándose a la
  vez, recuperación otro día, rechazo temporal, espera y posterior recuperación.
- PostgreSQL real: dos coordinadores compartiendo el mismo bloqueo,
  concurrencia con pool limitado, cancelación y liberación del bloqueo.
- Se comprobó que fallar una actualización conserva el último éxito y que un
  CUFD previo a la rotación CUIS no se reutiliza después de un intento fallido.

El SIN simulado comprueba la integración local; no acredita aceptación real
de documentos por el SIN. No se emitieron facturas de la empresa del usuario.

Repetición del escenario HTTP en una base desechable `supay_sector_e2e_*`:

```sh
SECTORS_E2E_DATABASE_URL="$TEST_DATABASE_URL" go test ./internal/app -run 'TestRecentSectorsEndToEnd/.*/next_day_renewal' -count=1 -v
```

Las pruebas de repositorio requieren `TEST_DATABASE_URL` de pruebas y limpian
esa base. No usar una conexión de una instalación en uso.
