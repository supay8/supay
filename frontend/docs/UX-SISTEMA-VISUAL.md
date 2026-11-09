# Sistema visual y experiencia de Supay

Supay es un panel de infraestructura fiscal. El ERP/POS emite por API; el panel permite supervisar, diagnosticar y configurar. No se ofrece venta ni creación manual de facturas.

## Base compartida

La fuente de estilos es `packages/dashboard/src/styles.css`. La aplicación importa esa hoja y declara sus fuentes Tailwind, sin duplicar tokens. Geist se usa para lectura; Geist Mono para identificadores y datos técnicos.

- Rojo de marca: acción primaria, foco y selección; superficies neutras para el trabajo diario.
- Éxito, advertencia, información y rechazo usan tokens semánticos en ambos temas. Los estados siempre llevan texto, además de color.
- El diseño sigue una composición compacta: cabecera de 60 px en escritorio, navegación lateral de 216 px, títulos de 22 px y bordes discretos. Botones, formularios, tablas, alertas y cabeceras comparten componentes. Las nuevas pantallas deben usar `PageHeader` y `FormSection`.
- Las descripciones orientan la siguiente acción. Los errores extensos y los identificadores técnicos se despliegan bajo demanda y se conservan íntegros.
- Respetar movimiento reducido, foco visible, teclado, etiquetas y contraste de texto normal de al menos 4.5:1.

## Navegación: cuenta personal y empresa

Son dos niveles separados, con rutas y navegación propias:

1. **Cuenta personal**: el inicio `/` lleva a `/companies`. Muestra Empresas, Perfil, Actividad, Notificaciones, Seguridad y Configuración personal. No requiere tener una empresa, no muestra controles Sandbox/Real ni consulta facturas o alertas fiscales.
2. **Empresa**: se entra al abrir una fila de Empresas. Su panel reúne actividad, API, API keys, facturas, clientes, contingencias y configuración fiscal de esa empresa. El nombre de empresa y entorno están visibles; «Mi cuenta» permite volver al nivel personal. El único menú de usuario está al inicio de la cabecera, junto al contexto de cuenta y empresa; no se repite al extremo derecho.

Sandbox y Real son entornos de una empresa y se agrupan en una sola fila de la cuenta. Elegir una empresa establece el tenant antes de navegar a su panel. Los enlaces existentes de empresa se conservan y usan la selección autorizada de la sesión.

Perfil, Seguridad y Apariencia son pantallas independientes de la cuenta. La actividad personal muestra las fechas disponibles del perfil, sin inventar un historial de accesos. Las notificaciones personales muestran que su servicio aún no está disponible; las alertas fiscales permanecen exclusivamente en la empresa.

Actividad de empresa usa `/dashboard` como ruta única y reúne resumen fiscal, métricas API, solicitudes y recursos SDK. `/api` redirige a esa ruta conservando parámetros y fragmentos de enlaces antiguos. Solo aparece Actividad en la barra lateral. No se repite el resumen de consumo de API; el consumo depende del período seleccionado y los estados fiscales representan la situación actual.

Se usa una sola barra lateral en cada nivel. La configuración de empresa se despliega dentro de su barra, manteniendo accesibles su actividad y API keys. En móvil se usa el mismo menú en un panel superpuesto que se cierra al elegir una ruta. Buscar con Ctrl/Cmd K dentro de una empresa incluye sus rutas y las extensiones del host.

El indicador fiscal distingue **SIAT simulado**, **SIAT Piloto** y **SIAT Producción**. Real no equivale a producción: el espacio real puede conectarse a Piloto.

## Datos y estados

- No inferir conectividad ni vigencia de un CUFD a partir de un CUIS almacenado.
- No presentar respuestas HTTP, guardado local ni recepción de paquete como aceptación fiscal.
- Un fallo al consultar datos no se representa como cero ni como operación saludable.
- Mantener filtros y paginación en la URL. Abrir y cerrar un detalle debe conservarlos.
- En móvil, las facturas se presentan como tarjetas con monto, cliente, fecha y estado; en escritorio, como tabla paginada.
- Las consultas siguen acotadas al tenant y a una página; no descargar todo el historial para construir métricas o listados.

## Verificación

Pruebas de comportamiento en `frontend/tests/dashboard-ux.test.mjs`, tipos y lint en el paquete compartido y compilación de ambos proyectos. Revisar visualmente escritorio y móvil, ambos temas, menú móvil, detalle de facturas, configuración, búsqueda y contexto fiscal.
