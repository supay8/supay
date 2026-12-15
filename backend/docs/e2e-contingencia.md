# Contingencia automática

Objetivo: **pase lo que pase con el SIN, el cajero sigue facturando** sin
esperar y sin usar el panel. Cuando el SIN vuelve, el worker regulariza solo.

## Cómo decide una venta

1. **Contingencia abierta en el punto de venta** → offline directo (CUFD del evento).
2. **Detector de caídas (`SiatHealth`, por empresa) abierto** → offline directo con
   el CUIS/CUFD locales vigentes, sin tocar el SIN. Se abre cuando:
   - una llamada al SIN falla por red, timeout o código de indisponibilidad;
   - una emisión **en curso** supera `SIAT_SLOW_THRESHOLD` (las demás cajas no hacen fila).
   Se cierra con una respuesta del SIN, al vencer `SIAT_OUTAGE_COOLDOWN`, o cuando
   el worker regulariza con éxito (que también olvida las fallas de preparación).
3. **Preparación** (CUIS, CUFD, catálogos), acotada a `SIAT_EMISSION_TIMEOUT`.
   Si el SIN falla aquí → offline con credenciales locales, y se aceptan
   catálogos locales con más de 24h (en caída es mejor que no vender).
4. **Recepción en línea**, acotada a `SIAT_EMISSION_TIMEOUT`:
   - la conexión **ni se estableció** (DNS, conexión rechazada) → la petición nunca
     salió: el intento se archiva (`SIAT_UNREACHABLE`) y la venta sale `OFFLINE`
     al instante con su **CUF definitivo**;
   - salió y no hubo respuesta (timeout, corte) → `SENDING` con PDF; el worker
     verifica el CUF (tras 2 min) y, si el SIN no la registró (924), la firma offline;
   - el SIN responde "no disponible" → offline.

Nunca abre contingencia: un rechazo fiscal real, credenciales inválidas, o la
falta de un CUIS/CUFD vigente localmente (en ese caso la venta no puede emitirse
legalmente; la renovación anticipada del mantenimiento lo previene).

| Variable | Default | |
|---|---|---|
| `SIAT_EMISSION_TIMEOUT` | 6s | espera máxima de una venta al SIN |
| `SIAT_SLOW_THRESHOLD` | 3s | emisión en curso que degrada a las demás |
| `SIAT_OUTAGE_COOLDOWN` | 60s | tiempo en contingencia tras una falla |
| `SIAT_TIMEOUT` | 45s | resto de llamadas (sincronización, paquetes) |

## E2E

`internal/app/contingency_e2e_test.go`: router HTTP de producción, PostgreSQL,
firma PKCS12, storage y transporte SOAP real del SDK. Solo el SIN está simulado,
y puede estar arriba, **inalcanzable** (listener cerrado: conexión rechazada),
**lento** (acepta y no responde) o **cortando conexiones**. Tres cajas, 12 pasos:

| Paso | SIN | Se exige |
|---|---|---|
| 1 | arriba | A online `ACCEPTED` |
| 2 | inalcanzable | A `OFFLINE` ≤ 1,5s con CUF definitivo; intento archivado |
| 3 | inalcanzable | B `OFFLINE` ≤ 1,5s sin intentar el SIN |
| 4 | vuelve | worker regulariza A y B; A vuelve online |
| 5 | inalcanzable | C con catálogos vencidos: `OFFLINE` ≤ 1,5s (no falla la preparación) |
| 6 | vuelve | C regularizada; vuelve online renovando catálogos |
| 7 | lento | A ≤ timeout+2s con PDF (`SENDING`); **B mientras A espera** `OFFLINE` ≤ 1,5s; C también |
| 8 | corta conexiones | A, B, C `OFFLINE` ≤ 1,5s |
| 9 | caído | worker falla sin registrar ni enviar nada |
| 10 | vuelve | worker espera la venta incierta, la concilia (924 → offline) y regulariza todo |
| 11 | — | 6 eventos, 1 registro cada uno (motivo 2, `cufdEvento` = CUFD del evento); 9 facturas offline, cada CUF en un solo paquete, ninguna duplicada online; todas `ACCEPTED` |
| 12 | arriba | A, B y C vuelven a vender online |

```bash
scripts/e2e-contingency.sh        # SIAT_EMISSION_TIMEOUT=6s (producción)
scripts/e2e-contingency.sh 3s     # otro presupuesto
```

Sin `CONTINGENCY_E2E_DATABASE_URL` el test se omite. Los ticks del worker (cada
30s en producción) se disparan a mano, y la espera de 2 min de la venta incierta
se simula retrocediendo `updated_at` (con `session_replication_role = replica`
para saltar `trg_set_updated_at`).

### Resultado medido

15 ventas, 9 en contingencia, 0 errores al cajero, 0 acciones en el panel.

| | latencia |
|---|---|
| venta online | ~0,2s |
| SIN inalcanzable / cortando / ya detectado | ~0,15–0,2s |
| **peor caso**: 1ª venta con SIN lento, sin caída previa detectada | ~6,2s (= `SIAT_EMISSION_TIMEOUT`) |

Antes de estos cambios, ese peor caso era 45s, las ventas concurrentes hacían fila
detrás, y una caída durante la preparación fiscal devolvía error al cajero.
