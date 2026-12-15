export const INVOICE_STATUSES = [
  "PENDING",
  "SENDING",
  "SENT",
  "ACCEPTED",
  "REJECTED",
  "OBSERVED",
  "OFFLINE",
  "CANCELLED",
] as const

export type InvoiceStatus = (typeof INVOICE_STATUSES)[number]

export type SiatEnvironment = "PILOTO" | "PRODUCCION"

export interface Company {
  sandbox?: boolean
  workspace_account_id?: string
  sandbox_scenario?: "accepted" | "rejected" | "unavailable"
  id: string
  nit: string
  business_name: string
  codigo_sistema?: string
  modalidad?: number
  usuario_siat?: string
  pie_pagina?: string
  certificate_webhook_url?: string
  invoice_email_enabled?: boolean
  token_delegado?: string
  ambiente: SiatEnvironment
  municipio?: string
  direccion?: string
  telefono?: string
  codigo_actividad?: string | null
  created_at: string
  updated_at: string
}

export interface Branch {
  id: string
  company_id: string
  codigo_sucursal: number
  name: string
  address: string
  active: boolean
  created_at: string
}

export interface PointOfSale {
  id: string
  company_id: string
  branch_id?: string | null
  codigo_sucursal: number
  codigo_punto_venta: number
  name?: string | null
  description: string
  cuis?: string | null
  cuis_created_at?: string | null
  is_active: boolean
  siat_code?: number | null
  status?: string
  tipo_punto_venta?: number | null
  siat_transaccion: boolean
  siat_registered_at?: string | null
  siat_error?: string | null
  created_at: string
}

export interface Customer {
  id: string
  company_id: string
  document_type: string
  document_number: string
  complement?: string | null
  name: string
  created_at: string
}

export interface ProductMapping {
  id: string
  product_id: string
  codigo_producto_sin: number
  codigo_actividad: string
  codigo_documento_sector: number
  unidad_medida: number
  is_default: boolean
  active: boolean
  synced_at: string
}

export interface Product {
  id: string
  company_id: string
  sku: string
  name: string
  active: boolean
  mappings?: ProductMapping[]
  created_at: string
  updated_at: string
}

export interface InvoiceItem {
  id: string
  invoice_id: string
  product_id?: string | null
  code: string
  description: string
  codigo_actividad?: string | null
  codigo_producto_sin?: string | null
  unit_code?: number | null
  quantity: number
  unit_price: number
  discount: number
  subtotal: number
}

export interface Invoice {
  id: string
  company_id: string
  customer_id: string
  point_of_sale_id: string
  invoice_number: number
  cuf?: string | null
  cufd_id?: string
  cufd_record?: CufdInfo | null
  emission_type: string
  issue_date: string
  subtotal: number
  discount: number
  total: number
  status: InvoiceStatus
  motivo_anulacion?: number | null
  fecha_anulacion?: string | null
  siat_reception_code?: string | null
  siat_mensajes?: { codigo: number; descripcion: string }[] | string | null
  contingency_event_id?: string | null
  customer: Customer
  point_of_sale: PointOfSale
  items: InvoiceItem[]
}

export interface CufdInfo {
  id: string
  cufd: string
  valid_from: string
  valid_to: string
  active: boolean
}

export interface EventContext {
  current_cufd?: CufdInfo | null
  event_cufd?: CufdInfo | null
  invoices?: {
    count: number
    first_issue_date?: string | null
    last_issue_date?: string | null
  } | null
  event?: {
    id: string
    reason: string
    description?: string | null
    start_date: string
    end_date?: string | null
  } | null
}

export interface APIUsageParams {
  range?: "24h" | "7d" | "30d"
  from?: string
  to?: string
  key_id?: string
  status?: string
  method?: string
  q?: string
  limit?: number
  offset?: number
}
export interface APIRequest {
  id: string
  api_key_id: string
  key_name: string
  key_prefix: string
  request_id: string
  method: string
  route: string
  status: number
  duration_ms: number
  response_bytes: number
  resource_type: string
  resource_id?: string | null
  requested_at: string
}
export interface APIUsageOverview {
  from: string
  to: string
  recorded_since?: string | null
  totals: {
    requests: number
    successes: number
    client_errors: number
    server_errors: number
    p50_ms: number | null
    p95_ms: number | null
    response_bytes: number
  }
  series: {
    at: string
    requests: number
    errors: number
    successes?: number
    client_errors?: number
    server_errors?: number
    p50_ms?: number | null
    p95_ms?: number | null
  }[]
  /** Current company-wide status, not filtered by the API time range/key. */
  invoice_statuses?: { status: InvoiceStatus; count: number }[]
  keys: {
    id: string
    name: string
    prefix: string
    active: boolean
    requests: number
    errors: number
    last_used_at: string | null
  }[]
  endpoints: {
    method: string
    route: string
    requests: number
    errors: number
    p95_ms: number | null
  }[]
}

export interface SectorFieldInfo {
  clave: string
  label: string
  tipo: "string" | "int" | "float" | "fecha"
  requerido: boolean
  ejemplo?: string
}

export interface SectorInfo {
  layout?: string
  estado?: string
  experimental?: boolean
  codigo: number
  label: string
  soportado: boolean
  habilitado: boolean
  ejemplo?: string
  campos?: SectorFieldInfo[]
  emision_individual?: boolean
  emision_masiva?: boolean
}

// --- Contrato v1: preview / emisión directa (POST /v1/invoices/preview|emit) ---

export interface V1CustomerInput {
  document_type?: string
  document_number?: string
  complement?: string | null
  name?: string
  email?: string
}

export interface V1ItemInput {
  sku: string
  description: string
  codigo_actividad?: string
  codigo_producto_sin: number
  unidad_medida: number
  quantity: number
  price: number
  discount?: number
  data?: Record<string, unknown>
}

export interface V1InvoiceInput {
  point_of_sale_id: string
  customer: V1CustomerInput
  items: V1ItemInput[]
  invoice_type?: string
  sector?: string | number
  data?: Record<string, unknown>
  layout?: string
  reference_invoice_id?: string
  payment?: {
    method_code?: number
    currency_code?: number
    exchange_rate?: number
  }
  total?: number
}

export interface InvoicePreview {
  customer?: Customer | Record<string, unknown> | null
  products?: unknown[]
  subtotal?: number
  total?: number
  discount?: number
  sector?: string | number | null
  layout?: string | null
  reference_invoice_id?: string | null
  data?: Record<string, unknown>
  raw?: Record<string, unknown>
}

// --- Catálogo SIN sincronizado (GET /v1/companies/{id}/catalogs/...) ---

export interface SinProduct {
  id?: string
  codigo_producto_sin: number
  descripcion: string
  codigo_actividad?: string | number | null
  /** Alias legado aceptado mientras se actualizan hosts externos. */
  codigo?: number
}

export interface CatalogReadiness {
  ready: boolean
  missing?: string[]
  point_of_sale_id?: string
  raw?: Record<string, unknown>
}

export interface EmissionBootstrap {
  actividades?: unknown[]
  documentos?: unknown[]
  leyendas?: unknown[]
  raw?: Record<string, unknown>
}

export interface SectorPerfil {
  codigo: number | string
  label?: string
  soportado?: boolean
  emision_individual?: boolean
  emision_masiva?: boolean
  campos_datos_sector?: SectorFieldInfo[]
  campos_datos_sector_detalle?: SectorFieldInfo[]
  raw?: Record<string, unknown>
}

// --- Operación SIAT (lotes, paquetes, compras, contingencia) ---

export interface SiatOperationResult {
  ok: boolean
  batch_ids?: string[]
  reception_code?: string | null
  message?: string
  status?: string
  siat_code?: number
  raw?: Record<string, unknown>
}

export interface OperationAuditParams {
  point_of_sale_id?: string
  event_id?: string
  type?: "PAQUETE" | "MASIVA"
  status?: string
  q?: string
  limit?: number
  offset?: number
}

export interface AuditMessage {
  codigo: number
  descripcion: string
  numero_archivo?: number
  numero_detalle?: number
}

export interface AuditInvoice {
  id: string
  invoice_number: number
  status: InvoiceStatus
  cuf?: string | null
  customer_name: string
  issue_date: string
  total: number
  position: number
}

export interface BatchAudit {
  id: string
  point_of_sale_id: string
  pos_description: string
  codigo_sucursal: number
  codigo_punto_venta: number
  type: "PAQUETE" | "MASIVA"
  status: string
  reception_code: string
  event_id?: string | null
  event_code?: number | null
  invoice_count: number
  sector: number
  cufd: string
  hash: string
  sent_at: string
  last_check_at?: string | null
  last_siat_code?: number | null
  messages?: string | null
}

export interface BatchAuditDetail {
  batch: BatchAudit
  invoices: AuditInvoice[]
  checks: {
    id: number
    checked_at: string
    siat_code: number
    transaccion: boolean
    messages: AuditMessage[] | null
  }[]
}

export interface ContingencyAudit {
  id: string
  point_of_sale_id: string
  pos_description: string
  codigo_sucursal: number
  codigo_punto_venta: number
  reason: string
  description?: string | null
  start_date: string
  end_date?: string | null
  is_synced: boolean
  siat_event_code?: string | null
  cufd?: string | null
  invoice_count: number
  offline_count: number
  sending_count: number
  sent_count: number
  accepted_count: number
  observed_count: number
  rejected_count: number
  batch_count: number
  last_error?: string | null
  next_attempt_at?: string | null
}

export interface ContingencyAuditDetail {
  event: ContingencyAudit
  invoices: AuditInvoice[]
}

export interface BatchSendInput {
  point_of_sale_id: string
  invoice_ids: string[]
}

export interface Paginated<T> {
  items: T[]
  total: number
  limit: number
  offset: number
}

export interface FieldErrors {
  [field: string]: string[]
}

export type ApiErrorCode =
  | "VALIDATION_ERROR"
  | "SIAT_REJECTED"
  | "SIAT_UNAVAILABLE"
  | "NOT_FOUND"
  | "CONFLICT"
  | "BAD_REQUEST"
  | "INTERNAL"
  | "UNAUTHORIZED"
  | "FORBIDDEN"
  | "RATE_LIMITED"
  | "METHOD_NOT_ALLOWED"
  | "HTTP_ERROR"
  | "NETWORK_ERROR"

export interface InvoiceListParams {
  point_of_sale_id?: string
  status?: InvoiceStatus[]
  from?: string
  to?: string
  q?: string
  limit?: number
  offset?: number
}

export interface DraftItemInput {
  product_id?: string
  code?: string
  description: string
  quantity: number
  unit_price: number
  discount?: number
}

export interface DraftInput {
  customer_id: string
  point_of_sale_id: string
  codigo_documento_sector: number
  codigo_metodo_pago?: number
  codigo_moneda?: number
  items: DraftItemInput[]
  sector_data?: Record<string, unknown>
}

export interface EconomicActivity {
  codigo_caeb: string
  descripcion: string
  tipo_actividad: string
}
export interface PurchasesInput {
  descripcion: string
  tipo_compra: number
  archivo: string
  hash_archivo: string
  cantidad_facturas: number
  gestion: number
  periodo: number
  fecha_envio: string
}
