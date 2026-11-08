# Sandbox y espacios de trabajo

Supay es un servicio cloud de autoservicio. Las decisiones de un cliente se
configuran en el panel/API y se persisten por espacio. Las variables de entorno
se reservan para infraestructura y secretos del despliegue.

## Cuenta, espacios y claves

Una cuenta puede tener un sandbox y un espacio conectado con SIAT simultáneamente.
Cada espacio tiene un `tenant_id` propio y un modo inmutable (`tenants.sandbox`).
`workspaceAccountId` agrupa ambos; no concede acceso por sí mismo. La membresía
vigente de la cuenta autoriza al usuario, tanto con JWT local como con Better Auth.

Los datos quedan separados mediante el límite de tenant existente: facturas,
clientes, numeración, CUIS/CUFD, catálogos, certificados, eventos, lotes, archivos,
preferencias, consumo y claves. No se copian datos fiscales al abrir otro espacio.

- Las claves `sup_test_…` operan exclusivamente en su sandbox.
- Las claves `sup_live_…` operan exclusivamente en su espacio SIAT.
- El prefijo se genera desde el modo persistido; nunca desde el nombre del tenant.
- El selector del panel cambia el espacio consultado, limpia cachés y reinicia los
  formularios. No modifica las claves ni las integraciones que ya están operando.
- `PILOTO` y `PRODUCCION` son ambientes del SIAT, independientes del simulador.
- Las claves de integración no pueden crear ni enumerar otros espacios. Esa
  gestión requiere una sesión humana autorizada.

## Empezar sin NIT

En el panel, «Empezar en sandbox» está seleccionado al crear una empresa. Basta
el nombre. La API equivalente, con la sesión del usuario, es:

```http
POST /v1/auth/companies
Authorization: Bearer <sesión>
Content-Type: application/json

{"businessName":"Mi integración","sandbox":true}
```

Se asignan identidad numérica, municipio, dirección y actividad de prueba.
No se requiere NIT real, token delegado ni certificado digital. El panel Sandbox
prepara una sucursal/POS, sincroniza catálogos y obtiene CUIS/CUFD simulados usando
las mismas rutas de preparación del servicio real. Después permite crear una
clave de prueba y copiar un ejemplo de emisión con el POS correspondiente.

El registro `/auth/companies` corresponde al proveedor de identidad local.
Cloud utiliza el aprovisionamiento autenticado existente
`POST /v1/internal/companies` con `authOrganizationId` y `sandbox: true`.
Los reintentos de aprovisionamiento sandbox reutilizan el espacio y nunca
vuelven a revelar una clave secreta.

## Entrar y salir desde el panel

El selector Sandbox/Real abre el espacio correspondiente. Para crear el espacio
SIAT desde una sesión del panel:

```http
POST /v1/companies/{espacioActual}/workspaces
Authorization: Bearer <sesión>
X-Company-ID: <espacioActual>
Content-Type: application/json

{"sandbox":false,"nit":"<NIT real>"}
```

Para abrir/crear el sandbox desde un espacio SIAT, enviar `{"sandbox":true}`.
`GET /v1/companies/{espacioActual}/workspaces` lista los espacios autorizados de
esa cuenta. Crear el mismo modo es idempotente incluso entre réplicas.
Cambiar `sandbox` mediante PATCH devuelve conflicto: el historial conserva su
modo. Los datos fiscales y credenciales del nuevo espacio SIAT se completan por
separado en la configuración existente antes de emitir contra SIAT.

## Simulación

La aplicación comparte validaciones, builders por sector, cálculo de CUF y
compresión/hash con la implementación SIAT. La firma sandbox está explícitamente
marcada como simulada. El PDF muestra «SIN VALIDEZ FISCAL» y no ofrece QR del SIN.
Los catálogos son fixtures representativos, no una copia normativa actualizada.
Los correos de facturas sandbox no se entregan a destinatarios reales.

El panel permite guardar `sandboxScenario` mediante PATCH de su propio espacio:

- `accepted`: emisión validada (908).
- `rejected`: rechazo simulado (902), conservando el error público y el historial.
- `unavailable`: error de disponibilidad para probar el flujo de contingencia.

Los estados externos simulados se persisten en `sandbox_records`, separados por
espacio, y sobreviven a nuevas instancias del servicio. Consulta, anulación y
reversión verifican el ciclo de vida; un documento desconocido o una transición
inválida no se acepta. Los lotes devuelven recepción pendiente (901) y se validan
por su código de recepción, conservando cantidad y CUF.

El sandbox permite validar la integración. La aceptación fiscal y homologación
requieren pruebas contra el SIAT con las credenciales correspondientes.

## Despliegue y verificación

Aplicar migraciones `000026_workspaces` y `000027_sandbox_state` antes de desplegar
el backend. Los tenants existentes conservan sus datos y su conexión SIAT.
No existe una bandera global `SIAT_SANDBOX`.

Pruebas relevantes:

- `TestSandboxWorkspaceEndToEnd`: registro sin NIT, espacios, claves, emisión,
  XML/PDF, rechazo, anulación/reversión y accesos cruzados mediante el router real.
- `TestWorkspacesAreImmutableAndConcurrentCreationIsIdempotent`: concurrencia,
  membresías y protección de modo en PostgreSQL.
- `TestCloudMembershipIncludesWorkspacesWithoutGrantingLocalIdentity`:
  autorización Better Auth, revocación y separación de proveedores de identidad.
- `TestSandboxLifecycleAndScenarios`: estado entre réplicas y escenarios.

Las pruebas de integración utilizan una base PostgreSQL desechable. No utilizar
una base de clientes en `TEST_DATABASE_URL` o `SANDBOX_E2E_DATABASE_URL`.
