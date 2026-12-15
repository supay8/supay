# @supay/dashboard

Núcleo del dashboard de Supay.

## Alcance de la beta

La beta soporta únicamente el host **self-hosted**, creado con
`createSelfHostedHost({ baseUrl })`. Este host acepta `X-API-Key` para
integraciones o una sesión `Bearer` junto con `X-Company-ID`, y realiza las
descargas PDF/XML mediante `fetch` autenticado.

El modo `cloud` no forma parte de la beta: requiere un `BetterAuthHost` con
organización activa y renovación del JWT, que vive en supay-cloud. El núcleo ya
expone los puntos de extensión descritos en "Extender desde supay-cloud".

El flujo canónico de emisión es `POST /v1/invoices/preview` seguido de
`POST /v1/invoices/emit`. Cada llamada inicia una nueva factura. El payload debe incluir el
snapshot completo del receptor y de los datos fiscales de cada ítem; consulte
`backend/docs/sdk-facturacion-una-factura.md`.

## Extender desde supay-cloud

```tsx
import { SupayDashboard } from "@supay/dashboard"
import { Button, PageHeader } from "@supay/dashboard/ui"
import "@supay/dashboard/styles.css"

<SupayDashboard
  mode="cloud"
  host={betterAuthHost}
  basename="/app"
  config={{ mode: "cloud", loginPath: "/login", branding: { title: "Supay Cloud", logo: <Logo /> } }}
  capabilities={{ billing: { plan: "pro" } }}
  pages={{ login: CloudLogin, signup: CloudSignup }}   // reemplaza login/signup
  routes={[
    { path: "/billing", element: <Billing /> },                         // company (AppShell + empresa)
    { path: "/company/plan", element: <Plan />, scope: "settings" },    // sidebar de configuración
    { path: "/account/billing", element: <AccountBilling />, scope: "account" },
    { path: "/checkout/return", element: <Return />, scope: "public" }, // sin auth ni shell
  ]}
  navSections={(d) => [...d, billingSection]}          // menú de empresa
  accountNavSections={[accountBillingSection]}         // menú de cuenta
  settingsNavSections={[planSection]}                  // menú de configuración
  slots={{ headerActions: <UpgradeButton />, sidebarFooter: <UsageMeter /> }}
/>
```

- `routes[].scope`: `company` (por defecto), `settings`, `account` o `public`.
- `navSections`, `accountNavSections`, `settingsNavSections` aceptan un array
  (se agrega al final) o una función `(defaults) => sections` para reordenar o
  quitar ítems. Si agregas un ítem de configuración, usa rutas `/company/...`.
- `useCapability("billing")` y `useDashboardMode()` permiten ocultar UI premium
  dentro de páginas del núcleo o de Cloud.
- `@supay/dashboard/ui` exporta los componentes base, `PageHeader`,
  `QueryErrorState`, `FormSection`, `cn` y hooks de tema, para no duplicarlos.
- El consumidor debe importar `styles.css`, las fuentes Geist y, con Tailwind 4,
  declarar `@source` hacia `node_modules/@supay/dashboard/dist`.
