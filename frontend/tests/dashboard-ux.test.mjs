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
  NAV_SECTIONS
let CompanyPage,
  CompanyPreferencesPage,
  SettingsLayout,
  Routes,
  Route,
  SETTINGS_SECTIONS,
  isNavItemActive,
  findActiveNav
let AppShell, ThemeProvider, TooltipProvider
let useAuth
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
  ;({ NAV_SECTIONS, SETTINGS_SECTIONS, isNavItemActive, findActiveNav } =
    await load("lib/nav-config.ts"))
  ;({ CompanyPage } = await load("pages/company-page.tsx"))
  ;({ CompanyPreferencesPage } = await load(
    "pages/company-preferences-page.tsx"
  ))
  ;({ SettingsLayout } = await load("components/layout/settings-layout.tsx"))
  ;({ AppShell } = await load("components/layout/app-shell.tsx"))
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
  navSections = NAV_SECTIONS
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
              { value: { navSections, config: {} } },
              React.createElement(
                CompanyReady,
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
  await mount(
    SetupPage,
    makeHost({
      updateCompany: async () => company,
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
  await click(button("Continuar"))
  await click(button("Continuar"))
  assert.equal(branchCreates, 1)
  await click(button("Continuar"))
  assert.equal(branchCreates, 1)
  assert.equal(posCreates, 2)
  assert.equal(
    document
      .querySelector('[role="progressbar"]')
      .getAttribute("aria-valuenow"),
    "2"
  )
  await click(button("Atrás"))
  await click(button("Continuar"))
  assert.equal(branchCreates, 1)
  assert.equal(posCreates, 2)
  assert.equal(posUpdates, 1)
})

function SettingsHarness() {
  return React.createElement(
    Routes,
    null,
    React.createElement(
      Route,
      { element: React.createElement(SettingsLayout) },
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
      })
    )
  )
}

test("sidebar contains daily tasks and one settings entry; settings deep links stay discoverable", async () => {
  const links = NAV_SECTIONS.flatMap((section) => section.items)
  assert.equal(links.length, 7)
  assert.equal(links.filter((item) => item.to.startsWith("/company")).length, 1)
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
    document.querySelectorAll('[aria-label="Áreas de configuración"] a').length,
    3
  )
  await click(
    document.querySelector(
      '[aria-label="Áreas de configuración"] a[href="/company/fiscal"]'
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
      '[aria-label="Áreas de configuración"] a[href="/company/integration"]'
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

test("header breadcrumbs update with navigation, link back to settings, and Feedback opens", async () => {
  await mount(ShellHarness, makeHost(), "/company/siat")
  const header = document.querySelector("header")
  let crumbs = header.querySelector('nav[aria-label="Ruta de navegación"]')
  assert.equal(
    crumbs.querySelector('[aria-current="page"]').textContent,
    "Conexión SIAT"
  )
  const parent = crumbs.querySelector('a[href="/company"]')
  assert.equal(parent.textContent, "Configuración")
  await click(parent)
  assert.equal(router.state.location.pathname, "/company")
  crumbs = header.querySelector('nav[aria-label="Ruta de navegación"]')
  assert.equal(
    crumbs.querySelector('[aria-current="page"]').textContent,
    "Datos generales"
  )
  await React.act(async () => {
    await router.navigate("/invoices")
  })
  await settle()
  assert.equal(
    crumbs.querySelector('[aria-current="page"]').textContent,
    "Facturas"
  )
  const feedback = header.querySelector('[aria-label="Enviar feedback"]')
  assert.ok(feedback.textContent.includes("Feedback"))
  await click(feedback)
  const dialog = document.querySelector('[role="dialog"]')
  assert.ok(dialog)
  assert.equal(
    document.getElementById(dialog.getAttribute("aria-labelledby"))
      ?.textContent,
    "Enviar feedback"
  )
})

test("mobile header retains route labels and a working Feedback button", async () => {
  Object.defineProperty(window, "innerWidth", {
    configurable: true,
    value: 390,
  })
  await mount(ShellHarness, makeHost(), "/company/api-keys")
  const header = document.querySelector("header")
  assert.equal(
    header.querySelector(
      'nav[aria-label="Ruta de navegación"] [aria-current="page"]'
    ).textContent,
    "API keys"
  )
  const feedback = header.querySelector('[aria-label="Enviar feedback"]')
  assert.ok(feedback.textContent.includes("Feedback"))
  await click(feedback)
  assert.ok(document.querySelector('[role="dialog"]'))
})
