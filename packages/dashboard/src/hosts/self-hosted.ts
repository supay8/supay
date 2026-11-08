import { parseApiProblem } from "../lib/api-errors"
import type {
    APIUsageOverview,
    APIRequest,
    Branch,
    BatchAudit,
    BatchAuditDetail,
    ContingencyAudit,
    ContingencyAuditDetail,
    OperationAuditParams,
    CatalogReadiness,
    Company,
    Customer,
    EmissionBootstrap,
    EventContext,
    Invoice,
    InvoiceListParams,
    Paginated,
    PointOfSale,
    Product,
    SectorInfo,
    SectorPerfil,
    SiatOperationResult,
    SinProduct,
    V1InvoiceInput,
} from "../lib/types"
import { HostError, type AuthResult, type AuthUser, type CreateMyCompanyInput, type DashboardHost, type UserCompany } from "../host"

type QueryParams = Record<string, string | number | boolean | undefined>

const STORAGE_KEYS = {
    API_KEY: "supay_api_key",
    COMPANY_ID: "supay_company_id",
    ACCESS_TOKEN: "supay_access_token",
} as const

/** Prefijo del contrato público estable. Todo el dashboard debe usar /v1. */
const API_V1 = "/v1"
/** Puerto por defecto del backend (config PORT=8081). */
const DEFAULT_BASE_URL = "http://localhost:8081"

const isBrowser = typeof window !== "undefined"

function getStorage(key: string): string {
    if (!isBrowser) return ""
    try {
        const storage = key === STORAGE_KEYS.COMPANY_ID ? localStorage : sessionStorage
        if (key !== STORAGE_KEYS.COMPANY_ID) localStorage.removeItem(key)
        return storage.getItem(key) ?? ""
    } catch { return "" }
}

function setStorage(key: string, value: string): void {
    if (!isBrowser) return
    try {
        const storage = key === STORAGE_KEYS.COMPANY_ID ? localStorage : sessionStorage
        if (value) storage.setItem(key, value)
        else storage.removeItem(key)
        if (key !== STORAGE_KEYS.COMPANY_ID) localStorage.removeItem(key)
    } catch { /* In-memory authentication still works when storage is disabled. */ }
}

function buildUrl(baseUrl: string, path: string, query?: QueryParams): string {
    // Preserve a reverse-proxy prefix and resolve relative bases in the browser.
    const origin = typeof window === "undefined" ? undefined : window.location.origin
    const url = new URL(`${baseUrl.replace(/\/$/, "")}/${path.replace(/^\//, "")}`, origin)
    if (query) {
        for (const [key, value] of Object.entries(query)) {
            if (value !== undefined && value !== "") {
                url.searchParams.set(key, String(value))
            }
        }
    }
    return url.toString()
}

/** The shared UI model remains snake_case for Cloud hosts; v1 is camelCase. */
const wireNames: Record<string, string> = {
    point_of_sale_id: "posId", point_of_sale: "pos",
}
function toWire(value: unknown): unknown {
    if (Array.isArray(value)) return value.map(toWire)
    if (!value || typeof value !== "object") return value
    return Object.fromEntries(Object.entries(value).map(([key, val]) => [
        wireNames[key] ?? key.replace(/_([a-z])/g, (_, c: string) => c.toUpperCase()),
        key === "data" || key === "sector_data" ? val : toWire(val),
    ]))
}
function fromWire(value: unknown): unknown {
    if (Array.isArray(value)) return value.map(fromWire)
    if (!value || typeof value !== "object") return value
    return Object.fromEntries(Object.entries(value).map(([key, val]) => [
        key === "posId" ? "point_of_sale_id" : key === "pos" ? "point_of_sale"
            : key.replace(/[A-Z]/g, c => `_${c.toLowerCase()}`),
        key === "sectorData" ? val : fromWire(val),
    ]))
}

async function toHostError(response: Response): Promise<HostError> {
    let body: unknown
    try { body = await response.json() } catch { /* proxy/offline response without JSON */ }
    return parseApiProblem(response.status, body, response.headers.get("X-Request-ID"))
}

interface RequestOptions {
    method?: string
    body?: unknown
    form?: FormData
    query?: QueryParams
    requireAuth?: boolean
}

/**
 * ApiClient — Adapter sobre fetch con una sola responsabilidad: transporte.
 * Centraliza baseUrl, headers de tenant (X-API-Key / Bearer + X-Company-ID),
 * prefijo /v1 y mapeo de errores al envelope {error:{code,message}}.
 * Patrón Builder: los callers componen path + query + body sin concatenar strings.
 */
class ApiClient {
    private readonly baseUrl: string
    private readonly getAuth: () => { apiKey: string; accessToken: string; companyId: string }
    private readonly fetchImpl: typeof fetch

    constructor(
        baseUrl: string,
        getAuth: () => { apiKey: string; accessToken: string; companyId: string },
        fetchImpl: typeof fetch,
    ) {
        this.baseUrl = baseUrl
        this.getAuth = getAuth
        this.fetchImpl = fetchImpl
    }

    private async send(path: string, opts: RequestOptions = {}): Promise<Response> {
        const { apiKey, accessToken, companyId } = this.getAuth()
        const headers: Record<string, string> = {}

        if (opts.body !== undefined) {
            headers["Content-Type"] = "application/json"
        }
        if (opts.requireAuth !== false) {
            if (accessToken) headers["Authorization"] = `Bearer ${accessToken}`
            else if (apiKey) headers["X-API-Key"] = apiKey
            if (companyId) headers["X-Company-ID"] = companyId
        }

        let response: Response
        try {
            response = await this.fetchImpl(buildUrl(this.baseUrl, path, toWire(opts.query) as QueryParams | undefined), {
            method: opts.method ?? (opts.form ? "POST" : "GET"),
            cache: "no-store",
            credentials: "omit",
            redirect: "error",
            referrerPolicy: "no-referrer",
            headers,
            body: opts.form ?? (opts.body !== undefined ? JSON.stringify(toWire(opts.body)) : undefined),
        })

        } catch {
            throw new HostError(0, "NETWORK_ERROR", "No se pudo contactar la API. Si enviaste una operación fiscal, consultá su estado antes de repetirla.")
        }

        if (response.status === 401 && this.getAuth().accessToken === accessToken && typeof window !== "undefined") {
          const isAuthAttempt = path.includes("/auth/login") || path.includes("/auth/signup")
          if (!isAuthAttempt && opts.requireAuth !== false) {
            window.dispatchEvent(new CustomEvent("supay:unauthorized"))
          }
        }
        if (!response.ok) throw await toHostError(response)
        return response
    }

    async request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
        const response = await this.send(path, opts)
        if (response.status === 204) return undefined as T
        const text = await response.text()
        if (!text) return undefined as T
        try { return fromWire(JSON.parse(text)) as T }
        catch { throw new HostError(502, "INVALID_RESPONSE", "La API devolvió una respuesta inválida. Revisá la URL y la configuración del proxy.") }
    }

    async requestBlob(path: string, opts: RequestOptions = {}): Promise<Blob> {
        return (await this.send(path, opts)).blob()
    }
}

function unwrapItems<T>(res: Paginated<T> | { items?: T[] } | T[]): T[] {
    if (Array.isArray(res)) return res
    if (res && typeof res === "object" && "items" in res && Array.isArray((res as { items?: T[] }).items)) {
        return (res as { items: T[] }).items
    }
    return []
}

function toPaginated<T>(res: Paginated<T> | { items?: T[] } | T[] | { data?: T[] }): Paginated<T> {
    if (res && typeof res === "object" && "items" in res && Array.isArray((res as { items: T[] }).items)) {
        return res as Paginated<T>
    }
    if (res && typeof res === "object" && "data" in res && Array.isArray((res as { data: T[] }).data)) {
        const items = (res as { data: T[] }).data ?? []
        return { items, total: items.length, limit: items.length, offset: 0 }
    }
    const items = unwrapItems(res as Paginated<T>)
    return { items, total: items.length, limit: items.length, offset: 0 }
}

function notSupported(feature: string): HostError {
    return new HostError(
        405,
        "NOT_SUPPORTED",
        `${feature} no existe en el backend: el contrato real usa catálogos SIAT sincronizados.`,
    )
}

export interface SelfHostedHostOptions {
    baseUrl?: string
    apiKey?: string
    fetchImpl?: typeof fetch
}

/**
 * Factory del host self-hosted (patrón Factory + Strategy vía DashboardHost).
 * Todos los paths usan el contrato estable /v1.
 */
export function createSelfHostedHost(options: SelfHostedHostOptions = {}): DashboardHost {
    const baseUrl = options.baseUrl ?? DEFAULT_BASE_URL
    // `fetch` nativo exige el receptor `window`; al extraerlo sin bindear el
    // navegador lanza "Illegal invocation". Se envuelve en arrow function.
    const fetchImpl: typeof fetch =
        options.fetchImpl ?? ((url, init) => fetch(url, init))

    let apiKey = options.apiKey ?? getStorage(STORAGE_KEYS.API_KEY)
    let accessToken = getStorage(STORAGE_KEYS.ACCESS_TOKEN)
    let activeCompanyId = getStorage(STORAGE_KEYS.COMPANY_ID)

    const setApiKey = (key: string) => { apiKey = key; setStorage(STORAGE_KEYS.API_KEY, key) }
    const setAccessToken = (token: string) => { accessToken = token; setStorage(STORAGE_KEYS.ACCESS_TOKEN, token) }
    const setActiveCompanyId = (id: string) => { activeCompanyId = id; setStorage(STORAGE_KEYS.COMPANY_ID, id) }

    const client = new ApiClient(
        baseUrl,
        () => ({ apiKey, accessToken, companyId: activeCompanyId }),
        fetchImpl,
    )
    const v1 = (path: string) => `${API_V1}${path}`
    const request = <T>(path: string, opts?: RequestOptions) => client.request<T>(v1(path), { ...opts, requireAuth: true })
    const requestPublic = <T>(path: string, opts?: RequestOptions) => client.request<T>(v1(path), { ...opts, requireAuth: false })
    const requestForm = <T>(path: string, form: FormData) => client.request<T>(v1(path), { form, requireAuth: true })
    const requestBlob = (path: string) => client.requestBlob(v1(path), { requireAuth: true })

    const siatResult = (raw: unknown): SiatOperationResult => {
        const r = (raw && typeof raw === "object" ? raw : {}) as Record<string, unknown>
        const response = (r.response ?? r) as Record<string, unknown>
        const batches = (Array.isArray(r.batches) ? r.batches : []) as Record<string, unknown>[]
        const failed = batches.filter(b => b.error || (b.response as Record<string, unknown> | undefined)?.transaccion === false)
        if (response.transaccion === false || response.success === false || (Array.isArray(r.errors) && r.errors.length > 0) || failed.length) {
            const errors = (Array.isArray(r.errors) ? r.errors : []).filter(e => e !== null && typeof e === "object") as Record<string, unknown>[]
            const problems = errors.map(e => parseApiProblem(422, e.problem ?? {
                code: "SIAT_REJECTED", message: typeof e.error === "string" ? e.error : "Operación no completada", operation: e.operation,
            }))
            const observations: { code?: number; message: string }[] = problems.map(p => ({ message: p.message }))
            const serviceMessages = response.mensajes ?? response.details
            if (Array.isArray(serviceMessages)) for (const value of serviceMessages) {
                if (!value || typeof value !== "object") continue
                const m = value as Record<string, unknown>
                const message = m.descripcion ?? m.message
                const code = m.codigo ?? m.code
                if (typeof message === "string") observations.push({code: typeof code === "number" ? code : undefined, message})
            }
            for (const b of failed) {
                const result = (b.response ?? {}) as Record<string, unknown>
                const messages = (result.mensajes ?? result.details) as unknown
                if (Array.isArray(messages)) for (const value of messages) {
                    if (!value || typeof value !== "object") continue
                    const m = value as Record<string, unknown>
                    observations.push({ message: `[${m.codigo ?? m.code ?? "SIAT"}] ${m.descripcion ?? m.message ?? "Lote rechazado"}` })
                }
            }
            throw new HostError(422, "SIAT_REJECTED", failed.length
                ? `${failed.length} lote(s) con errores. Revisá el estado de las facturas antes de reenviar.`
                : "El SIAT no completó la operación.", undefined, {
                    observations, requestId: typeof r.request_id === "string" ? r.request_id : undefined,
                    action: "Revise las observaciones de cada operación antes de volver a enviarla.", retryable: false,
                })
        }
        return {
            ok: true,
            batch_ids: batches.map(b => b.batch_id).filter((id): id is string => typeof id === "string"),
            reception_code: (response.reception_code ?? response.codigo_recepcion ?? null) as string | null,
            message: typeof response.message === "string" ? response.message : undefined,
            raw: r,
        }
    }

    const auditQuery = (params: OperationAuditParams): QueryParams => ({
        posId: params.point_of_sale_id, eventId: params.event_id, type: params.type,
        status: params.status, q: params.q, limit: params.limit, offset: params.offset,
    })
    const validationResult = (raw: unknown): SiatOperationResult => {
        const r = raw as Record<string, unknown>
        const response = (r.response ?? {}) as Record<string, unknown>
        const batch = ((r.batches ?? []) as Record<string, unknown>[])[0]
        const code = Number(response.codigo_estado ?? 0)
        const accepted = batch?.status === "ACCEPTED" && code === 908 && response.transaccion === true
        return { ok: accepted, status: String(batch?.status ?? ""), siat_code: code,
            batch_ids: batch ? [String(batch.batch_id)] : [], raw: r,
            message: accepted ? "Aceptación confirmada por el SIAT (908)" : code === 901 ? "El SIAT sigue procesando el lote (901). Consultá nuevamente más tarde."
                : code === 904 ? "El SIAT devolvió observaciones (904). Revisá el detalle antes de tomar otra acción."
                : code === 902 ? "El SIAT rechazó el lote (902). Revisá sus observaciones."
                : `Respuesta SIAT ${code}: revisá el historial y los mensajes de la consulta.` }
    }

    return {
        // Auth (sesión humana, JWT Bearer)
        signup: async (name: string, email: string, password: string) => {
            const result = await requestPublic<AuthResult>("/auth/signup", {
                method: "POST",
                body: { name, email, password },
            })
            setAccessToken(result.access_token)
            return result
        },
        login: async (email: string, password: string) => {
            const result = await requestPublic<AuthResult>("/auth/login", {
                method: "POST",
                body: { email, password },
            })
            setAccessToken(result.access_token)
            return result
        },
        getCurrentUser: () => request<AuthUser>("/auth/me"),
        listMyCompanies: async () => {
            const res = await request<Paginated<UserCompany>>("/auth/companies")
            return res.items ?? []
        },
        createMyCompany: (payload: CreateMyCompanyInput) =>
            request<Company>("/auth/companies", { method: "POST", body: payload }),
        logout: () => {
            setAccessToken("")
            setApiKey("")
            setActiveCompanyId("")
        },

        // Company
        createWorkspace: (id, payload) => request<Company>(`/companies/${encodeURIComponent(id)}/workspaces`, { method: "POST", body: payload }),
        listWorkspaces: id => request<Company[]>(`/companies/${encodeURIComponent(id)}/workspaces`),
        deleteCompany: id => request<void>(`/companies/${encodeURIComponent(id)}`, { method: "DELETE" }),
        getCompanyByNit: (nit) => request<Company>("/companies", { query: { nit } }),
        createCompany: (payload) => request<Company>("/auth/companies", { method: "POST", body: payload }),
        updateCompany: (id, payload) => request<Company>(`/companies/${encodeURIComponent(id)}`, { method: "PATCH", body: payload }),
        setupPointOfSale: async (pointOfSaleId) => {
            const result = await request<Record<string, unknown>>(`/siat/setup/${encodeURIComponent(pointOfSaleId)}`, { method: "POST" })
            siatResult(result)
            return result
        },

        // API Keys
        bootstrapCompany: () => { throw new HostError(405, "NOT_SUPPORTED", "Creá la empresa desde tu cuenta y generá una API key desde Seguridad.") },
        listApiKeys: async (companyId) => {
            const res = await request<import("../host").ApiKeyItem[] | { items: import("../host").ApiKeyItem[] }>(`/companies/${encodeURIComponent(companyId)}/api-keys`)
            return Array.isArray(res) ? res : (res?.items ?? [])
        },
        createApiKey: (companyId, name) => request<import("../host").CreateApiKeyResponse>(`/companies/${encodeURIComponent(companyId)}/api-keys`, { method: "POST", body: { name } }),
        revokeApiKey: (companyId, keyId) => request<void>(`/companies/${encodeURIComponent(companyId)}/api-keys/${encodeURIComponent(keyId)}`, { method: "DELETE" }),

        // Certificates (firma digital .p12 por empresa)
        listCertificates: async (companyId) => {
            const res = await request<import("../host").CertificateItem[] | { data: import("../host").CertificateItem[] }>(`/companies/${encodeURIComponent(companyId)}/certificates`)
            return Array.isArray(res) ? res : (res?.data ?? [])
        },
        getActiveCertificate: async (companyId) => {
            try {
                const res = await request<import("../host").CertificateItem | { data: import("../host").CertificateItem }>(`/companies/${encodeURIComponent(companyId)}/certificates/active`)
                return (res && typeof res === "object" && "data" in res) ? res.data : res
            } catch (e) {
                if (e instanceof HostError && e.status === 404) return null
                throw e
            }
        },
        uploadCertificate: async (companyId, input) => {
            const form = new FormData()
            form.append("p12_file", input.file, input.file.name)
            if (input.name?.trim()) form.append("name", input.name.trim())
            form.append("p12_password", input.password)
            const res = await requestForm<import("../host").CertificateItem | { data: import("../host").CertificateItem }>(`/companies/${encodeURIComponent(companyId)}/certificates`, form)
            return (res && typeof res === "object" && "data" in res) ? res.data : res
        },
        updateCertificate: async (companyId, certId, input) => {
            const form = new FormData()
            form.append("p12_file", input.file, input.file.name)
            form.append("p12_password", input.password)
            if (input.name?.trim()) form.append("name", input.name.trim())
            const result = await request<{ data: import("../host").CertificateItem }>(
                `/companies/${encodeURIComponent(companyId)}/certificates/${encodeURIComponent(certId)}`,
                { method: "PATCH", form },
            )
            return result.data
        },
        revokeCertificate: (companyId, certId) => request<void>(`/companies/${encodeURIComponent(companyId)}/certificates/${encodeURIComponent(certId)}`, { method: "DELETE" }),

        // Branches
        listBranches: (companyId) => request<Paginated<Branch>>("/branches", { query: { company_id: companyId } }),
        getBranch: (id) => request<Branch>(`/branches/${encodeURIComponent(id)}`),
        createBranch: (payload) => request<Branch>("/branches", { method: "POST", body: payload }),
        updateBranch: (id, payload) => request<Branch>(`/branches/${encodeURIComponent(id)}`, { method: "PUT", body: payload }),
        deleteBranch: (id) => request<void>(`/branches/${encodeURIComponent(id)}`, { method: "DELETE" }),

        // Points of sale
        listPointsOfSale: (companyId) => request<Paginated<PointOfSale>>("/pos", { query: { company_id: companyId } }),
        getPointOfSale: (id) => request<PointOfSale>(`/pos/${encodeURIComponent(id)}`),
        createPointOfSale: (payload) => request<PointOfSale>("/pos", { method: "POST", body: payload }),
        updatePointOfSale: (id, payload) => request<PointOfSale>(`/pos/${encodeURIComponent(id)}`, { method: "PATCH", body: payload }),
        deletePointOfSale: (id) => request<void>(`/pos/${encodeURIComponent(id)}`, { method: "DELETE" }),

        // Customers — solo lectura (el backend crea al facturar)
        listCustomers: (companyId) => request<Paginated<Customer>>("/customers", { query: { company_id: companyId } }),
        getCustomer: (id) => request<Customer>(`/customers/${encodeURIComponent(id)}`),
        createCustomer: () => { throw notSupported("POST /customers") },

        // Products — catálogo SIN sincronizado, no CRUD local.
        // listProducts actúa como Adapter: expone SIN con forma Product para
        // no romper combobox existentes; usar listSinProducts para el contrato real.
        listProducts: async (companyId) => {
            const sin = await request<Paginated<SinProduct> | { data?: SinProduct[] } | SinProduct[]>(
                `/companies/${encodeURIComponent(companyId)}/catalogs/productos-sin`,
                { query: { limit: 50 } },
            )
            const items = toPaginated<SinProduct>(sin).items
            const adapted: Product[] = items.map((s, i) => {
                const codigoProductoSin = s.codigo_producto_sin ?? s.codigo
                return {
                    id: s.id ?? `sin-${codigoProductoSin}-${i}`,
                    company_id: companyId,
                    sku: String(codigoProductoSin),
                    name: s.descripcion,
                    active: true,
                    mappings: codigoProductoSin
                        ? [{
                            id: `sin-${codigoProductoSin}`,
                            product_id: s.id ?? `sin-${codigoProductoSin}-${i}`,
                            codigo_producto_sin: codigoProductoSin,
                            codigo_actividad: String(s.codigo_actividad ?? ""),
                            codigo_documento_sector: 1,
                            unidad_medida: 0,
                            is_default: true,
                            active: true,
                            synced_at: new Date(0).toISOString(),
                        }]
                        : [],
                    created_at: new Date(0).toISOString(),
                    updated_at: new Date(0).toISOString(),
                }
            })
            return { items: adapted, total: adapted.length, limit: 50, offset: 0 }
        },
        createProduct: () => { throw notSupported("POST /products") },
        addProductMapping: () => { throw notSupported("POST /products/{id}/mappings") },

        getAPIUsage: (params) => request<APIUsageOverview>("/api/usage", { query: { range: params.range, keyId: params.key_id } }),
        listAPIRequests: (params) => request<Paginated<APIRequest>>("/api/requests", { query: { range: params.range, keyId: params.key_id, status: params.status, method: params.method, q: params.q, limit: params.limit, offset: params.offset } }),
        getAPIBaseUrl: () => buildUrl(baseUrl, API_V1),

        // Invoices (contrato estable /v1)
        listInvoices: async (params: InvoiceListParams) => {
            const query = {
                posId: params.point_of_sale_id,
                status: params.status?.length === 1 ? params.status[0] : undefined,
                from: params.from && new Date(params.from.length === 10 ? `${params.from}T00:00:00-04:00` : params.from).toISOString(),
                to: params.to && new Date(params.to.length === 10 ? `${params.to}T23:59:59.999-04:00` : params.to).toISOString(),
            }
            if (params.point_of_sale_id && !params.q && (params.status?.length ?? 0) <= 1) {
                return request<Paginated<Invoice>>("/invoices", { query: { ...query, limit: params.limit, offset: params.offset } })
            }
            // The backend requires a POS. Aggregate explicitly for company-wide views.
            const points = params.point_of_sale_id ? [{ id: params.point_of_sale_id }]
                : (await request<Paginated<PointOfSale>>("/pos", { query: { companyId: activeCompanyId } })).items
            const groups = await Promise.all(points.map(async pos => {
                const items: Invoice[] = []
                let page: Paginated<Invoice>
                do {
                    page = await request<Paginated<Invoice>>("/invoices", {
                        query: { ...query, posId: pos.id, limit: 100, offset: items.length },
                    })
                    items.push(...page.items)
                } while (page.items.length > 0 && items.length < page.total)
                return items
            }))
            const search = params.q?.trim().toLocaleLowerCase()
            const items = groups.flat().filter(i =>
                (!params.status?.length || params.status.includes(i.status)) &&
                (!search || [i.invoice_number, i.cuf, i.customer?.name, i.customer?.document_number]
                    .some(v => String(v ?? "").toLocaleLowerCase().includes(search)))
            ).sort((a, b) => b.issue_date.localeCompare(a.issue_date))
            const offset = params.offset ?? 0
            const limit = params.limit ?? 20
            return { items: items.slice(offset, offset + limit), total: items.length, limit, offset }
        },
        getInvoice: (id) => request<Invoice>(`/invoices/${encodeURIComponent(id)}`, { query: { include: "pos,cufd" } }),
        listSectores: async () => {
            const result = await request<Record<string, unknown>[] | { data?: Record<string, unknown>[] }>("/invoices/sectors")
            const items = Array.isArray(result) ? result : result.data ?? []
            return items.map(s => ({ ...s, label: s.nombre ?? s.label,
                campos: ((s.campos_datos_sector ?? []) as Record<string, unknown>[]).map(f => ({ ...f, clave: f.json, label: f.etiqueta ?? f.json })),
            })) as unknown as SectorInfo[]
        },
        createDraft: () => { throw new HostError(405, "NOT_SUPPORTED", "La API v1 emite directamente mediante /invoices/emit.") },
        emitInvoice: () => { throw new HostError(405, "NOT_SUPPORTED", "Consultá el estado SIAT de la factura existente antes de una nueva emisión.") },
        previewInvoice: () => { throw new HostError(405, "NOT_SUPPORTED", "La API v1 no ofrece previsualización remota.") },
        emitInvoiceDirect: (payload: V1InvoiceInput) =>
            request<Invoice>("/invoices/emit", { method: "POST", body: payload }),
        annulInvoice: (id, motivoAnulacion) =>
            request<Invoice>(`/invoices/${encodeURIComponent(id)}/annul`, {
                method: "POST",
                body: { codigoMotivo: motivoAnulacion },
            }),
        revertAnnul: (id) => request<Invoice>(`/invoices/${encodeURIComponent(id)}/annul/revert`, { method: "POST" }),
        getSiatStatus: (id) => request<Record<string, unknown>>(`/invoices/${encodeURIComponent(id)}/siat-status`),
        downloadInvoicePdf: (id) => requestBlob(`/invoices/${encodeURIComponent(id)}/pdf`),
        downloadInvoiceXml: (id) => requestBlob(`/invoices/${encodeURIComponent(id)}/xml`),

        getEventContext: (id) => request<EventContext>(`/siat/events/${encodeURIComponent(id)}/context`),
        listBatchAudit: params => request<Paginated<BatchAudit>>("/siat/batches", { query: auditQuery(params) }),
        getBatchAudit: id => request<BatchAuditDetail>(`/siat/batches/${encodeURIComponent(id)}`),
        listContingencyAudit: params => request<Paginated<ContingencyAudit>>("/siat/contingencies", { query: auditQuery(params) }),
        getContingencyAudit: id => request<ContingencyAuditDetail>(`/siat/contingencies/${encodeURIComponent(id)}`),

        // Catálogos sincronizados
        getCompanyActivities: companyId => request<unknown>(`/companies/${encodeURIComponent(companyId)}/actividades-economicas`),
        listEconomicActivities: async companyId => {
            const result = await request<{ items: import("../lib/types").EconomicActivity[] }>(`/companies/${encodeURIComponent(companyId)}/catalogs/actividades-economicas`)
            return result.items ?? []
        },
        getCompanyCatalog: (companyId, slug, query) => request<unknown>(`/companies/${encodeURIComponent(companyId)}/catalogs/${encodeURIComponent(slug)}`, { query }),
        getSectorProfile: code => request<unknown>(`/catalogs/perfiles-documento-sector/${code}`),
        getSiatCatalog: type => request<unknown>(`/siat/catalogs${type ? `/${encodeURIComponent(type)}` : ""}`),
        listSinProducts: async (companyId, query?: string, limit = 50, offset = 0) => {
            const res = await request<Paginated<SinProduct> | { data?: SinProduct[] } | SinProduct[]>(
                `/companies/${encodeURIComponent(companyId)}/catalogs/productos-sin`,
                { query: { q: query, limit, offset } },
            )
            return toPaginated<SinProduct>(res)
        },
        getCatalogReadiness: async (companyId, pointOfSaleId?: string) => {
            const res = await request<CatalogReadiness | { data?: CatalogReadiness }>(
                `/companies/${encodeURIComponent(companyId)}/catalogs/readiness`,
                { query: { point_of_sale_id: pointOfSaleId } },
            )
            if (res && typeof res === "object" && "data" in res && res.data) return res.data as CatalogReadiness
            return res as CatalogReadiness
        },
        getEmissionBootstrap: async (companyId, codigoActividad?: string) => {
            const res = await request<EmissionBootstrap | { data?: EmissionBootstrap }>(
                `/companies/${encodeURIComponent(companyId)}/catalogs/emision-bootstrap`,
                { query: { codigo_actividad: codigoActividad } },
            )
            if (res && typeof res === "object" && "data" in res && res.data) return res.data as EmissionBootstrap
            return res as EmissionBootstrap
        },
        listSectorPerfiles: async () => {
            const result = await request<{ items: Record<string, unknown>[] }>("/catalogs/perfiles-documento-sector")
            return (result.items ?? []).map(item => ({
                codigo: item.codigo_documento_sector as number,
                label: item.nombre as string,
                soportado: item.soportado as boolean,
                campos_datos_sector: ((item.campos_extra ?? []) as Record<string, unknown>[]).map(field => ({
                    clave: field.clave as string, label: field.etiqueta as string,
                    requerido: field.requerido as boolean,
                    tipo: field.tipo as import("../lib/types").SectorFieldInfo["tipo"],
                })),
            })) as SectorPerfil[]
        },

        // Operación SIAT granular
        signXml: async (posId, xml) => siatResult(await request<unknown>(`/siat/sign/${encodeURIComponent(posId)}`, { method: "POST", body: { xml } })),
        emitAdjustment: async (posId, payload) => siatResult(await request<unknown>(`/siat/adjustments/${encodeURIComponent(posId)}`, { method: "POST", body: payload })),
        requestCuis: async (pointOfSaleId) =>
            siatResult(await request<unknown>(`/siat/cuis/${encodeURIComponent(pointOfSaleId)}`, { method: "POST" })),
        requestCufd: async (pointOfSaleId) =>
            siatResult(await request<unknown>(`/siat/cufd/${encodeURIComponent(pointOfSaleId)}`, { method: "POST" })),
        sincronizar: async (pointOfSaleId, operation?: string) =>
            siatResult(await request<unknown>(`/siat/sync/${encodeURIComponent(pointOfSaleId)}`, {
                method: "POST",
                query: { operation },
            })),
        registrarEventoSignificativo: async (pointOfSaleId, payload?: Record<string, unknown>) =>
            siatResult(await request<unknown>(`/siat/events/${encodeURIComponent(pointOfSaleId)}`, {
                method: "POST",
                body: payload ?? {},
            })),
        enviarPaquete: async (pointOfSaleId, input) =>
            siatResult(await request<unknown>(`/siat/packages/${encodeURIComponent(pointOfSaleId)}`, {
                method: "POST",
                body: { invoice_ids: input.invoice_ids },
            })),
        validarPaquete: async (batchId) =>
            validationResult(await request<unknown>(`/siat/packages/${encodeURIComponent(batchId)}/validate`, { method: "POST" })),
        enviarMasiva: async (pointOfSaleId, input) =>
            siatResult(await request<unknown>(`/siat/bulk/${encodeURIComponent(pointOfSaleId)}`, {
                method: "POST",
                body: { invoice_ids: input.invoice_ids },
            })),
        validarMasiva: async (batchId) =>
            validationResult(await request<unknown>(`/siat/bulk/${encodeURIComponent(batchId)}/validate`, { method: "POST" })),
        enviarCompras: async (pointOfSaleId, input) =>
            siatResult(await request<unknown>(`/siat/purchases/${encodeURIComponent(pointOfSaleId)}`, {
                method: "POST",
                body: input,
            })),

        // Exposure state methods
        setApiKey,
        getApiKey: () => apiKey,
        setStoredCompanyId: setActiveCompanyId,
        getStoredCompanyId: () => activeCompanyId,
        setActiveCompanyId,
        getActiveCompanyId: () => activeCompanyId,
    }
}
