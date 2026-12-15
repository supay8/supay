import assert from "node:assert/strict"
import { after, afterEach, before, test } from "node:test"
import { JSDOM } from "jsdom"
import { createServer } from "vite"

let server, dom, React, createRoot, createMemoryRouter, RouterProvider
let QueryClient, QueryClientProvider, DashboardHostProvider, AuthProvider
let DashboardExtensionsProvider,
  NavigationSearch,
  InvoicesPage,
  DashboardHomePage,
  SetupPage,
  NAV_SECTIONS,
  ACCOUNT_NAV_SECTIONS
let CompanyPage,
  CompanyPreferencesPage,
  SettingsLayout,
  Routes,
  Route,
  SETTINGS_SECTIONS,
  isNavItemActive,
  findActiveNav
let DashboardRoutes, AppShell, ThemeProvider, TooltipProvider
let useAuth
let usageBuckets
let SiatTools, SiatConnectionPage
let LotesPage, ContingenciaPage
let APIPage, SandboxPage, OrganizationSwitcher, CompanyScopeSync
let root, client, router, container

before(async () => {
  dom = new JSDOM("<!doctype html><html><body></body></html>", {
    url: "http://localhost",
    pretendToBeVisual: true,
  })
  for (const name of [
    "window",
    "document",
    "HTMLElement",
    "Element",
    "Node",
    "DocumentFragment",
    "MutationObserver",
    "CustomEvent",
    "Event",
    "KeyboardEvent",
    "MouseEvent",
    "HTMLInputElement",
    "HTMLButtonElement",
    "FormData",
    "localStorage",
    "getComputedStyle",
    "requestAnimationFrame",
    "cancelAnimationFrame",
  ]) {
    globalThis[name] =
      typeof dom.window[name] === "function" &&
      [
        "getComputedStyle",
        "requestAnimationFrame",
        "cancelAnimationFrame",
      ].includes(name)
        ? dom.window[name].bind(dom.window)
        : dom.window[name]
  }
  Object.defineProperty(globalThis, "navigator", {
    configurable: true,
    value: dom.window.navigator,
  })
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  window.matchMedia = () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  })
  globalThis.ResizeObserver = window.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
  }
  // JSDOM does not perform layout; give chart containers a deterministic size.
  const bounds = window.HTMLElement.prototype.getBoundingClientRect
  window.HTMLElement.prototype.getBoundingClientRect = function () {
    if (this.classList.contains("recharts-responsive-container") || this.classList.contains("recharts-wrapper"))
      return new window.DOMRect(0, 0, 800, 320)
    return bounds.call(this)
  }
  globalThis.PointerEvent = window.PointerEvent = window.MouseEvent
  window.HTMLElement.prototype.scrollIntoView = function () {}
  window.HTMLElement.prototype.getAnimations = () => []
  window.HTMLElement.prototype.hasPointerCapture = () => false
  window.HTMLElement.prototype.setPointerCapture = function () {}
  window.HTMLElement.prototype.releasePointerCapture = function () {}
  React = await import("react")
  ;({ createRoot } = await import("react-dom/client"))
  ;({ createMemoryRouter, RouterProvider, Routes, Route } =
    await import("react-router-dom"))
  ;({ QueryClient, QueryClientProvider } =
    await import("@tanstack/react-query"))
  server = await createServer({
    configFile: new URL("../vite.config.ts", import.meta.url).pathname,
    server: { middlewareMode: true },
    appType: "custom",
  })
  const load = (path) =>
    server.ssrLoadModule(
      new URL(`../../packages/dashboard/src/${path}`, import.meta.url).pathname
    )
  ;({ DashboardHostProvider } = await load("host-context.tsx"))
  ;({ AuthProvider, useAuth } = await load("auth-context.tsx"))
  ;({ DashboardExtensionsProvider } = await load("dashboard-context.tsx"))
  ;({ NavigationSearch } = await load(
    "components/layout/navigation-search.tsx"
  ))
  ;({ InvoicesPage } = await load("pages/invoices-page.tsx"))
  ;({ DashboardHomePage } = await load("pages/dashboard-home-page.tsx"))
  ;({ SetupPage } = await load("pages/setup-page.tsx"))
  ;({ SiatTools } = await load("components/siat-tools.tsx"))
  ;({ SiatConnectionPage } = await load("pages/siat-page.tsx"))
  ;({ LotesPage } = await load("pages/operation-pages.tsx"))
  ;({ ContingenciaPage } = await load("pages/contingencia-page.tsx"))
  ;({ APIPage } = await load("pages/api-page.tsx"))
  ;({ usageBuckets } = await load("lib/api-usage.ts"))
  ;({ SandboxPage } = await load("pages/sandbox-page.tsx"))
  ;({ OrganizationSwitcher } = await load("components/layout/organization-switcher.tsx"))
  ;({ CompanyScopeSync } = await load("components/company-scope-sync.tsx"))
  ;({ NAV_SECTIONS, ACCOUNT_NAV_SECTIONS, SETTINGS_SECTIONS, isNavItemActive, findActiveNav } =
    await load("lib/nav-config.ts"))
  ;({ CompanyPage } = await load("pages/company-page.tsx"))
  ;({ CompanyPreferencesPage } = await load(
    "pages/company-preferences-page.tsx"
  ))
  ;({ SettingsLayout } = await load("components/layout/settings-layout.tsx"))
  ;({ AppShell } = await load("components/layout/app-shell.tsx"))
  ;({ DashboardRoutes } = await load("routing.tsx"))
  ;({ ThemeProvider } = await load("components/theme-provider.tsx"))
  ;({ TooltipProvider } = await load("components/ui/tooltip.tsx"))
})

afterEach(async () => {
  if (root)
    await React.act(async () => {
      root.unmount()
    })
  client?.clear()
  router?.dispose()
  container?.remove()
  root = null
  localStorage.clear()
  Object.defineProperty(window, "innerWidth", {
    configurable: true,
    value: 1024,
  })
})
after(async () => {
  await server?.close()
  dom?.window.close()
})

const company = {
  id: "company-1",
  business_name: "Empresa de prueba",
  nit: "1234567",
  ambiente: "PILOTO",
}
const pos = {
  id: "pos-1",
  company_id: company.id,
  branch_id: "branch-1",
  description: "Caja 1",
  codigo_sucursal: 0,
  codigo_punto_venta: 1,
  cuis: "test-cuis",
}
const invoice = {
  id: "invoice-1",
  company_id: company.id,
  invoice_number: 42,
  total: 250,
  subtotal: 250,
  discount: 0,
  issue_date: "2026-10-16T12:00:00Z",
  status: "REJECTED",
  customer: {
    id: "customer-1",
    name: "Cliente de prueba",
    document_type: "NIT",
    document_number: "12345",
  },
  point_of_sale: pos,
  items: [],
}

function makeHost(overrides = {}) {
  return {
    getCurrentUser: async () => ({
      id: "user-1",
      name: "Usuario",
      email: "user@example.test",
    }),
    listMyCompanies: async () => [{ company, role: "owner" }],
    setActiveCompanyId() {},
    logout() {},
    listPointsOfSale: async () => ({ items: [pos], total: 1 }),
    listInvoices: async () => ({ items: [invoice], total: 60 }),
    getInvoice: async () => invoice,
    listSectores: async () => [],
    listApiKeys: async () => [],
    getActiveCertificate: async () => null,
    ...overrides,
  }
}

async function settle() {
  await React.act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 35))
  })
}
function CompanyReady({ children }) {
  const { isLoading, activeCompany } = useAuth()
  return isLoading || !activeCompany ? null : children
}
async function mount(
  Component,
  host = makeHost(),
  url = "/invoices",
  navSections = NAV_SECTIONS,
  needsCompany = true
) {
  client = new QueryClient({
    defaultOptions: {
      queries: { retry: false, gcTime: 0 },
      mutations: { retry: false, gcTime: 0 },
    },
  })
  router = createMemoryRouter(
    [{ path: "*", element: React.createElement(Component) }],
    { initialEntries: [url] }
  )
  container = document.createElement("div")
  document.body.append(container)
  root = createRoot(container)
  await React.act(async () => {
    root.render(
      React.createElement(
        DashboardHostProvider,
        { host },
        React.createElement(
          AuthProvider,
          null,
          React.createElement(
            QueryClientProvider,
            { client },
            React.createElement(
              DashboardExtensionsProvider,
              { value: { navSections, accountNavSections: ACCOUNT_NAV_SECTIONS, config: {} } },
              React.createElement(
                needsCompany ? CompanyReady : React.Fragment,
                null,
                React.createElement(RouterProvider, { router })
              )
            )
          )
        )
      )
    )
  })
  await settle()
  await settle()
}
async function click(element) {
  assert.ok(element, "expected control to exist")
  await React.act(async () => {
    element.click()
  })
  await settle()
}
function button(text) {
  return [...document.querySelectorAll("button")].find(
    (item) => item.textContent.trim() === text
  )
}
async function type(element, value) {
  await React.act(async () => {
    Object.getOwnPropertyDescriptor(
      window.HTMLInputElement.prototype,
      "value"
    ).set.call(element, value)
    element.dispatchEvent(new window.Event("input", { bubbles: true }))
  })
}

test("quick views, pagination and detail survive navigation and reload state", async () => {
  const requests = []
  await mount(
    InvoicesPage,
    makeHost({
      listInvoices: async (params) => {
        requests.push(params)
        return { items: [invoice], total: 60 }
      },
    }),
    "/invoices?status=REJECTED&page=2&q=Cliente&pos=pos-1"
  )
  assert.equal(requests.at(-1).offset, 20)
  assert.equal(requests.at(-1).q, "Cliente")
  assert.deepEqual(requests.at(-1).status, ["REJECTED"])
  await click(
    document.querySelector('[aria-label="Ver factura 42 de Cliente de prueba"]')
  )
  assert.equal(
    new URLSearchParams(router.state.location.search).get("invoice"),
    invoice.id
  )
  assert.equal(
    new URLSearchParams(router.state.location.search).get("page"),
    "2"
  )
  assert.ok(document.querySelector('[role="dialog"]'))
  await React.act(async () => {
    await router.navigate(-1)
  })
  await settle()
  assert.equal(
    new URLSearchParams(router.state.location.search).has("invoice"),
    false
  )
  assert.equal(
    document.querySelector(
      '[aria-label="Buscar facturas por número, NIT o CUF"]'
    ).value,
    "Cliente"
  )
  await click(button("En proceso"))
  assert.deepEqual(requests.at(-1).status, ["PENDING", "SENDING"])
  assert.equal(requests.at(-1).offset, 0)
  await click(document.querySelector('[aria-label="Página siguiente"]'))
  assert.equal(
    new URLSearchParams(router.state.location.search).get("page"),
    "2"
  )
})

test("search debounce preserves focus and Back does not reapply a stale draft", async () => {
  await mount(InvoicesPage, makeHost(), "/invoices?q=original")
  const input = document.querySelector(
    '[aria-label="Buscar facturas por número, NIT o CUF"]'
  )
  input.focus()
  await type(input, "nueva búsqueda")
  await React.act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 350))
  })
  assert.equal(
    new URLSearchParams(router.state.location.search).get("q"),
    "nueva búsqueda"
  )
  assert.equal(document.activeElement, input)
  await React.act(async () => {
    await router.navigate("/invoices?q=otra")
  })
  await settle()
  assert.equal(input.value, "otra")
  await React.act(async () => {
    await router.navigate(-1)
  })
  await React.act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 350))
  })
  assert.equal(input.value, "nueva búsqueda")
  assert.equal(
    new URLSearchParams(router.state.location.search).get("q"),
    "nueva búsqueda"
  )
})

test("global command menu opens with keyboard and supports host navigation", async () => {
  await mount(NavigationSearch, makeHost(), "/dashboard", [
    ...NAV_SECTIONS,
    {
      label: "Cloud",
      flat: false,
      items: [
        {
          label: "Uso del servicio",
          to: "/usage",
          icon: NAV_SECTIONS[0].items[0].icon,
        },
      ],
    },
  ])
  await React.act(async () => {
    document.dispatchEvent(
      new window.KeyboardEvent("keydown", {
        key: "k",
        ctrlKey: true,
        bubbles: true,
      })
    )
  })
  await settle()
  const dialog = document.querySelector('[role="dialog"]')
  assert.ok(dialog)
  assert.equal(
    document.getElementById(dialog.getAttribute("aria-labelledby"))
      ?.textContent,
    "Buscar en Supay"
  )
  const item = [...document.querySelectorAll("[cmdk-item]")].find((node) =>
    node.textContent.includes("Uso del servicio")
  )
  await click(item)
  assert.equal(router.state.location.pathname, "/usage")
})

test("home never reports healthy or zero counts when requests fail", async () => {
  await mount(
    DashboardHomePage,
    makeHost({
      listPointsOfSale: async () => {
        throw new Error("Test outage")
      },
      listInvoices: async () => {
        throw new Error("Test outage")
      },
    }),
    "/dashboard"
  )
  const text = container.textContent
  assert.ok(text.includes("No se pudo cargar la información"))
  assert.ok(text.includes("No disponible"))
  assert.ok(!text.includes("Sin rechazos ni contingencias pendientes"))
  assert.ok(!text.includes("Sistema operativo"))
})

test("home explains CUIS scope and accepted invoice sample visibly", async () => {
  await mount(
    DashboardHomePage,
    makeHost({
      listInvoices: async ({ status }) => ({
        items: status.includes("ACCEPTED")
          ? [{ ...invoice, status: "ACCEPTED" }]
          : [],
        total: status.includes("ACCEPTED") ? 30 : 0,
      }),
    }),
    "/dashboard"
  )
  assert.ok(container.textContent.includes("no verifica conexión"))
  assert.ok(
    container.textContent.includes("Suma de la última factura aceptada")
  )
  assert.ok(
    container.textContent.includes("Sin rechazos ni contingencias pendientes")
  )
  const detailLink = document.querySelector('a[href*="invoice=invoice-1"]')
  assert.ok(detailLink)
})

test("setup retry and revisiting saved location reuse existing branch and POS", async () => {
  let branchCreates = 0,
    posCreates = 0,
    posUpdates = 0
  const setupCompany = { ...company, municipio: "La Paz" }
  await mount(
    SetupPage,
    makeHost({
      listMyCompanies: async () => [{ company: setupCompany, role: "owner" }],
      // Con certificado activo el paso de credenciales no pide subir otro.
      getActiveCertificate: async () => ({ id: "certificate-1" }),
      // Empresa sin sucursal ni punto de venta: el asistente debe crearlos.
      listPointsOfSale: async () => ({ items: [], total: 0 }),
      updateCompany: async () => setupCompany,
      createBranch: async () => {
        branchCreates++
        return { id: "branch-created" }
      },
      updateBranch: async (id) => ({ id }),
      createPointOfSale: async () => {
        posCreates++
        if (posCreates === 1) throw new Error("Temporary failure")
        return { ...pos, id: "pos-created" }
      },
      updatePointOfSale: async (id) => {
        posUpdates++
        return { ...pos, id }
      },
    }),
    "/setup"
  )
  await click(button("Continuar")) // empresa
  await click(button("Continuar")) // credenciales
  await click(button("Continuar")) // sucursal y punto de venta: el POS falla
  assert.equal(branchCreates, 1)
  assert.equal(posCreates, 1)
  await click(button("Continuar")) // reintento: reutiliza la sucursal creada
  assert.equal(branchCreates, 1)
  assert.equal(posCreates, 2)
  assert.equal(
    document
      .querySelector('[role="progressbar"]')
      .getAttribute("aria-valuenow"),
    "3"
  )
  await click(button("Atrás"))
  await click(button("Continuar")) // revisita: actualiza en vez de crear
  assert.equal(branchCreates, 1)
  assert.equal(posCreates, 2)
  assert.equal(posUpdates, 1)
})

function SettingsHarness() {
  return React.createElement(ThemeProvider, { defaultTheme: "light" }, React.createElement(TooltipProvider, null, React.createElement(
    Routes,
    null,
    React.createElement(
      Route,
      { element: React.createElement(AppShell) },
      React.createElement(Route, { element: React.createElement(SettingsLayout) },
      React.createElement(Route, {
        path: "/company",
        element: React.createElement(CompanyPage),
      }),
      React.createElement(Route, {
        path: "/company/fiscal",
        element: React.createElement(CompanyPreferencesPage, {
          section: "siat",
        }),
      }),
      React.createElement(Route, {
        path: "/company/integration",
        element: React.createElement(CompanyPreferencesPage, {
          section: "integration",
        }),
      }))
    )
  )))
}

test("sidebar contains daily tasks and one settings entry; settings deep links stay discoverable", async () => {
  const links = NAV_SECTIONS.flatMap((section) => section.items)
  assert.equal(links.length, 8)
  assert.ok(links.some(item => item.to === "/sandbox"))
  assert.equal(links.some(item => item.to === "/api"), false)
  assert.equal(links.filter((item) => item.to === "/company").length, 1)
  assert.equal(links.filter((item) => item.to === "/company/api-keys").length, 1)
  for (const destination of SETTINGS_SECTIONS.flatMap(
    (section) => section.items
  )) {
    assert.equal(isNavItemActive(destination.to, "/company"), true)
    assert.equal(findActiveNav(destination.to).parent, "Configuración")
    assert.equal(findActiveNav(destination.to).child, destination.label)
  }
  assert.equal(isNavItemActive("/invoices", "/company"), false)
  assert.equal(isNavItemActive("/company-other", "/company"), false)
  await mount(NavigationSearch, makeHost(), "/dashboard")
  await click(
    document.querySelector('[aria-label="Buscar secciones y acciones"]')
  )
  const fiscalItem = [...document.querySelectorAll("[cmdk-item]")].find(
    (item) => item.textContent.trim() === "Parámetros SIAT"
  )
  await click(fiscalItem)
  assert.equal(router.state.location.pathname, "/company/fiscal")
})

test("settings separates identity, fiscal configuration and integration without hidden field overwrites", async () => {
  const saved = []
  await mount(
    SettingsHarness,
    makeHost({
      updateCompany: async (id, payload) => {
        saved.push(payload)
        return company
      },
    }),
    "/company"
  )
  assert.ok(document.getElementById("co-name"))
  assert.equal(document.getElementById("settings-env"), null)
  assert.equal(document.getElementById("settings-webhook"), null)
  assert.equal(
    document.querySelectorAll('[aria-label="Configuración de empresa"] a').length,
    SETTINGS_SECTIONS.flatMap(section => section.items).filter(item => item.to !== "/company/api-keys").length
  )
  await click(
    document.querySelector(
      '[aria-label="Configuración de empresa"] a[href="/company/fiscal"]'
    )
  )
  assert.ok(document.getElementById("settings-env"))
  assert.ok(document.getElementById("settings-token"))
  assert.equal(document.getElementById("co-name"), null)
  assert.equal(document.getElementById("settings-webhook"), null)
  await click(button("Guardar configuración SIAT"))
  assert.equal(saved.length, 1)
  assert.equal(saved[0].ambiente, "PILOTO")
  assert.equal(Object.hasOwn(saved[0], "certificate_webhook_url"), false)
  assert.equal(Object.hasOwn(saved[0], "invoice_email_enabled"), false)
  await click(
    document.querySelector(
      '[aria-label="Configuración de empresa"] a[href="/company/integration"]'
    )
  )
  assert.ok(document.getElementById("settings-webhook"))
  assert.equal(document.getElementById("settings-token"), null)
  assert.equal(document.getElementById("settings-env"), null)
  await click(document.querySelector('input[type="checkbox"]'))
  await click(button("Guardar preferencias"))
  assert.deepEqual(saved[1], {
    certificate_webhook_url: "",
    invoice_email_enabled: true,
  })
  await React.act(async () => {
    await router.navigate(-1)
  })
  await settle()
  assert.ok(document.getElementById("settings-env"))
})

test("moving fiscal settings retains explicit confirmation before production", async () => {
  const saved = []
  await mount(
    SettingsHarness,
    makeHost({
      updateCompany: async (id, payload) => {
        saved.push(payload)
        return company
      },
    }),
    "/company/fiscal"
  )
  await React.act(async () => {
    const select = document.getElementById("settings-env")
    select.value = "PRODUCCION"
    select.dispatchEvent(new window.Event("change", { bubbles: true }))
  })
  assert.equal(button("Guardar configuración SIAT").disabled, true)
  assert.equal(saved.length, 0)
  await click(document.querySelector('input[type="checkbox"]'))
  assert.equal(button("Guardar configuración SIAT").disabled, false)
  await click(button("Guardar configuración SIAT"))
  assert.equal(saved[0].ambiente, "PRODUCCION")
})

function ShellHarness() {
  return React.createElement(
    ThemeProvider,
    { defaultTheme: "light" },
    React.createElement(
      TooltipProvider,
      null,
      React.createElement(
        Routes,
        null,
        React.createElement(
          Route,
          { element: React.createElement(AppShell) },
          React.createElement(Route, {
            path: "*",
            element: React.createElement("p", null, "Contenido de la página"),
          })
        )
      )
    )
  )
}

test("desktop sidebar starts expanded and trigger reopens after collapsing", async () => {
  await mount(ShellHarness, makeHost(), "/dashboard")
  const sidebar = document.querySelector('[data-slot="sidebar"][data-state]')
  assert.ok(sidebar)
  assert.equal(sidebar.getAttribute("data-state"), "expanded")
  const trigger = document.querySelector('[data-sidebar="trigger"]')
  assert.equal(trigger.getAttribute("aria-expanded"), "true")
  assert.ok(document.getElementById(trigger.getAttribute("aria-controls")))
  await click(trigger)
  assert.equal(sidebar.getAttribute("data-state"), "collapsed")
  assert.equal(trigger.getAttribute("aria-label"), "Abrir menú principal")
  assert.equal(trigger.getAttribute("aria-expanded"), "false")
  await click(trigger)
  assert.equal(sidebar.getAttribute("data-state"), "expanded")
  assert.ok(sidebar.querySelector('a[href="/invoices"]'))
})

test("mobile sidebar opens from the header and closes after following a link", async () => {
  Object.defineProperty(window, "innerWidth", {
    configurable: true,
    value: 390,
  })
  await mount(ShellHarness, makeHost(), "/dashboard")
  await click(document.querySelector('[data-sidebar="trigger"]'))
  let sidebar = document.querySelector('[data-mobile="true"]')
  assert.ok(sidebar, "mobile navigation must be rendered when opened")
  assert.equal(sidebar.getAttribute("role"), "dialog")
  await click(sidebar.querySelector('[data-slot="sheet-close"]'))
  await React.act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 250))
  })
  assert.equal(
    document
      .querySelector('[data-sidebar="trigger"]')
      .getAttribute("aria-expanded"),
    "false"
  )
  await click(document.querySelector('[data-sidebar="trigger"]'))
  sidebar = document.querySelector('[data-mobile="true"]')
  assert.ok(sidebar.querySelector('a[href="/invoices"]'))
  await click(sidebar.querySelector('a[href="/invoices"]'))
  assert.equal(router.state.location.pathname, "/invoices")
  await React.act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 250))
  })
  assert.equal(document.querySelector('[data-mobile="true"][data-open]'), null)
})

test("company navigation keeps activity, API keys and settings in the company scope", async () => {
  await mount(ShellHarness, makeHost(), "/company/siat")
  const sidebar = document.querySelector('[data-slot="sidebar-container"]')
  assert.equal(sidebar.querySelector('nav[aria-label="Navegación de empresa"]'), null)
  assert.ok(sidebar.querySelector('a[href="/dashboard"]'))
  assert.equal(sidebar.querySelector('a[href="/company/api-keys"]'), null)
  assert.ok(sidebar.querySelector('nav[aria-label="Configuración de empresa"]'))
  assert.equal(sidebar.querySelector("details"), null, "settings must replace company navigation")
  assert.equal(document.querySelector('nav[aria-label="Navegación de cuenta"]'), null)
  assert.equal(document.querySelector('nav[aria-label="Navegación global"]'), null)
  const header = document.querySelector("header")
  await click(header.querySelector('[aria-label="Menú de usuario"]'))
  await click([...document.querySelectorAll('[role="menuitem"]')].find(item => item.textContent.includes("Feedback")))
  const dialog = document.querySelector('[role="dialog"]')
  assert.equal(document.getElementById(dialog.getAttribute("aria-labelledby"))?.textContent, "Enviar feedback")
})

test("mobile header keeps workspace controls and opens settings through its single sidebar", async () => {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 })
  await mount(ShellHarness, makeHost(), "/company/api-keys")
  const header = document.querySelector("header")
  assert.ok(header.querySelector('[aria-label^="Cambiar empresa"]'))
  assert.ok(header.querySelector('[aria-label="Menú de usuario"]'))
  await click(header.querySelector('[data-sidebar="trigger"]'))
  const sidebar = document.querySelector('[data-mobile="true"]')
  assert.ok(sidebar.querySelector('a[href="/company/api-keys"]'))
  assert.equal(sidebar.querySelector('a[aria-current="page"]').getAttribute("href"), "/company/api-keys")
  assert.equal(sidebar.querySelectorAll('a[aria-current="page"]').length, 1)
  await click(sidebar.querySelector('a[href="/company"]'))
  assert.equal(router.state.location.pathname, "/company")
  assert.equal(header.querySelector('[data-sidebar="trigger"]').getAttribute("aria-expanded"), "false")
})

test("event form shows and submits historical CUFD with Bolivia dates and resets on POS change", async () => {
  const sent = []
  const historical = { id: "old", cufd: "CUFD-OFFLINE", valid_from: "2026-10-18T08:00:00Z", valid_to: "2026-10-19T08:00:00Z", active: false }
  const current = { ...historical, id: "new", cufd: "CUFD-CURRENT", active: true }
  await mount(() => React.createElement(SiatTools, { kind: "event" }), makeHost({
    listPointsOfSale: async () => ({ items: [pos, { ...pos, id: "pos-2" }], total: 2 }),
    getEventContext: async id => id === "pos-1" ? {
      current_cufd: current, event_cufd: historical,
      event: { id: "event-1", reason: "FALLA_SERVIDOR_SIN", description: "SIAT inaccesible", start_date: "2026-10-18T14:00:00.123Z", end_date: "2026-10-18T15:00:00.456Z" },
    } : { current_cufd: null, event_cufd: null, event: null },
    registrarEventoSignificativo: async (id, payload) => {
      sent.push({ id, payload })
      throw new Error("El SIAT rechazó el CUFD (914)")
    },
  }))
  await settle()
  assert.ok(document.body.textContent.includes("CUFD-CURRENT"))
  assert.equal(document.querySelector("#event-cufd").value, "CUFD-OFFLINE")
  assert.equal(document.querySelector("#event-start").value, "2026-10-18T10:00:00.123")
  assert.equal(document.querySelector("#event-reason").value, "2")
  await React.act(async () => document.querySelector("form").dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true })))
  await settle()
  assert.equal(sent.length, 1)
  assert.equal(sent[0].payload.cufdEvento, "CUFD-OFFLINE")
  assert.equal(sent[0].payload.fechaHoraInicioEvento, "2026-10-18T10:00:00.123")
  assert.equal(sent[0].payload.fechaHoraFinEvento, "2026-10-18T11:00:00.456")
  assert.ok(document.querySelector('[role="alert"]').textContent.includes("914"))
  await type(document.querySelector("#event-start"), "2026-10-18T10:05")
  await type(document.querySelector("#event-end"), "2026-10-18T11:30")
  await React.act(async () => document.querySelector("form").dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true })))
  await settle()
  assert.equal(sent.length, 2)
  assert.equal(sent[1].payload.fechaHoraInicioEvento, "2026-10-18T10:05:00.000")
  assert.equal(sent[1].payload.fechaHoraFinEvento, "2026-10-18T11:30:00.000")
  await React.act(async () => {
    const select = document.querySelector("#event-pos")
    select.value = "pos-2"
    select.dispatchEvent(new window.Event("change", { bubbles: true }))
  })
  await settle()
  assert.equal(document.querySelector("#event-cufd").value, "")
  assert.equal(document.querySelector("#event-start").value, "")
  assert.equal(button("Registrar evento").disabled, true)
  assert.ok(document.body.textContent.includes("no tiene CUFD vigente"))
})

test("event form rejects a stale end when a newer offline invoice appears, then submits Bolivia time", async () => {
  let loads = 0
  const sent = []
  const historical = { id: "old", cufd: "CUFD-OFFLINE", valid_from: "2026-10-18T00:00:00Z", valid_to: "2026-10-20T00:00:00Z", active: false }
  const first = "2026-10-19T00:37:18.135059Z"
  const last = "2026-10-20T00:38:25.223754Z"
  await mount(() => React.createElement(SiatTools, { kind: "event" }), makeHost({
    getEventContext: async () => {
      loads++
      return {
        current_cufd: { ...historical, id: "new", cufd: "CUFD-CURRENT", active: true },
        event_cufd: historical,
        event: { id: "event-1", reason: "FALLA_SERVIDOR_SIN", description: "SIAT inaccesible", start_date: "2026-10-19T00:21:20.467Z" },
        invoices: { count: loads === 1 ? 1 : 2, first_issue_date: first, last_issue_date: loads === 1 ? first : last },
      }
    },
    registrarEventoSignificativo: async (id, payload) => { sent.push({ id, payload }); return { ok: true } },
  }))
  await settle()
  assert.ok(document.body.textContent.includes("El fin se actualizará a la hora de registrar"))
  await type(document.querySelector("#event-end"), "2026-10-19T20:22:32.342")
  await React.act(async () => document.querySelector("form").dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true })))
  await settle()
  assert.equal(sent.length, 0)
  assert.ok(document.querySelector('[role="alert"]').textContent.includes("última factura"))
  assert.ok(document.body.textContent.includes("2 facturas vinculadas"))
  assert.equal(document.querySelector("#event-end").min, "2026-10-19T20:38:25.223")
  await type(document.querySelector("#event-end"), "2026-10-19T20:38:25.223")
  await React.act(async () => document.querySelector("form").dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true })))
  await settle()
  assert.equal(sent.length, 1)
  assert.equal(sent[0].payload.fechaHoraFinEvento, "2026-10-19T20:38:25.223")
  assert.equal(sent[0].payload.fechaHoraInicioEvento, "2026-10-18T20:21:20.467")
})

const auditBatch = {
  id: "batch-persisted", point_of_sale_id: "pos-1", pos_description: "Caja 1", codigo_sucursal: 0, codigo_punto_venta: 1,
  type: "PAQUETE", status: "SENT", reception_code: "SIAT-RECEIPT-987", event_id: "event-1", event_code: 123,
  invoice_count: 1, sector: 1, cufd: "HISTORICAL-CUFD", hash: "abc", sent_at: "2026-10-19T13:00:00Z",
}
const auditInvoice = { id: "invoice-audit", invoice_number: 790, customer_name: "Cliente auditado", cuf: "CUF-AUDIT", status: "SENT", total: 30, position: 0 }

test("batch history survives empty pending lists and validation distinguishes 901, 904 and 908", async () => {
  let currentCode = null
  let batchState = "SENT"
  let invoiceState = "SENT"
  let calls = []
  const codes = [901, 904, 908]
  const historyRequests = []
  const host = makeHost({
    listInvoices: async () => ({ items: [], total: 0 }),
    listBatchAudit: async params => { historyRequests.push(params); return { items: [{ ...auditBatch, status: batchState, last_siat_code: currentCode }], total: 1 } },
    getBatchAudit: async id => ({ batch: { ...auditBatch, status: batchState, last_siat_code: currentCode }, invoices: [{ ...auditInvoice, status: invoiceState }], checks: currentCode ? [{ id: calls.length, checked_at: "2026-10-19T14:00:00Z", siat_code: currentCode, transaccion: currentCode !== 904, messages: [] }] : [] }),
    validarPaquete: async id => {
      calls.push(id); currentCode = codes.shift()
      if (currentCode === 908) { batchState = "ACCEPTED"; invoiceState = "ACCEPTED" }
      return { ok: currentCode === 908, status: batchState, siat_code: currentCode, message: `Respuesta SIAT ${currentCode}` }
    },
  })
  await mount(LotesPage, host, "/operation/lotes?pos=pos-1")
  assert.ok(document.body.textContent.includes("SIAT-RECEIPT-987"))
  assert.ok(document.body.textContent.includes("No hay facturas pendientes"))
  await click(document.querySelector('[aria-label="Ver lote SIAT-RECEIPT-987"]'))
  assert.equal(new URLSearchParams(router.state.location.search).get("batch"), "batch-persisted")
  assert.ok(document.querySelector('[role="dialog"]').textContent.includes("Pendiente de validación"))
  for (const code of [901, 904, 908]) {
    await click(button("Consultar validación SIAT"))
    assert.equal(currentCode, code)
    const dialog = document.querySelector('[role="dialog"]')
    assert.ok(dialog.textContent.includes(`SIAT ${code}`))
    assert.equal(dialog.textContent.includes("Aceptado por SIAT"), code === 908)
  }
  assert.deepEqual(calls, ["batch-persisted", "batch-persisted", "batch-persisted"])
  assert.equal(button("Consultar validación SIAT").disabled, true)
  assert.ok(document.querySelector('a[href="/invoices?invoice=invoice-audit"]'))
  assert.ok(historyRequests.length >= 4)
})

test("contingency audit retains registered events and accepted invoices with links to their batches", async () => {
  const event = { id: "event-registered", point_of_sale_id: "pos-1", pos_description: "Caja 1", codigo_sucursal: 0, codigo_punto_venta: 1,
    reason: "FALLA_SERVIDOR_SIN", start_date: "2026-10-19T12:00:00Z", end_date: "2026-10-19T13:00:00Z", is_synced: true, siat_event_code: "EVENT-123",
    cufd: "HISTORICAL-CUFD", invoice_count: 1, offline_count: 0, sending_count: 0, sent_count: 0, accepted_count: 1, rejected_count: 0, observed_count: 0, batch_count: 1 }
  const requests = []
  await mount(ContingenciaPage, makeHost({
    listInvoices: async () => ({ items: [], total: 0 }),
    listContingencyAudit: async params => { requests.push(params); return { items: [event], total: 21 } },
    getContingencyAudit: async id => ({ event, invoices: [{ ...auditInvoice, status: "ACCEPTED" }] }),
  }), "/operation/contingencia")
  assert.ok(document.body.textContent.includes("1 aceptadas"))
  await click(document.querySelector('[aria-label="Ver evento EVENT-123"]'))
  assert.ok(document.querySelector('[role="dialog"]').textContent.includes("HISTORICAL-CUFD"))
  assert.ok(document.querySelector('[role="dialog"]').textContent.includes("Aceptada"))
  assert.ok(document.querySelector('a[href="/operation/lotes?pos=pos-1&event=event-registered"]'))
  assert.equal(requests[0].offset, 0)
})

test("contingency audit identifies an invoice outside a registered interval without treating a retry as a repair", async () => {
  const event = { id: "event-invalid-window", point_of_sale_id: "pos-1", pos_description: "Caja 2", codigo_sucursal: 0, codigo_punto_venta: 1,
    reason: "FALLA_SERVIDOR_SIN", start_date: "2026-10-19T00:21:20.467Z", end_date: "2026-10-20T00:22:32.342Z", is_synced: true, siat_event_code: "9958644",
    invoice_count: 2, offline_count: 1, sending_count: 0, sent_count: 0, accepted_count: 1, rejected_count: 0, observed_count: 0, batch_count: 1 }
  await mount(ContingenciaPage, makeHost({
    listInvoices: async () => ({ items: [], total: 0 }),
    listContingencyAudit: async () => ({ items: [event], total: 1 }),
    getContingencyAudit: async () => ({ event, invoices: [
      { ...auditInvoice, id: "invoice-789", invoice_number: 789, issue_date: "2026-10-19T00:37:18.135059Z", status: "ACCEPTED" },
      { ...auditInvoice, id: "invoice-790", invoice_number: 790, issue_date: "2026-10-20T00:38:25.223754Z", status: "OFFLINE" },
    ] }),
  }), "/operation/contingencia?event=event-invalid-window")
  await settle()
  const alert = document.querySelector('[role="alert"]')
  assert.ok(alert.textContent.includes("Facturas fuera del intervalo"))
  assert.ok(alert.textContent.includes("requiere conciliación"))
  assert.ok(alert.textContent.includes("000790"))
  assert.equal(alert.textContent.includes("000789"), false)
  assert.ok(alert.querySelector('a[href="/invoices?invoice=invoice-790"]'))
})

const apiOverview = {
  from: "2026-10-18T04:00:00Z", to: "2026-10-20T02:00:00Z", recorded_since: "2026-10-18T04:00:00Z",
  totals: { requests: 1200, successes: 1190, client_errors: 4, server_errors: 6, p50_ms: 31, p95_ms: 91, response_bytes: 15000 },
  series: [{ at: "2026-10-19T04:00:00Z", requests: 1200, errors: 10, successes: 1190, client_errors: 4, server_errors: 6, p50_ms: 31, p95_ms: 91 }],
  invoice_statuses: [{ status: "ACCEPTED", count: 8 }, { status: "OFFLINE", count: 2 }],
  keys: [{ id: "key-a", name: "ERP principal", prefix: "sup_test_erp", active: true, requests: 1200, errors: 10, last_used_at: "2026-10-20T01:00:00Z" }],
  endpoints: [{ method: "POST", route: "/v1/invoices/emit", requests: 1200, errors: 10, p95_ms: 91 }],
}
const apiRequest = { id: "log-a", request_id: "req-a", api_key_id: "key-a", key_name: "ERP principal", key_prefix: "sup_test_erp", method: "POST", route: "/v1/invoices/emit", status: 422, duration_ms: 91, response_bytes: 500, resource_type: "invoice", resource_id: "invoice-1", requested_at: "2026-10-20T01:00:00Z" }

test("API overview filters keys and request history preserves filters, pagination and invoice links", async () => {
  const usageCalls = [], requestCalls = []
  await mount(APIPage, makeHost({
    listApiKeys: async () => [{ id: "key-a", name: "ERP principal", is_active: true }],
    getAPIUsage: async params => { usageCalls.push(params); return apiOverview },
    listAPIRequests: async params => { requestCalls.push(params); return { items: [apiRequest], total: 26 } },
  }), "/api?range=7d&key=key-a")
  assert.equal(usageCalls.at(-1).range, "7d")
  assert.equal(usageCalls.at(-1).key_id, "key-a")
  assert.ok(document.body.textContent.includes("Latencia p95"))
  assert.ok(document.body.textContent.includes("91 ms"))
  assert.ok(document.body.textContent.includes("no equivale a una factura aceptada"))
  assert.ok(document.querySelector('svg[role="application"]'))
  await click(button("Solicitudes"))
  assert.equal(requestCalls.at(-1).range, "7d")
  await click(button("Siguiente"))
  assert.equal(requestCalls.at(-1).offset, 25)
  const status = document.querySelector('[aria-label="Estado HTTP"]')
  await React.act(async () => { status.value = "4xx"; status.dispatchEvent(new window.Event("change", { bubbles: true })) })
  await settle()
  assert.equal(requestCalls.at(-1).status, "4xx")
  assert.equal(requestCalls.at(-1).offset, 0)
  await type(document.querySelector('[aria-label="Buscar solicitud"]'), "req-a")
  await click(button("Buscar"))
  assert.equal(requestCalls.at(-1).q, "req-a")
  await click(document.querySelector('[aria-label="Ver solicitud req-a"]'))
  const sheet = document.querySelector('[role="dialog"]')
  assert.ok(sheet.textContent.includes("Request ID"))
  assert.ok(sheet.textContent.includes("invoiceId"))
  assert.ok(sheet.querySelector('a[href="/invoices?invoice=invoice-1"]'))
  assert.ok(sheet.textContent.includes("X-Request-ID"))
})

test("SDK resources copy POS and branch UUIDs instead of SIAT numeric codes", async () => {
  const copied = []
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async value => copied.push(value) } })
  await mount(APIPage, makeHost({
    getAPIBaseUrl: () => "https://api.supay.test/v1",
    listBranches: async () => ({ items: [{ id: "branch-1", name: "Central", codigo_sucursal: 0, address: "La Paz" }], total: 1 }),
  }), "/api?view=resources")
  assert.ok(document.body.textContent.includes("códigos numéricos"))
  await click(document.querySelector('[aria-label="Copiar posId"]'))
  await click(document.querySelector('[aria-label="Copiar branchId"]'))
  assert.deepEqual(copied, ["pos-1", "branch-1"])
  const config = document.querySelector('[aria-label="Configuración para SDK"]').textContent
  assert.deepEqual(JSON.parse(config), { baseUrl: "https://api.supay.test/v1", companyId: "company-1", posId: "pos-1", branchId: "branch-1" })
  assert.equal(config.includes("apiKey"), false)
  assert.ok(document.querySelector('a[href="/invoices"]'))
})

test("API monitor exposes storage errors without fabricating zero usage", async () => {
  await mount(APIPage, makeHost({
    listApiKeys: async () => [],
    getAPIUsage: async () => { throw new Error("Usage unavailable") },
    listAPIRequests: async () => ({ items: [], total: 0 }),
  }), "/api")
  assert.ok(document.body.textContent.includes("No se pudo cargar la información"))
  assert.equal(document.body.textContent.includes("Todavía no hay solicitudes registradas"), false)
})


test("sandbox prepares an integration without a certificate and saves scenarios only in its workspace", async () => {
  const sandbox = { ...company, id: "sandbox-1", sandbox: true, workspace_account_id: company.id }
  const calls = []
  let prepared = false
  // El sandbox no se autoselecciona: se activa al abrirlo desde "Abrir Sandbox".
  localStorage.setItem("supay_company_id", sandbox.id)
  await mount(SandboxPage, makeHost({
    listMyCompanies: async () => [{ company, role: "owner" }, { company: sandbox, role: "owner" }],
    listBranches: async () => ({ items: [{ id: "branch-test", codigo_sucursal: 0 }], total: 1 }),
    listPointsOfSale: async () => ({ items: prepared ? [{ ...pos, branch_id: "branch-test" }] : [], total: prepared ? 1 : 0 }),
    createPointOfSale: async payload => { calls.push(["pos", payload]); prepared = true; return pos },
    setupPointOfSale: async id => { calls.push(["setup", id]); return {} },
    updateCompany: async (id, payload) => { calls.push(["settings", id, payload]); return sandbox },
  }), "/sandbox")
  assert.match(container.textContent, /sin NIT, token SIAT ni certificado/)
  assert.equal(container.querySelector('input[type="file"]'), null)
  await click(button("Preparar datos de prueba"))
  assert.ok(calls.some(call => call[0] === "setup" && call[1] === pos.id))
  assert.match(container.querySelector("pre").textContent, new RegExp(pos.id))
  assert.match(container.querySelector("pre").textContent, /codigoProductoSin/)
  await click(button("Guardar escenario"))
  assert.deepEqual(calls.find(call => call[0] === "settings"), ["settings", sandbox.id, { sandbox_scenario: "accepted" }])
})

const otherCompany = { ...company, id: "company-2", business_name: "Otra empresa", nit: "7654321" }

async function switchToCompany(name) {
  await click(document.querySelector('[aria-label^="Cambiar empresa"]'))
  const item = [...document.querySelectorAll('[role="menuitem"]')].find(
    (entry) => entry.textContent.includes(name)
  )
  await click(item)
}

test("company switcher changes the active tenant without rewriting a company or key", async () => {
  const selections = []
  let writes = 0
  await mount(OrganizationSwitcher, makeHost({
    listMyCompanies: async () => [{ company, role: "owner" }, { company: otherCompany, role: "owner" }],
    setActiveCompanyId: id => selections.push(id),
    updateCompany: async () => { writes += 1; return otherCompany },
  }), "/dashboard")
  assert.match(document.querySelector('[aria-label^="Cambiar empresa"]').getAttribute("aria-label"), /Empresa de prueba/)
  await switchToCompany("Otra empresa")
  assert.equal(selections.at(-1), otherCompany.id)
  assert.match(document.querySelector('[aria-label^="Cambiar empresa"]').getAttribute("aria-label"), /Otra empresa/)
  await switchToCompany("Empresa de prueba")
  assert.equal(selections.at(-1), company.id)
  assert.equal(writes, 0)
})

test("company switcher does not list the personal sandbox as a business", async () => {
  const sandbox = { ...company, id: "sandbox-1", sandbox: true, workspace_account_id: company.id }
  await mount(OrganizationSwitcher, makeHost({
    listMyCompanies: async () => [{ company, role: "owner" }, { company: sandbox, role: "owner" }],
  }), "/dashboard")
  await click(document.querySelector('[aria-label^="Cambiar empresa"]'))
  const names = [...document.querySelectorAll('[role="menuitem"]')].map(item => item.textContent)
  assert.equal(names.filter(text => text.includes("NIT")).length, 1)
})


function WorkspaceTrafficHarness() {
  return React.createElement(React.StrictMode, null,
    React.createElement(CompanyScopeSync),
    React.createElement(ThemeProvider, { defaultTheme: "light" },
      React.createElement(TooltipProvider, null,
        React.createElement(Routes, null,
          React.createElement(Route, { element: React.createElement(AppShell) },
            React.createElement(Route, { path: "/invoices", element: React.createElement(InvoicesPage) }),
            React.createElement(Route, { path: "/sandbox", element: React.createElement(SandboxPage) }),
            React.createElement(Route, { path: "/dashboard", element: React.createElement(DashboardHomePage) })
          )
        )
      )
    )
  )
}

// El listado de facturas de la ruta saliente se consulta una vez más bajo la
// empresa nueva antes de que la navegación a /dashboard se confirme.
for (const [initialRoute, expectedInvoiceReads] of [["/dashboard", 4], ["/invoices?page=2&q=Cliente", 5]]) {
test(`changing company from ${initialRoute} fetches each needed query once`, async () => {
  let active = ""
  const requests = []
  const host = makeHost({
    listMyCompanies: async () => [{ company, role: "owner" }, { company: otherCompany, role: "owner" }],
    setActiveCompanyId: id => { active = id },
    listPointsOfSale: async id => { requests.push([active, "pos", id]); await new Promise(resolve => setTimeout(resolve, 10)); return { items: [], total: 0 } },
    listInvoices: async params => { requests.push([active, "invoices", params]); await new Promise(resolve => setTimeout(resolve, 10)); return { items: [], total: 0 } },
  })
  await mount(WorkspaceTrafficHarness, host, initialRoute)
  requests.length = 0
  await switchToCompany("Otra empresa")
  await settle(); await settle()
  // Cambiar de empresa vuelve a la actividad: no arrastra filtros de la anterior.
  assert.equal(router.state.location.pathname, "/dashboard")
  assert.equal(router.state.location.search, "")
  const points = requests.filter(r => r[1] === "pos")
  assert.equal(points.length, 1)
  assert.deepEqual(points[0], [otherCompany.id, "pos", otherCompany.id])
  const invoices = requests.filter(r => r[1] === "invoices")
  assert.equal(invoices.length, expectedInvoiceReads)
  assert.equal(invoices.filter(r => r[2].offset !== undefined).length, initialRoute.startsWith("/invoices") ? 1 : 0)
  assert.equal(invoices.every(r => r[0] === otherCompany.id), true)
  assert.equal(client.getQueryCache().getAll().some(query => query.queryKey[1] === company.id), false)
  const settled = requests.length
  await switchToCompany("Otra empresa"); await settle()
  assert.equal(requests.length, settled, "selecting the active company repeated its queries")
})

}


for (const [status, expected] of [
  ["PENDING", "Aún no tiene confirmación de emisión"],
  ["SENDING", "Consulta su estado antes de volver a emitir"],
  ["OFFLINE", "aceptación está pendiente"],
  ["ACCEPTED", "confirmó la aceptación"],
  ["REJECTED", "Revisa su respuesta en la pestaña SIAT"],
]) {
  test(`invoice detail explains fiscal certainty for ${status} and keeps identifiers collapsed`, async () => {
    await mount(InvoicesPage, makeHost({ getInvoice: async () => ({ ...invoice, status }) }), "/invoices?invoice=invoice-1")
    const state = document.querySelector('[aria-label="Estado fiscal"]')
    assert.ok(state, "fiscal guidance must be visible in the summary")
    assert.ok(state.textContent.includes(expected))
    const identifiers = document.querySelector("details")
    assert.equal(identifiers.open, false)
    assert.ok(identifiers.querySelector("summary").textContent.includes("API / SDK"))
    assert.ok(document.querySelector('[aria-label="Copiar invoiceId"]'))
  })
}

for (const [sandbox, ambiente, expected] of [
  [true, "PILOTO", "SIAT simulado"],
  [false, "PILOTO", "SIAT Piloto"],
  [false, "PRODUCCION", "SIAT Producción"],
]) {
  test(`header distinguishes sandbox=${sandbox} and SIAT ${ambiente}`, async () => {
    // El sandbox solo se activa explícitamente; nunca se autoselecciona.
    if (sandbox) localStorage.setItem("supay_company_id", company.id)
    await mount(ShellHarness, makeHost({ listMyCompanies: async () => [{ company: { ...company, sandbox, ambiente }, role: "owner" }] }), "/invoices")
    assert.ok(document.querySelector("header").textContent.includes(expected))
    assert.equal(document.querySelector('a[href="/invoices/new"]'), null, "infrastructure panel must not offer POS issuance")
  })
}


test("mobile invoice cards show status and amount without a scrolling table and preserve filters", async () => {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 })
  await mount(InvoicesPage, makeHost(), "/invoices?status=REJECTED&page=2")
  assert.equal(document.querySelector('table[aria-label="Facturas de la empresa"]'), null)
  const list = document.querySelector('ul[aria-label="Facturas de la empresa"]')
  assert.ok(list.textContent.includes("Rechazada"))
  assert.match(list.textContent, /250/)
  await click(list.querySelector('button[aria-label="Ver factura 42 de Cliente de prueba"]'))
  assert.equal(new URLSearchParams(router.state.location.search).get("page"), "2")
  assert.equal(new URLSearchParams(router.state.location.search).get("status"), "REJECTED")
  assert.ok(document.querySelector('[role="dialog"]'))
})


test("SIAT screen does not infer credential validity or connectivity from stored CUIS and synced catalogs", async () => {
  await mount(SiatConnectionPage, makeHost({ listMyCompanies: async () => [{ company: { ...company, created_at: "2026-10-10T12:00:00Z" }, role: "owner" }], getCatalogReadiness: async () => ({ ready: true, missing: [] }) }), "/company/siat")
  const text = container.textContent.replace(/\s+/g, " ")
  assert.ok(text.includes("Catálogos: sincronizados"))
  assert.ok(text.includes("registrado"))
  assert.ok(text.includes("Puntos de venta con CUIS"))
  assert.equal(text.includes("listo para emitir"), false)
  assert.equal(text.includes("vigente"), false)
})


test("settings side navigation exposes every destination and marks only the current route", async () => {
  await mount(SettingsHarness, makeHost(), "/company/fiscal")
  const nav = document.querySelector('nav[aria-label="Configuración de empresa"]')
  const destinations = SETTINGS_SECTIONS.flatMap(section => section.items).filter(item => item.to !== "/company/api-keys")
  assert.equal(nav.querySelectorAll("a").length, destinations.length)
  for (const item of destinations) assert.ok(nav.querySelector(`a[href="${item.to}"]`))
  assert.equal(nav.querySelectorAll('[aria-current="page"]').length, 1)
  assert.equal(nav.querySelector('[aria-current="page"]').getAttribute("href"), "/company/fiscal")
  assert.equal(document.querySelector('[aria-label="Áreas de configuración"]'), null)
  await click(nav.querySelector('a[href="/company/integration"]'))
  assert.equal(nav.querySelector('[aria-current="page"]').getAttribute("href"), "/company/integration")
  await React.act(async () => { await router.navigate(-1) })
  await settle()
  assert.equal(nav.querySelector('[aria-current="page"]').getAttribute("href"), "/company/fiscal")
})

test("settings uses the main mobile drawer and closes it after choosing a destination", async () => {
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 })
  await mount(SettingsHarness, makeHost(), "/company")
  assert.equal(document.querySelector('nav[aria-label="Configuración de empresa"]'), null)
  const trigger = document.querySelector('[data-sidebar="trigger"]')
  await click(trigger)
  const nav = document.querySelector('nav[aria-label="Configuración de empresa"]')
  assert.ok(nav)
  await click(nav.querySelector('a[href="/company/fiscal"]'))
  assert.equal(router.state.location.pathname, "/company/fiscal")
  assert.equal(trigger.getAttribute("aria-expanded"), "false")
})


function AccountCompanyRoutesHarness() {
  return React.createElement(ThemeProvider, { defaultTheme: "light" }, React.createElement(TooltipProvider, null,
    React.createElement(CompanyScopeSync), React.createElement(DashboardRoutes)))
}

test("account entry lists companies without fiscal controls or tenant reads; opening a company enters its own panel", async () => {
  const live = { ...company, id: "live-1", workspace_account_id: company.id, sandbox: false }
  const sandbox = { ...company, workspace_account_id: company.id, sandbox: true }
  let reads = 0
  const host = makeHost({ listMyCompanies: async () => [{ company: sandbox, role: "owner" }, { company: live, role: "owner" }],
    listInvoices: async () => { reads++; return { items: [], total: 0 } } })
  await mount(AccountCompanyRoutesHarness, host, "/", NAV_SECTIONS, false)
  await settle(); await settle()
  assert.equal(router.state.location.pathname, "/companies")
  assert.equal(reads, 0)
  assert.ok(document.querySelector('nav[aria-label="Navegación de cuenta"]'))
  assert.equal(document.querySelector('[aria-label^="Cambiar empresa"]'), null)
  assert.equal(document.querySelector('nav[aria-label="Navegación de empresa"]'), null)
  const rows = document.querySelectorAll('table[aria-label="Mis empresas"] tbody tr')
  assert.equal(rows.length, 1, "the personal sandbox is not listed as a business company")
  assert.ok(rows[0].textContent.includes("Empresa de prueba"))
  assert.ok(rows[0].textContent.includes(company.nit))
  assert.ok(button("Abrir Sandbox"), "the sandbox is opened from its own action")
  await click(document.querySelector('[aria-label="Entrar a Empresa de prueba"]'))
  await settle(); await settle()
  assert.equal(router.state.location.pathname, "/dashboard")
  assert.ok(document.querySelector('nav[aria-label="Navegación de empresa"]'))
  assert.equal(document.querySelector('nav[aria-label="Navegación de cuenta"]'), null)
  assert.ok(document.querySelector('[aria-label^="Cambiar empresa"]'))
  assert.ok(reads > 0)
  await click(document.querySelector('[data-slot="sidebar-container"] a[href="/companies"]'))
  assert.equal(router.state.location.pathname, "/companies")
  assert.ok(document.querySelector('nav[aria-label="Navegación de cuenta"]'))
  assert.equal(document.querySelector('[aria-label^="Cambiar empresa"]'), null)
})

test("personal profile and preferences remain accessible without a company", async () => {
  let tenantReads = 0
  await mount(AccountCompanyRoutesHarness, makeHost({ listMyCompanies: async () => [], listInvoices: async () => { tenantReads++; return { items: [], total: 0 } } }), "/account/profile", NAV_SECTIONS, false)
  await settle(); await settle()
  assert.equal(router.state.location.pathname, "/account/profile")
  assert.ok(document.querySelector("#account-name"))
  assert.equal(document.querySelector('[aria-label^="Cambiar empresa"]'), null)
  const accountNav = document.querySelector('nav[aria-label="Navegación de cuenta"]')
  await click(accountNav.querySelector('a[href="/account/settings"]'))
  await settle()
  assert.ok(container.textContent.includes("Apariencia"))
  assert.equal(document.querySelector("#account-name"), null)
  assert.equal(tenantReads, 0)
})


for (const [scope, path] of [["account", "/companies"], ["company", "/dashboard"]]) {
  test(`${scope} header has one user dropdown in its left context`, async () => {
    await mount(AccountCompanyRoutesHarness, makeHost(), path, NAV_SECTIONS, false)
    await settle(); await settle()
    const header = document.querySelector("header")
    const buttons = header.querySelectorAll('[aria-label="Menú de usuario"]')
    assert.equal(buttons.length, 1)
    assert.ok(header.firstElementChild.contains(buttons[0]))
    assert.equal(header.lastElementChild.contains(buttons[0]), false)
    assert.equal((header.textContent.match(/Usuario/g) ?? []).length, 1)
    await click(buttons[0])
    assert.ok([...document.querySelectorAll('[role="menuitem"]')].some(item => item.textContent.includes("Mi cuenta")))
  })
}

test("legacy API URL opens unified activity and preserves query filters; metrics are fetched once", async () => {
  const usageCalls = []
  const host = makeHost({
    getAPIUsage: async params => { usageCalls.push(params); return apiOverview },
    listAPIRequests: async () => ({ items: [apiRequest], total: 1 }),
    listApiKeys: async () => [{ id: "key-a", name: "ERP principal", is_active: true }],
  })
  await mount(AccountCompanyRoutesHarness, host, "/api?range=7d&key=key-a", NAV_SECTIONS, false)
  await settle(); await settle()
  assert.equal(router.state.location.pathname, "/dashboard")
  assert.equal(router.state.location.search, "?range=7d&key=key-a")
  assert.equal(document.querySelectorAll("h1").length, 1)
  assert.equal(document.querySelector("h1").textContent, "Actividad")
  assert.ok(document.querySelector('[aria-label="Resumen de facturación"]'))
  assert.ok(document.querySelector('svg[role="application"]'))
  assert.deepEqual(JSON.parse(JSON.stringify(usageCalls)), [{ range: "7d", key_id: "key-a" }])
  assert.equal(document.querySelector('nav[aria-label="Navegación de empresa"] a[href="/api"]'), null)
  await click(button("Solicitudes"))
  assert.equal(router.state.location.pathname, "/dashboard")
  assert.equal(new URLSearchParams(router.state.location.search).get("range"), "7d")
  assert.equal(new URLSearchParams(router.state.location.search).get("view"), "requests")
  await React.act(async () => { await router.navigate(-1) })
  await settle()
  assert.ok(document.querySelector('[aria-label="Resumen de facturación"]'))
})


test("activity series uses Bolivia buckets and leaves missing latency as gaps", () => {
  const filled = usageBuckets({ ...apiOverview, from: "2026-10-19T04:15:00Z", to: "2026-10-19T07:15:00Z", series: [{ at: "2026-10-19T05:00:00Z", requests: 2, errors: 1, p50_ms: 10, p95_ms: 30 }] }, "24h")
  assert.equal(filled.length, 4)
  assert.equal(filled[0].at, "2026-10-19T04:00:00.000Z")
  assert.equal(filled[0].requests, 0)
  assert.equal(filled[0].p95_ms, null)
  assert.equal(filled[1].p95_ms, 30)
  assert.equal(filled[3].p95_ms, null)
})

test("activity graphs expose true response times and fiscal distribution with keyboard exploration", async () => {
  await mount(APIPage, makeHost({ getAPIUsage: async () => apiOverview, listAPIRequests: async () => ({ items: [], total: 0 }) }), "/dashboard?range=7d")
  assert.equal(document.querySelectorAll('[aria-label="Métricas de actividad"] > div').length, 4)
  assert.ok(document.querySelector('section[aria-label="Solicitudes y errores"]'))
  const latency = document.querySelector('section[aria-label="Tiempo de respuesta"] svg[role="application"]')
  assert.ok(latency, "Recharts exposes a keyboard-operable chart")
  await React.act(async () => { latency.focus() })
  await settle()
  const tooltip = () => document.querySelector('section[aria-label="Tiempo de respuesta"] [role="status"]')
  assert.match(tooltip().textContent, /Sin medición/)
  assert.equal(tooltip().textContent.includes("0 ms"), false)
  await React.act(async () => { latency.dispatchEvent(new window.KeyboardEvent("keydown", {key:"ArrowRight",bubbles:true})) })
  await settle()
  assert.match(tooltip().textContent, /91 ms/)
  const p50 = document.querySelector('[aria-label="Mostrar p50 en Tiempo de respuesta"]')
  await click(p50)
  assert.equal(p50.getAttribute("aria-pressed"), "false")
  const p95 = document.querySelector('[aria-label="Mostrar p95 en Tiempo de respuesta"]')
  await click(p95)
  assert.equal(p95.getAttribute("aria-pressed"), "true", "one series must remain visible")
  const fiscal = document.querySelector('[aria-label="Resumen de facturación"]')
  assert.ok(fiscal.querySelector('a[href="/invoices?status=ACCEPTED"]'))
  assert.ok(fiscal.textContent.includes("80%"))
  assert.ok(fiscal.textContent.includes("Toda la empresa"))
  assert.equal(document.body.textContent.includes("Estado actual de facturación"), false, "the redundant fiscal metric cards are removed")
})

test("activity period selector applies a preset and keeps the API key filter from the URL", async () => {
  const calls = []
  await mount(APIPage, makeHost({ getAPIUsage: async params => { calls.push(params); return apiOverview }, listAPIRequests: async () => ({ items: [], total: 0 }), listApiKeys: async () => [{ id: "key-a", name: "ERP principal", is_active: true }] }), "/dashboard?range=7d&key=key-a")
  assert.equal(calls.at(-1).range, "7d")
  assert.equal(calls.at(-1).key_id, "key-a")
  await click(document.querySelector('[aria-label="Período de consumo"]'))
  const preset = [...document.querySelectorAll("button")].find(item => item.textContent.includes("Últimos 90 días"))
  await click(preset)
  const search = new URLSearchParams(router.state.location.search)
  assert.equal(search.get("range"), "90d")
  assert.equal(search.get("key"), "key-a")
  // Los períodos largos se consultan por fechas (Bolivia), no por el atajo de la API.
  assert.equal(calls.at(-1).range, undefined)
  assert.match(calls.at(-1).from, /^\d{4}-\d{2}-\d{2}$/)
  assert.match(calls.at(-1).to, /^\d{4}-\d{2}-\d{2}$/)
  assert.equal(calls.at(-1).key_id, "key-a")
})

test("empty activity never invents latency points or a success percentage", async () => {
  const empty = {...apiOverview, totals: { requests:0, successes:0, client_errors:0, server_errors:0, p50_ms:null, p95_ms:null, response_bytes:0 }, series:[], keys:[], endpoints:[], invoice_statuses:[]}
  await mount(APIPage, makeHost({ getAPIUsage: async () => empty, listAPIRequests: async () => ({ items: [], total: 0 }) }), "/dashboard")
  assert.equal(document.querySelector('section[aria-label="Tiempo de respuesta"] svg'), null)
  assert.ok(document.querySelector('section[aria-label="Tiempo de respuesta"]').textContent.includes("Sin mediciones"))
  assert.equal(document.querySelector('[aria-label="Métricas de actividad"]').textContent.includes("100"), false)
  assert.ok(document.querySelector('[aria-label="Resumen de facturación"]').textContent.includes("todavía no tiene facturas"))
})


test("company settings replaces the sidebar and browser history restores each context", async () => {
  await mount(ShellHarness, makeHost(), "/dashboard")
  let main = document.querySelector('nav[aria-label="Navegación de empresa"]')
  assert.ok(main.querySelector('a[href="/company"]'))
  assert.equal(document.querySelector('nav[aria-label="Configuración de empresa"]'), null)
  await click(main.querySelector('a[href="/company"]'))
  assert.equal(document.querySelector('nav[aria-label="Navegación de empresa"]'), null)
  assert.ok(document.querySelector('nav[aria-label="Configuración de empresa"]'))
  assert.equal(document.querySelector('[data-slot="sidebar-container"] details'), null)
  await click(document.querySelector('[data-slot="sidebar-container"] a[href="/dashboard"]'))
  main = document.querySelector('nav[aria-label="Navegación de empresa"]')
  assert.ok(main)
  await click(main.querySelector('a[href="/company/api-keys"]'))
  main = document.querySelector('nav[aria-label="Navegación de empresa"]')
  assert.equal(main.querySelectorAll('[aria-current="page"]').length, 1)
  assert.equal(main.querySelector('[aria-current="page"]').getAttribute("href"), "/company/api-keys")
  await React.act(async () => { await router.navigate(-2) })
  await settle()
  assert.equal(router.state.location.pathname, "/company")
  assert.ok(document.querySelector('nav[aria-label="Configuración de empresa"]'))
  await React.act(async () => { await router.navigate(2) })
  await settle()
  assert.equal(document.querySelector('nav[aria-label="Configuración de empresa"]'), null)
  assert.ok(document.querySelector('nav[aria-label="Navegación de empresa"]'))
})


test("selecting a chart interval zooms both traffic and latency and reset restores the period", async () => {
  const data = { ...apiOverview, from: "2026-10-17T04:00:00Z", to: "2026-10-22T04:00:00Z", series: [17, 18, 19, 20, 21].map((day, index) => ({ at: `2026-10-${day}T04:00:00Z`, requests: (index + 1) * 10, errors: index, successes: (index + 1) * 10 - index, p50_ms: 10 + index, p95_ms: 30 + index * 20 })) }
  await mount(APIPage, makeHost({ getAPIUsage: async () => data, listAPIRequests: async () => ({ items: [], total: 0 }) }), "/dashboard?range=7d")
  const traffic = document.querySelector('section[aria-label="Solicitudes y errores"]')
  const latency = document.querySelector('section[aria-label="Tiempo de respuesta"]')
  const dates = (chart) => [...chart.querySelectorAll(".recharts-cartesian-axis-tick-value")].map(node => node.textContent).join(" ")
  assert.match(dates(traffic), /17/)
  assert.match(dates(latency), /17/)
  const start = traffic.querySelector('[role="slider"]')
  assert.ok(start)
  await React.act(async () => { start.focus(); start.dispatchEvent(new window.KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true })) })
  await settle()
  assert.equal(dates(traffic).includes("17"), false)
  assert.equal(dates(latency).includes("17"), false)
  assert.match(dates(traffic), /18/)
  assert.match(dates(latency), /18/)
  await click(document.querySelector('[aria-label="Restablecer intervalo de Solicitudes y errores"]'))
  assert.match(dates(traffic), /17/)
  assert.match(dates(latency), /17/)
})
