import assert from "node:assert/strict"
import { after, before, test } from "node:test"
import { createServer } from "vite"

let server
let createSelfHostedHost

before(async () => {
  server = await createServer({
    configFile: new URL("../vite.config.ts", import.meta.url).pathname,
    server: { middlewareMode: true },
    appType: "custom",
  })
  const module = await server.ssrLoadModule(
    new URL("../../packages/dashboard/src/hosts/self-hosted.ts", import.meta.url).pathname,
  )
  createSelfHostedHost = module.createSelfHostedHost
})

after(async () => {
  await server?.close()
})

test("invoice details request POS and the original emission CUFD", async () => {
  let requested
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (url) => {
    requested = new URL(url)
    return Response.json({ id: "invoice-1", posId: "pos-7", pos: { id: "pos-7", codigoSucursal: 2, codigoPuntoVenta: 7 }, cufdRecord: { cufd: "HISTORICAL", validFrom: "2026-10-18T12:00:00Z" } })
  } })
  const invoice = await host.getInvoice("invoice-1")
  assert.equal(requested.searchParams.get("include"), "pos,cufd")
  assert.equal(invoice.point_of_sale.codigo_punto_venta, 7)
  assert.equal(invoice.cufd_record.cufd, "HISTORICAL")
})

test("event context distinguishes current CUFD from offline CUFD and exposes SIAT observations", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (url) => {
    calls.push(new URL(url).pathname)
    return calls.length === 1 ? Response.json({ currentCufd: { cufd: "CURRENT" }, eventCufd: { cufd: "OFFLINE" }, invoices: { count: 2, firstIssueDate: "2026-10-19T00:37:18.135059Z", lastIssueDate: "2026-10-20T00:38:25.223754Z" } })
      : Response.json({ error: { code: "SIAT_REJECTED", message: "Consulta rechazada", details: [{ code: 914, message: "CUFD INVALIDO" }] } }, { status: 422 })
  } })
  const context = await host.getEventContext("pos-7")
  assert.equal(calls[0], "/v1/siat/events/pos-7/context")
  assert.equal(context.current_cufd.cufd, "CURRENT")
  assert.equal(context.event_cufd.cufd, "OFFLINE")
  assert.equal(context.invoices.count, 2)
  assert.equal(context.invoices.last_issue_date, "2026-10-20T00:38:25.223754Z")
  await assert.rejects(host.registrarEventoSignificativo("pos-7", {}), error => error.status === 422 && error.message.includes("[914] CUFD INVALIDO"))
})

test("self-hosted host preserves the proxy prefix for relative and absolute bases", async () => {
  const previousWindow = globalThis.window
  globalThis.window = { location: { origin: "https://supay.test" } }
  try {
    for (const baseUrl of ["/api", "https://supay.test/api/"]) {
      const calls = []
      const host = createSelfHostedHost({
        baseUrl,
        fetchImpl: async (url) => {
          calls.push(String(url))
          return new Response(JSON.stringify({ accessToken: "test", user: { id: "user-1" } }), {
            headers: { "Content-Type": "application/json" },
          })
        },
      })
      await host.login("user@example.test", "password")
      assert.equal(calls[0], "https://supay.test/api/v1/auth/login")
    }
  } finally {
    if (previousWindow === undefined) delete globalThis.window
    else globalThis.window = previousWindow
  }
})

test("self-hosted host sends session and company headers to the backend", async () => {
  const calls = []
  const host = createSelfHostedHost({
    baseUrl: "http://backend.test:8081",
    fetchImpl: async (url, options) => {
      calls.push({ url: String(url), options })
      const body = calls.length === 1
        ? { accessToken: "session-token", user: { id: "user-1" } }
        : { items: [] }
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    },
  })

  await host.login("user@example.test", "password")
  host.setActiveCompanyId("company-1")
  await host.listApiKeys("company-1")

  assert.equal(calls[0].url, "http://backend.test:8081/v1/auth/login")
  assert.equal(calls[0].options.method, "POST")
  assert.equal(calls[1].url, "http://backend.test:8081/v1/companies/company-1/api-keys")
  assert.equal(calls[1].options.headers.Authorization, "Bearer session-token")
  assert.equal(calls[1].options.headers["X-Company-ID"], "company-1")
})

test("self-hosted host rejects removed preview and reads the v1 SIN catalog", async () => {
  const calls = []
  const host = createSelfHostedHost({
    baseUrl: "http://backend.test:8081",
    fetchImpl: async (url, options) => {
      calls.push({ url: String(url), options })
      const u = String(url)
      const body = u.includes("/catalogs/productos-sin")
        ? { items: [{ codigoProductoSin: 1, codigoActividad: 101010, descripcion: "Producto SIN" }], total: 1, limit: 50, offset: 0 }
        : { total: 100 }
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    },
  })

  assert.throws(() => host.previewInvoice({}), /previsualización/)
  assert.equal(calls.length, 0)

  const sin = await host.listSinProducts("company-1", "test")
  assert.equal(sin.items.length, 1)
  assert.ok(calls[0].url.includes("/v1/companies/company-1/catalogs/productos-sin"))

  assert.throws(() => host.createCustomer({ name: "x" }), /POST \/customers/)
  assert.throws(() => host.createProduct({ name: "x" }), /POST \/products/)
})

test("self-hosted host authenticates downloads and emits without an auxiliary key", async () => {
  const calls = []
  const host = createSelfHostedHost({
    baseUrl: "http://backend.test:8081",
    apiKey: "sup_test_secret",
    fetchImpl: async (url, options) => {
      calls.push({ url: String(url), options })
      if (String(url).endsWith("/pdf")) {
        return new Response(new Uint8Array([37, 80, 68, 70]), {
          status: 200,
          headers: { "Content-Type": "application/pdf" },
        })
      }
      return new Response(JSON.stringify({ id: "invoice-1" }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    },
  })

  const blob = await host.downloadInvoicePdf("invoice-1")
  assert.equal(blob.type, "application/pdf")
  assert.equal(calls[0].options.headers["X-API-Key"], "sup_test_secret")

  await host.emitInvoiceDirect({
    point_of_sale_id: "pos-1",
    customer: { document_type: "CI", document_number: "1", name: "Test" },
    items: [{
      sku: "SKU-1",
      description: "Producto SIN",
      codigo_producto_sin: 1,
      unidad_medida: 58,
      quantity: 1,
      price: 10,
    }],
  })

  assert.equal(calls[1].options.headers["Idempotency-Key"], undefined)
})

test("dashboard critical flow emits, checks, downloads, and annuls with the v1 contract", async () => {
  const calls = []
  const host = createSelfHostedHost({
    baseUrl: "https://api.example.test",
    apiKey: "sup_pilot_secret",
    fetchImpl: async (url, options = {}) => {
      calls.push({ url: String(url), options })
      const path = new URL(String(url)).pathname
      if (path.endsWith("/pdf")) {
        return new Response(new Uint8Array([37, 80, 68, 70, 45]), {
          status: 200,
          headers: { "Content-Type": "application/pdf" },
        })
      }
      if (path.endsWith("/xml")) {
        return new Response("<facturaComputarizadaCompraVenta/>", {
          status: 200,
          headers: { "Content-Type": "application/xml" },
        })
      }
      const body = path.endsWith("/siat-status")
        ? { estado: "VALIDADA" }
        : path.endsWith("/annul")
          ? { id: "invoice-1", status: "CANCELLED" }
          : { id: "invoice-1", status: "ACCEPTED" }
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    },
  })

  await host.emitInvoiceDirect({
    point_of_sale_id: "pos-1",
    customer: { document_type: "CI", document_number: "1", name: "Piloto" },
    items: [{
      sku: "SKU-1",
      description: "Producto piloto",
      codigo_producto_sin: 1,
      unidad_medida: 58,
      quantity: 1,
      price: 10.25,
    }],
  })
  await host.getSiatStatus("invoice-1")
  await host.downloadInvoiceXml("invoice-1")
  await host.downloadInvoicePdf("invoice-1")
  await host.annulInvoice("invoice-1", 90)

  assert.deepEqual(calls.map((call) => new URL(call.url).pathname), [
    "/v1/invoices/emit",
    "/v1/invoices/invoice-1/siat-status",
    "/v1/invoices/invoice-1/xml",
    "/v1/invoices/invoice-1/pdf",
    "/v1/invoices/invoice-1/annul",
  ])
  assert.equal(calls[0].options.headers["Idempotency-Key"], undefined)
  assert.equal(calls[4].options.body, JSON.stringify({ codigoMotivo: 90 }))
  for (const call of calls) {
    assert.equal(call.options.headers["X-API-Key"], "sup_pilot_secret")
  }
})

test("v1 credentials take precedence and logout removes every credential", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test", apiKey: "old-company-key", fetchImpl: async (url, options) => {
    calls.push({ url: String(url), options })
    return Response.json(String(url).endsWith("/login") ? { accessToken: "human-session", user: { id: "u" } } : { items: [] })
  } })
  await host.login("admin@test.invalid", "test")
  host.setActiveCompanyId("company-2")
  await host.listBranches("company-2")
  assert.equal(calls[1].options.headers.Authorization, "Bearer human-session")
  assert.equal(calls[1].options.headers["X-API-Key"], undefined)
  assert.equal(new URL(calls[1].url).searchParams.get("companyId"), "company-2")
  assert.equal(calls[1].options.cache, "no-store")
  assert.equal(calls[1].options.redirect, "error")
  host.logout()
  await host.listMyCompanies()
  assert.equal(host.getApiKey(), "")
  assert.equal(host.getActiveCompanyId(), "")
  assert.equal(calls[2].options.headers.Authorization, undefined)
})

test("v1 serializes nested invoice fields while preserving arbitrary fiscal data", async () => {
  let payload
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (_url, options) => {
    payload = JSON.parse(options.body)
    return Response.json({ id: "invoice-1", posId: "p", issueDate: "2026-10-10", siatMensajes: [{ codigo: 1, descripcion: "OK" }] })
  } })
  const invoice = await host.emitInvoiceDirect({
    point_of_sale_id: "p", invoice_type: "sale", customer: { document_type: "ci", document_number: "123", name: "Ada" },
    items: [{ sku: "s", description: "Item", codigo_producto_sin: 1, unidad_medida: 58, price: 5, quantity: 1, data: { codigo_especial: "unchanged" } }],
    data: { campoFiscal: 1, campo_especial: 2 }, payment: { method_code: 1, currency_code: 1, exchange_rate: 1 },
  })
  assert.equal(payload.posId, "p")
  assert.equal(payload.customer.documentType, "ci")
  assert.equal(payload.items[0].codigoProductoSin, 1)
  assert.deepEqual(payload.items[0].data, { codigo_especial: "unchanged" })
  assert.deepEqual(payload.data, { campoFiscal: 1, campo_especial: 2 })
  assert.deepEqual(payload.payment, { methodCode: 1, currencyCode: 1, exchangeRate: 1 })
  assert.equal(invoice.point_of_sale_id, "p")
  assert.deepEqual(invoice.siat_mensajes, [{ codigo: 1, descripcion: "OK" }])
})

test("company invoice overview delegates filtering and paging to one authenticated server request", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (url, options) => {
    const parsed = new URL(url)
    calls.push(parsed)
    assert.equal(parsed.pathname, "/v1/invoices")
    assert.equal(parsed.searchParams.get("posId"), null)
    assert.equal(parsed.searchParams.get("status"), "OFFLINE,ACCEPTED")
    assert.equal(parsed.searchParams.get("q"), "ada")
    assert.equal(parsed.searchParams.get("from"), "2026-10-01T04:00:00.000Z")
    assert.equal(parsed.searchParams.get("to"), "2026-10-11T03:59:59.999Z")
    assert.equal(parsed.searchParams.get("limit"), "1")
    assert.equal(parsed.searchParams.get("offset"), "0")
    assert.equal(options.headers["X-Company-ID"], "c")
    return Response.json({ items: [{ id: "p2-0", posId: "p2", invoiceNumber: 1, issueDate: "2026-10-10", status: "OFFLINE", customer: { name: "Ada" }, total: 10 }], total: 2, limit: 1, offset: 0 })
  } })
  host.setActiveCompanyId("c")
  const result = await host.listInvoices({ status: ["OFFLINE", "ACCEPTED"], q: "ada", from: "2026-10-01", to: "2026-10-10", limit: 1, offset: 0 })
  assert.equal(result.total, 2)
  assert.equal(result.items[0].id, "p2-0")
  assert.equal(calls.length, 1)
})

test("v1 SIAT routes use batch IDs, surface partial failures and submit purchases metadata", async () => {
  const calls = []
  let fail = false
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (url, options) => {
    calls.push({ path: new URL(url).pathname, options })
    return Response.json({ batches: [{ batchId: "internal-batch", invoiceIds: ["i"], ...(fail ? { error: "SIAT down" } : {}) }], response: { codigoRecepcion: "receipt", transaccion: true } })
  } })
  const sent = await host.enviarPaquete("p", { invoice_ids: ["i"] })
  assert.deepEqual(sent.batch_ids, ["internal-batch"])
  assert.equal(sent.reception_code, "receipt")
  await host.validarPaquete(sent.batch_ids[0])
  await host.sincronizar("p")
  await host.registrarEventoSignificativo("p", { codigoMotivoEvento: 1 })
  await host.enviarMasiva("p", { invoice_ids: ["i"] })
  await host.validarMasiva("internal-batch")
  const purchase = { descripcion: "Octubre", tipo_compra: 1, archivo: "base64", hash_archivo: "sha256", cantidad_facturas: 1, gestion: 2026, periodo: 10, fecha_envio: "2026-10-10T00:00:00Z" }
  await host.enviarCompras("p", purchase)
  assert.deepEqual(calls.map(c => c.path), ["/v1/siat/packages/p", "/v1/siat/packages/internal-batch/validate", "/v1/siat/sync/p", "/v1/siat/events/p", "/v1/siat/bulk/p", "/v1/siat/bulk/internal-batch/validate", "/v1/siat/purchases/p"])
  assert.deepEqual(JSON.parse(calls[0].options.body), { invoiceIds: ["i"] })
  assert.equal(JSON.parse(calls[6].options.body).hashArchivo, "sha256")
  assert.equal(JSON.parse(calls[6].options.body).invoiceIds, undefined)
  fail = true
  await assert.rejects(host.enviarPaquete("p", { invoice_ids: ["i"] }), { code: "SIAT_REJECTED" })
})

test("API errors retain field, corrective action and existing invoice identity", async () => {
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async () => Response.json({ error: {
    code: "SIAT_UNAVAILABLE", message: "No se pudo emitir", field: "items[].sku", accion: "Consulte la factura", invoiceId: "created-invoice", sugerencias: ["No duplicar"],
  } }, { status: 503 }) })
  await assert.rejects(host.getInvoice("i"), error => error.code === "SIAT_UNAVAILABLE" && error.invoiceId === "created-invoice" && error.field === "items[].sku" && error.action === "Consulte la factura")
})

test("standard problem preserves diagnosis, observations and request reference for UI and support", async () => {
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async () => Response.json({ error: {
    code: "SIAT_REJECTED", reason: "SIAT_SYNC_REJECTED", operation: "actividades", message: "No se pudo sincronizar actividades",
    requestId: "trace-42", retryable: false, accion: "Revise el CUIS", sugerencias: ["Compruebe el ambiente"], details: [{ code: 914, message: "CUFD inválido" }],
  } }, { status: 422 }) })
  await assert.rejects(host.getInvoice("i"), error => {
    assert.equal(error.summary, "No se pudo sincronizar actividades")
    assert.equal(error.requestId, "trace-42")
    assert.equal(error.reason, "SIAT_SYNC_REJECTED")
    assert.equal(error.retryable, false)
    assert.deepEqual(error.observations, [{ code: 914, message: "CUFD inválido" }])
    for (const text of ["[914] CUFD inválido", "Revise el CUIS", "Compruebe el ambiente", "trace-42", "actividades"]) assert.ok(error.message.includes(text))
    return true
  })
})

test("non-JSON proxy failures retain the request reference without showing the HTML response", async () => {
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async () => new Response("<html>private upstream error</html>", { status: 502, headers: { "X-Request-ID": "proxy-42" } }) })
  await assert.rejects(host.getInvoice("i"), error => error.status === 502 && error.requestId === "proxy-42" && error.message.includes("HTTP 502") && !error.message.includes("private upstream"))
})

test("HTTP 200 partial sync failure preserves each operation problem instead of discarding its cause", async () => {
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async () => Response.json({ success: false, requestId: "sync-42", errors: [
    { operation: "actividades", error: "legacy", problem: { code: "SIAT_REJECTED", reason: "SIAT_SYNC_REJECTED", operation: "actividades", message: "El SIN no informó el motivo", accion: "Verifique el CUIS", requestId: "sync-42" } },
    { operation: "productosServicios", error: "Catálogo de productos rechazado" },
  ] }) })
  await assert.rejects(host.sincronizar("pos-1"), error => error.requestId === "sync-42" && error.message.includes("El SIN no informó el motivo") && error.message.includes("productosServicios") && error.message.includes("Verifique el CUIS") && !error.message.includes("legacy"))
})

test("catalogs and certificates use camelCase responses and multipart stays intact", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (url, options) => {
    calls.push({ path: new URL(url).pathname, options })
    if (String(url).endsWith("/sectors")) return Response.json([{ codigo: 24, nombre: "Nota", layout: "nota_credito_debito", camposDatosSector: [{ json: "referencia", etiqueta: "Referencia", requerido: true, tipo: "string" }] }])
    if (String(url).includes("certificates")) return Response.json({ data: { id: "cert", isActive: true, notAfter: "2027-01-01" } })
    return Response.json({ items: [{ codigoCaeb: "620100", descripcion: "Servicios" }] })
  } })
  const activities = await host.listEconomicActivities("c")
  assert.equal(activities[0].codigo_caeb, "620100")
  const sectors = await host.listSectores("c")
  assert.equal(sectors[0].label, "Nota")
  assert.equal(sectors[0].campos[0].clave, "referencia")
  const cert = await host.uploadCertificate("c", { file: new File(["certificate"], "test.p12"), password: "private" })
  assert.equal(cert.is_active, true)
  assert.equal(calls[2].options.headers["Content-Type"], undefined)
  assert.equal(calls[2].options.body.get("p12_password"), "private")
  assert.equal(calls[2].options.body.get("p12_file").name, "test.p12")
})

test("administrative adapter covers company, POS, branch, certificates, catalog and SIAT resources", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async (url, options) => {
    calls.push(`${options.method} ${new URL(url).pathname}`)
    return Response.json({ items: [], data: { id: "cert" } })
  } })
  await host.getCompanyByNit("123456")
  await host.createMyCompany({ nit: "123456", business_name: "Demo" })
  await host.updateCompany("c", { business_name: "New" })
  await host.deleteCompany("c")
  await host.getBranch("b")
  await host.createBranch({ company_id: "c", name: "Central", codigo_sucursal: 0 })
  await host.updateBranch("b", { name: "Central" })
  await host.deleteBranch("b")
  await host.listPointsOfSale("c")
  await host.getPointOfSale("p")
  await host.createPointOfSale({ branch_id: "b", description: "Main" })
  await host.updatePointOfSale("p", { is_active: false })
  await host.deletePointOfSale("p")
  await host.listCustomers("c")
  await host.getCustomer("customer")
  await host.listCertificates("c")
  await host.getActiveCertificate("c")
  await host.updateCertificate("c", "cert", { file: new File(["certificate"], "renewal.p12"), password: "private" })
  await host.revokeCertificate("c", "cert")
  await host.getCompanyActivities("c")
  await host.getCompanyCatalog("c", "metodos-pago")
  await host.getSectorProfile(24)
  await host.getSiatCatalog("unidadMedida")
  await host.setupPointOfSale("p")
  await host.requestCuis("p")
  await host.requestCufd("p")
  await host.signXml("p", "<factura/>")
  await host.emitAdjustment("p", { tipoNota: 1 })
  assert.deepEqual(calls, [
    "GET /v1/companies", "POST /v1/auth/companies", "PATCH /v1/companies/c", "DELETE /v1/companies/c",
    "GET /v1/branches/b", "POST /v1/branches", "PUT /v1/branches/b", "DELETE /v1/branches/b",
    "GET /v1/pos", "GET /v1/pos/p", "POST /v1/pos", "PATCH /v1/pos/p", "DELETE /v1/pos/p",
    "GET /v1/customers", "GET /v1/customers/customer", "GET /v1/companies/c/certificates", "GET /v1/companies/c/certificates/active", "PATCH /v1/companies/c/certificates/cert", "DELETE /v1/companies/c/certificates/cert",
    "GET /v1/companies/c/actividades-economicas", "GET /v1/companies/c/catalogs/metodos-pago", "GET /v1/catalogs/perfiles-documento-sector/24", "GET /v1/siat/catalogs/unidadMedida",
    "POST /v1/siat/setup/p", "POST /v1/siat/cuis/p", "POST /v1/siat/cufd/p", "POST /v1/siat/sign/p", "POST /v1/siat/adjustments/p",
  ])
  const before = calls.length
  assert.throws(() => host.bootstrapCompany({}), /Creá la empresa/)
  assert.throws(() => host.createDraft({}), /emite directamente/)
  assert.throws(() => host.emitInvoice("i"), /estado SIAT/)
  assert.equal(calls.length, before)
})

test("browser credentials stay in session storage and legacy persistent secrets are removed", async () => {
  const previous = { window: globalThis.window, localStorage: globalThis.localStorage, sessionStorage: globalThis.sessionStorage }
  const storage = () => {
    const values = new Map()
    return { getItem: key => values.get(key) ?? null, setItem: (key, value) => values.set(key, value), removeItem: key => values.delete(key) }
  }
  globalThis.localStorage = storage()
  globalThis.sessionStorage = storage()
  globalThis.window = { location: { origin: "https://panel.test" } }
  localStorage.setItem("supay_api_key", "legacy-key")
  localStorage.setItem("supay_access_token", "legacy-token")
  try {
    const module = await server.ssrLoadModule(new URL("../../packages/dashboard/src/hosts/self-hosted.ts?browser-storage", import.meta.url).pathname + "?browser-storage")
    const host = module.createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async () => Response.json({ accessToken: "session-only", user: { id: "u" } }) })
    assert.equal(localStorage.getItem("supay_api_key"), null)
    assert.equal(localStorage.getItem("supay_access_token"), null)
    await host.login("user@test.invalid", "password")
    assert.equal(sessionStorage.getItem("supay_access_token"), "session-only")
    assert.equal(localStorage.getItem("supay_access_token"), null)
    host.logout()
    assert.equal(sessionStorage.getItem("supay_access_token"), null)
  } finally {
    for (const [key, value] of Object.entries(previous)) {
      if (value === undefined) delete globalThis[key]
      else globalThis[key] = value
    }
  }
})

test("date filters follow Bolivia days and failed synchronization is never reported as successful", async () => {
  let requested
  const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async url => {
    requested = new URL(url)
    if (requested.pathname.includes("/sync/")) return Response.json({ success: false, errors: [{ operation: "catalog", error: "No disponible" }] })
    return Response.json({ items: [], total: 0 })
  } })
  await host.listInvoices({ point_of_sale_id: "p", from: "2026-10-10", to: "2026-10-10" })
  assert.equal(requested.searchParams.get("from"), "2026-10-10T04:00:00.000Z")
  assert.equal(requested.searchParams.get("to"), "2026-10-11T03:59:59.999Z")
  await assert.rejects(host.sincronizar("p"), { code: "SIAT_REJECTED" })
})

test("SIAT validation only confirms acceptance for 908 and preserves pending and observed responses", async () => {
  for (const [code, confirmed, status] of [[901, true, "SENT"], [904, false, "SENT"], [908, true, "ACCEPTED"], [908, false, "SENT"]]) {
    const host = createSelfHostedHost({ baseUrl: "https://api.test", fetchImpl: async () => Response.json({
      response: { codigo_estado: code, transaccion: confirmed }, batches: [{ batch_id: "internal-batch-id", status }],
    }) })
    const result = await host.validarPaquete("internal-batch-id")
    assert.equal(result.ok, code === 908 && confirmed)
    assert.equal(result.siat_code, code)
    assert.equal(result.status, status)
    assert.equal(result.message.includes("Aceptación confirmada"), code === 908 && confirmed)
  }
})

test("audit queries paginate and filter persisted batches and events using the authenticated host", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test", apiKey: "test-api-key", fetchImpl: async (url, options) => {
    calls.push({ url: new URL(url), options })
    return Response.json({ items: [{ posId: "pos-1", receptionCode: "receipt", lastSiatCode: 908 }], total: 1, limit: 20, offset: 20 })
  } })
  const data = await host.listBatchAudit({ point_of_sale_id: "pos-1", event_id: "event-1", status: "ACCEPTED", limit: 20, offset: 20 })
  assert.equal(calls[0].url.pathname, "/v1/siat/batches")
  assert.equal(calls[0].url.searchParams.get("posId"), "pos-1")
  assert.equal(calls[0].url.searchParams.get("eventId"), "event-1")
  assert.equal(calls[0].url.searchParams.get("offset"), "20")
  assert.equal(calls[0].options.headers["X-API-Key"], "test-api-key")
  assert.equal(data.items[0].point_of_sale_id, "pos-1")
  assert.equal(data.items[0].last_siat_code, 908)
  await host.listContingencyAudit({ status: "REGISTERED" })
  assert.equal(calls[1].url.pathname, "/v1/siat/contingencies")
})

test("API monitoring host preserves tenant auth and maps usage, key filters and request metadata", async () => {
  const calls = []
  const host = createSelfHostedHost({ baseUrl: "https://api.test/proxy", apiKey: "sup_test_x_secret", fetchImpl: async (url, init) => {
    calls.push({ url: new URL(url), init })
    return calls.length === 1 ? Response.json({ totals: { requests: 2, p95Ms: 24 }, series: [{ at: "2026-10-19T00:00:00Z", requests: 2, errors: 0, p50Ms: 12, p95Ms: 24 }], invoiceStatuses: [{ status: "ACCEPTED", count: 1 }], recordedSince: "2026-10-19T00:00:00Z" })
      : Response.json({ items: [{ requestId: "req-test", apiKeyId: "key-1", resourceId: "invoice-1", durationMs: 24 }], total: 1 })
  } })
  assert.equal(host.getAPIBaseUrl(), "https://api.test/proxy/v1")
  const usage = await host.getAPIUsage({ range: "7d", key_id: "key-1" })
  assert.equal(usage.totals.p95_ms, 24)
  assert.equal(usage.series[0].p95_ms, 24)
  assert.equal(usage.invoice_statuses[0].count, 1)
  assert.equal(calls[0].url.pathname, "/proxy/v1/api/usage")
  assert.equal(calls[0].url.searchParams.get("keyId"), "key-1")
  assert.equal(calls[0].init.headers["X-API-Key"], "sup_test_x_secret")
  const requests = await host.listAPIRequests({ range: "7d", key_id: "key-1", status: "4xx", method: "POST", q: "invoice-1", limit: 25, offset: 25 })
  assert.equal(requests.items[0].request_id, "req-test")
  assert.equal(requests.items[0].api_key_id, "key-1")
  assert.equal(calls[1].url.searchParams.get("offset"), "25")
  assert.equal(calls[1].url.searchParams.get("q"), "invoice-1")
  assert.equal(calls[1].url.searchParams.get("status"), "4xx")
})

test("invoice list fetches one bounded server page even for a large workspace history", async () => {
  const calls = []
  const host = createSelfHostedHost({
    baseUrl: "https://api.test",
    fetchImpl: async (url) => {
      const request = new URL(url)
      calls.push(request)
      assert.ok(calls.length <= 3, "client is walking the entire invoice history")
      if (request.pathname.endsWith("/pos")) return Response.json({ items: [{ id: "pos-a" }], total: 1 })
      return Response.json({ items: [{ id: "invoice-40", invoiceNumber: 40, status: "PENDING", issueDate: "2026-11-07T12:00:00Z" }], total: 500000, limit: 5, offset: 40 })
    },
  })
  host.setActiveCompanyId("workspace-live")
  const page = await host.listInvoices({ status: ["PENDING", "SENDING"], q: "Cliente", limit: 5, offset: 40 })
  assert.equal(calls.length, 1, "one list request must never enumerate POS or historical pages")
  assert.equal(calls[0].pathname, "/v1/invoices")
  assert.equal(calls[0].searchParams.get("status"), "PENDING,SENDING")
  assert.equal(calls[0].searchParams.get("q"), "Cliente")
  assert.equal(calls[0].searchParams.get("limit"), "5")
  assert.equal(calls[0].searchParams.get("offset"), "40")
  assert.equal(page.total, 500000)
  assert.equal(page.items.length, 1)
})
