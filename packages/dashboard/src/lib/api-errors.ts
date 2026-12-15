import { HostError } from "../host"

const object = (value: unknown): Record<string, unknown> =>
  value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : {}
const text = (value: unknown): string | undefined => typeof value === "string" && value.trim() ? value : undefined
const strings = (value: unknown): string[] | undefined => Array.isArray(value) ? value.filter((v): v is string => typeof v === "string") : undefined

/** One decoder for HTTP failures and failed operations inside HTTP 200 results. */
export function parseApiProblem(status: number, payload: unknown, headerRequestId?: string | null): HostError {
  const root = object(payload)
  const body = object(root.error ?? payload)
  const observations = Array.isArray(body.details) ? body.details.flatMap(value => {
    const detail = object(value)
    const message = text(detail.message)
    return message ? [{ code: typeof detail.code === "number" ? detail.code : undefined, message }] : []
  }) : undefined
  const fields = object(body.details)
  const details = Object.fromEntries(Object.entries(fields).flatMap(([key, value]) => {
    const messages = strings(value)
    return messages ? [[key, messages]] : []
  }))
  return new HostError(status, text(body.code) ?? "HTTP_ERROR",
    text(body.message) ?? `La API no pudo completar la solicitud (HTTP ${status}).`,
    Object.keys(details).length ? details : undefined, {
      field: text(body.field), action: text(body.accion ?? body.action), suggestions: strings(body.sugerencias ?? body.suggestions),
      invoiceId: text(body.invoiceId ?? body.invoice_id ?? root.invoiceId ?? root.invoice_id),
      requestId: text(body.requestId ?? body.request_id) ?? headerRequestId ?? undefined,
      reason: text(body.reason), operation: text(body.operation),
      retryable: typeof body.retryable === "boolean" ? body.retryable : undefined,
      observations,
    })
}
