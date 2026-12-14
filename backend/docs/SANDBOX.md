# Sandbox y espacios de trabajo

Supay es un servicio cloud de autoservicio. Las decisiones de un cliente se
configuran en el panel/API y se persisten por espacio. Las variables de entorno
se reservan para infraestructura y secretos del despliegue.

## Sandbox personal, empresas y claves

Cada identidad autenticada tiene un único sandbox personal, independiente de sus
empresas. La identidad incluye el proveedor (`jwt` o `better_auth`) y el ID del
usuario; dos personas de una organización no comparten sandbox. Cada sandbox y
cada empresa conservan su propio `tenant_id` y el modo inmutable
(`tenants.sandbox`). La relación `personal_sandboxes` autoriza al dueño sin
conceder acceso a sus empresas ni a las de otros miembros.

Los datos quedan separados mediante el límite de tenant existente: facturas,
clientes, numeración, CUIS/CUFD, catálogos, certificados, eventos, lotes, archivos,
preferencias, consumo y claves. No se copian datos fiscales al abrir el sandbox.

- Las claves `sup_test_…` operan exclusivamente en su sandbox.
- Las claves `sup_live_…` operan exclusivamente en la empresa seleccionada.
- El prefijo se genera desde el modo persistido; nunca desde el nombre del tenant.
- El panel ofrece el sandbox personal como destino independiente de la lista de
  empresas. Las empresas ya no tienen un selector Sandbox/Real.
- `PILOTO` y `PRODUCCION` son ambientes del SIAT, independientes del simulador.
- Las claves de integración no pueden crear ni enumerar otros espacios. Esa
  gestión requiere una sesión humana autorizada.

## Abrir el sandbox personal

En el panel, «Abrir Sandbox» crea o recupera el sandbox personal autenticado. La
operación es idempotente y no requiere NIT, nombre de empresa ni certificado:

```http
POST /v1/auth/sandbox
Authorization: Bearer <sesión>
```

Se asigna una identidad numérica de prueba. El panel Sandbox prepara una
sucursal/POS, sincroniza catálogos y obtiene CUIS/CUFD simulados usando las
mismas rutas de preparación del servicio real. Después permite crear una clave
de prueba y copiar un ejemplo de emisión con el POS correspondiente.

La cinta «Sandbox personal» se muestra sobre el encabezado mientras ese tenant
está seleccionado. Cambiar a una empresa desde el selector del encabezado oculta
la cinta y mantiene separados ambos historiales.

## Empresas

Las empresas se crean para operar con SIAT y requieren NIT. La API de creación
de empresas autenticada no acepta `sandbox: true`; los sandboxes personales se
abren mediante `POST /auth/sandbox`. La API histórica de workspaces tampoco
permite crear un sandbox asociado a una empresa.

Los sandboxes creados anteriormente por empresa se conservan sin cambios en la
base de datos, pero dejan de estar autorizados como espacios heredados y no se
muestran en el panel. El sandbox personal nuevo no importa ni fusiona esos
historiales.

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

Aplicar migraciones `000026_workspaces`, `000027_sandbox_state` y
`000028_personal_sandboxes` antes de desplegar el backend. Los tenants existentes
conservan sus datos y conexión SIAT. Los sandboxes previos por empresa se
conservan, pero solo el sandbox personal queda autorizado como sandbox en el
panel. No existe una bandera global `SIAT_SANDBOX`.

Pruebas relevantes:

- `TestSandboxWorkspaceEndToEnd`: sandbox personal sin NIT, empresa real, claves, emisión,
  XML/PDF, rechazo, anulación/reversión y accesos cruzados mediante el router real.
- `TestLegacySandboxWorkspaceIsHiddenAndCannotCreatePerCompanySandbox` y
  `TestPersonalSandboxIsUniquePerUserAndIsolated` y
  `TestCloudMembershipIncludesPersonalSandboxWithoutGrantingLocalIdentity`:
  aislamiento, idempotencia, membresías y protección de modo en PostgreSQL.
- `TestCloudMembershipIncludesWorkspacesWithoutGrantingLocalIdentity`:
  autorización Better Auth, revocación y separación de proveedores de identidad.
- `TestSandboxLifecycleAndScenarios`: estado entre réplicas y escenarios.

Las pruebas de integración utilizan una base PostgreSQL desechable. No utilizar
una base de clientes en `TEST_DATABASE_URL` o `SANDBOX_E2E_DATABASE_URL`.
