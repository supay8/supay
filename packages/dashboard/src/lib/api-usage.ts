import type { APIUsageOverview } from "./types"

export function usageBuckets(data: APIUsageOverview, range: string) {
  const step = range === "24h" ? 3600000 : 86400000
  const offset = 4 * 3600000
  const first =
    Math.floor((Date.parse(data.from) - offset) / step) * step + offset
  const last = Date.parse(data.to)
  const values = new Map(data.series.map((item) => [Date.parse(item.at), item]))
  const result = []
  for (let at = first; at < last; at += step)
    result.push(
      values.get(at) ?? {
        at: new Date(at).toISOString(),
        requests: 0,
        errors: 0,
        successes: 0,
        client_errors: 0,
        server_errors: 0,
        p50_ms: null,
        p95_ms: null,
      }
    )
  return result
}
export const usageNumber = (value: number) =>
  new Intl.NumberFormat("es-BO").format(value)
export const usageMS = (value?: number | null) =>
  value == null
    ? "—"
    : `${new Intl.NumberFormat("es-BO", { maximumFractionDigits: 1 }).format(value)} ms`
export function usageBytes(value: number) {
  return value < 1024
    ? `${value} B`
    : value < 1048576
      ? `${(value / 1024).toFixed(1)} KB`
      : `${(value / 1048576).toFixed(1)} MB`
}
export function usageTime(value: string) {
  return new Intl.DateTimeFormat("es-BO", {
    timeZone: "America/La_Paz",
    month: "short",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(new Date(value))
}

export function chartTime(value: string, range: string) {
  return new Intl.DateTimeFormat("es-BO", {
    timeZone: "America/La_Paz",
    ...(range === "24h"
      ? ({ hour: "2-digit", minute: "2-digit", hour12: false } as const)
      : ({ month: "short", day: "2-digit" } as const)),
  }).format(new Date(value))
}
