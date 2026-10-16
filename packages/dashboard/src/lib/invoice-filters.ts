import type { InvoiceStatus } from "./types.ts"

export type InvoiceFilterPatch = Record<string, string | string[] | null>

/** Parse calendar days locally so a reload doesn't shift the selected date. */
export function parseFilterDate(value: string | null): Date | undefined {
  if (!value || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return undefined
  const [year, month, day] = value.split("-").map(Number)
  if (year < 1000) return undefined
  const date = new Date(year, month - 1, day)
  return date.getFullYear() === year &&
    date.getMonth() === month - 1 &&
    date.getDate() === day
    ? date
    : undefined
}

export function readInvoiceFilters(
  params: URLSearchParams,
  allowedStatuses: readonly InvoiceStatus[]
) {
  const statuses = [
    ...new Set(params.getAll("status").flatMap((value) => value.split(","))),
  ].filter((status): status is InvoiceStatus =>
    allowedStatuses.includes(status as InvoiceStatus)
  )
  const pageParam = params.get("page") ?? "1"
  const pageNumber = Number(pageParam)
  const page =
    /^\d+$/.test(pageParam) &&
    Number.isSafeInteger(pageNumber) &&
    pageNumber > 0 &&
    Number.isSafeInteger((pageNumber - 1) * 20)
      ? pageNumber - 1
      : 0
  const fromDate = parseFilterDate(params.get("from"))
  const toDate = parseFilterDate(params.get("to"))
  const validTo =
    toDate && (!fromDate || toDate >= fromDate) ? toDate : undefined
  return {
    statuses,
    page,
    q: (params.get("q") ?? "").trim(),
    posFilter: params.get("pos") || "all",
    selectedId: params.get("invoice") || null,
    range: fromDate || validTo ? { from: fromDate, to: validTo } : undefined,
    from: fromDate ? params.get("from")! : undefined,
    to: validTo ? params.get("to")! : undefined,
  }
}

/** Preserve host-specific parameters while changing only this view's state. */
export function patchInvoiceFilters(
  current: URLSearchParams,
  patch: InvoiceFilterPatch
): URLSearchParams {
  const next = new URLSearchParams(current)
  for (const [key, value] of Object.entries(patch)) {
    next.delete(key)
    if (Array.isArray(value)) {
      if (value.length) next.set(key, value.join(","))
    } else if (value) next.set(key, value)
  }
  return next
}
