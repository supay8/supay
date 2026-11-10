import { Link, useLocation, useSearchParams } from "react-router-dom"
import { useId, useState, type ReactNode } from "react"
import type { APIUsageOverview } from "../lib/types"
import { usageBuckets, usageMS, usageNumber, usageTime } from "../lib/api-usage"
import { INVOICE_STATUS_LABELS } from "../lib/invoice-status"
import { ActivityChart, Sparkline } from "./activity-chart"
import type { ChartInterval } from "./activity-chart"
import { Distribution } from "./activity-distribution"
import { CopyId } from "./copy-id"

function Panel({
  title,
  action,
  children,
  label,
}: {
  title: string
  action?: ReactNode
  children: ReactNode
  label?: string
}) {
  return (
    <section
      className="min-w-0 overflow-hidden rounded-xl border bg-card"
      aria-label={label ?? title}
    >
      <div className="flex items-center justify-between gap-3 px-4 pt-4 pb-2">
        <h2 className="text-sm font-medium">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  )
}

export function APIOverview({
  data,
  range,
}: {
  data: APIUsageOverview
  range: string
}) {
  const chartGroup = useId()
  const [selectedInterval, setSelectedInterval] =
    useState<ChartInterval | null>(null)
  const [params] = useSearchParams()
  const { pathname } = useLocation()
  const requestsLink = (patch: Record<string, string | null> = {}) => {
    const next = new URLSearchParams(params)
    next.set("view", "requests")
    next.delete("page")
    for (const [key, value] of Object.entries(patch)) {
      if (value == null) next.delete(key)
      else next.set(key, value)
    }
    return `${pathname}?${next}`
  }
  const t = data.totals
  const errors = t.client_errors + t.server_errors
  const buckets = usageBuckets(data, range)
  const times = buckets.map((bucket) => bucket.at)
  const selection = {
    startIndex: Math.min(
      selectedInterval?.startIndex ?? 0,
      Math.max(0, times.length - 1)
    ),
    endIndex: Math.min(
      selectedInterval?.endIndex ?? times.length - 1,
      Math.max(0, times.length - 1)
    ),
  }
  const counts = buckets.map((bucket) => bucket.requests)
  const errorCounts = buckets.map((bucket) => bucket.errors)
  const p50 = buckets.map((bucket) => bucket.p50_ms ?? null)
  const p95 = buckets.map((bucket) => bucket.p95_ms ?? null)
  const errorRate = t.requests
    ? new Intl.NumberFormat("es-BO", { maximumFractionDigits: 1 }).format(
        (errors / t.requests) * 100
      )
    : null
  const successRate = t.requests
    ? `${new Intl.NumberFormat("es-BO", { maximumFractionDigits: 1 }).format((t.successes / t.requests) * 100)}%`
    : "—"
  const metrics = [
    {
      label: "Solicitudes",
      value: usageNumber(t.requests),
      hint: "En el período",
      values: counts,
    },
    {
      label: "Éxito HTTP",
      value: successRate,
      hint: "Respuestas 2xx y 3xx",
      values: buckets.map((bucket) =>
        bucket.requests && bucket.successes != null
          ? (bucket.successes / bucket.requests) * 100
          : null
      ),
    },
    {
      label: "Errores",
      value: usageNumber(errors),
      hint: errorRate == null ? "Sin tráfico" : `${errorRate}% de solicitudes`,
      values: errorCounts,
    },
    {
      label: "Latencia p95",
      value: usageMS(t.p95_ms),
      hint: "Tiempo de respuesta",
      values: p95,
    },
  ]
  const keys = [...data.keys]
    .sort((a, b) => b.requests - a.requests)
    .slice(0, 3)
  const endpoints = [...data.endpoints]
    .sort((a, b) => b.requests - a.requests)
    .slice(0, 3)
  const largestKey = Math.max(1, ...keys.map((key) => key.requests))
  const largestEndpoint = Math.max(
    1,
    ...endpoints.map((endpoint) => endpoint.requests)
  )
  const explore = (
    <Link
      to={requestsLink()}
      className="rounded text-xs text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
    >
      Explorar →
    </Link>
  )
  const statusColors: Record<string, string> = {
    ACCEPTED: "var(--success)",
    REJECTED: "var(--destructive)",
    OFFLINE: "var(--warning)",
    OBSERVED: "var(--warning)",
    PENDING: "var(--muted)",
    SENDING: "var(--info)",
    SENT: "var(--info)",
    CANCELLED: "var(--muted)",
  }
  return (
    <div className="grid gap-4">
      <section
        aria-label="Métricas de actividad"
        className="grid grid-cols-2 gap-3 xl:grid-cols-4"
      >
        {metrics.map((metric) => (
          <div
            key={metric.label}
            className="min-w-0 rounded-xl border bg-card p-4"
          >
            <p className="text-xs text-muted-foreground">{metric.label}</p>
            <div className="mt-3 flex flex-wrap items-center justify-between gap-2">
              <p className="text-2xl font-semibold tracking-tight tabular-nums">
                {metric.value}
              </p>
              <div className="hidden sm:block">
                <Sparkline values={metric.values} />
              </div>
            </div>
            <p className="mt-2 text-[11px] text-muted-foreground">
              {metric.hint}
            </p>
          </div>
        ))}
      </section>
      <div className="grid gap-4 xl:grid-cols-2">
        <ActivityChart
          title="Solicitudes y errores"
          description="Volumen de llamadas y fallos HTTP en el tiempo."
          syncId={chartGroup}
          selection={selection}
          onSelectionChange={setSelectedInterval}
          zoomable
          times={times}
          range={range}
          series={[
            { label: "Solicitudes", values: counts, color: "var(--primary)" },
            {
              label: "Errores",
              values: errorCounts,
              color: "var(--warning)",
              dashed: true,
            },
          ]}
          emptyMessage={
            t.requests ? undefined : "Sin solicitudes en este período"
          }
        />
        <ActivityChart
          title="Tiempo de respuesta"
          description={
            p95.filter((value) => value != null).length === 1
              ? "Hay mediciones en un solo intervalo de este período."
              : "Velocidad habitual y tiempos de las llamadas más lentas."
          }
          syncId={chartGroup}
          selection={selection}
          times={times}
          range={range}
          unit="ms"
          series={[
            { label: "p50", values: p50, color: "var(--muted)", dashed: true },
            { label: "p95", values: p95, color: "var(--primary)" },
          ]}
        />
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <Panel title="API keys con más actividad" action={explore}>
          <ul className="px-4 pb-3">
            {keys.map((key, index) => (
              <li
                key={key.id}
                className="relative border-b border-border/50 last:border-0"
              >
                <Link
                  className="flex min-h-12 items-center gap-3 rounded py-3 text-xs outline-none hover:bg-muted/40 focus-visible:ring-2 focus-visible:ring-ring"
                  to={requestsLink({ key: key.id })}
                >
                  <span className="w-3 text-muted-foreground">{index + 1}</span>
                  <span className="min-w-0 flex-1 truncate font-medium">
                    {key.name}
                    {!key.active && (
                      <span className="ml-2 font-normal text-muted-foreground">
                        revocada
                      </span>
                    )}
                  </span>
                  <span className="tabular-nums">
                    {usageNumber(key.requests)}{" "}
                    <span className="text-muted-foreground">solicitudes</span>
                  </span>
                </Link>
                <span
                  aria-hidden="true"
                  className="absolute bottom-0 left-6 h-px bg-primary/30"
                  style={{ width: `${(key.requests / largestKey) * 80}%` }}
                />
              </li>
            ))}
          </ul>
          {!keys.length && (
            <p className="px-4 pt-3 pb-6 text-xs text-muted-foreground">
              Sin claves registradas.{" "}
              <Link className="underline" to="/company/api-keys">
                Crear API key
              </Link>
            </p>
          )}
        </Panel>
        <Panel title="Endpoints más utilizados" action={explore}>
          <ul className="px-4 pb-3">
            {endpoints.map((endpoint, index) => (
              <li
                key={`${endpoint.method} ${endpoint.route}`}
                className="relative border-b border-border/50 last:border-0"
              >
                <Link
                  className="flex min-h-12 items-center gap-3 rounded py-3 text-xs outline-none hover:bg-muted/40 focus-visible:ring-2 focus-visible:ring-ring"
                  to={requestsLink({
                    method: endpoint.method,
                    q: endpoint.route,
                  })}
                >
                  <span className="w-3 text-muted-foreground">{index + 1}</span>
                  <span className="shrink-0 text-[10px] text-muted-foreground">
                    {endpoint.method}
                  </span>
                  <span className="min-w-0 flex-1 truncate">
                    {endpoint.route}
                  </span>
                  <span className="tabular-nums">
                    {usageNumber(endpoint.requests)}
                  </span>
                </Link>
                <span
                  aria-hidden="true"
                  className="absolute bottom-0 left-6 h-px bg-primary/30"
                  style={{
                    width: `${(endpoint.requests / largestEndpoint) * 80}%`,
                  }}
                />
              </li>
            ))}
          </ul>
          {!endpoints.length && (
            <p className="px-4 pt-3 pb-6 text-xs text-muted-foreground">
              Sin solicitudes en este período.
            </p>
          )}
        </Panel>
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <Panel title="Respuestas HTTP">
          <Distribution
            label="Solicitudes"
            empty="Sin respuestas registradas en este período."
            items={[
              {
                label: "Correctas · 2xx y 3xx",
                value: t.successes,
                color: "var(--success)",
              },
              {
                label: "Errores de cliente · 4xx",
                value: t.client_errors,
                color: "var(--warning)",
              },
              {
                label: "Errores de servidor · 5xx",
                value: t.server_errors,
                color: "var(--destructive)",
              },
              {
                label: "Otras respuestas",
                value: Math.max(0, t.requests - t.successes - errors),
                color: "var(--muted)",
              },
            ]}
          />
        </Panel>
        <Panel
          title="Estado de facturas"
          label="Resumen de facturación"
          action={
            <Link
              to="/invoices"
              className="rounded text-xs text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              Ver facturas →
            </Link>
          }
        >
          <p className="px-4 text-[10px] text-muted-foreground">
            Toda la empresa · estado actual
          </p>
          {data.invoice_statuses ? (
            <Distribution
              label="Facturas"
              empty="Esta empresa todavía no tiene facturas."
              items={data.invoice_statuses.map((item) => ({
                label: INVOICE_STATUS_LABELS[item.status] ?? item.status,
                value: item.count,
                color: statusColors[item.status] ?? "var(--muted)",
                to: `/invoices?status=${encodeURIComponent(item.status)}`,
              }))}
            />
          ) : (
            <p className="px-4 py-5 text-xs text-muted-foreground">
              El resumen fiscal no está disponible en esta versión de la API.
            </p>
          )}
        </Panel>
      </div>
      <details className="text-[11px] text-muted-foreground">
        <summary className="w-fit cursor-pointer rounded outline-none focus-visible:ring-2 focus-visible:ring-ring">
          Sobre estas métricas
        </summary>
        <p className="mt-2 max-w-3xl leading-relaxed">
          Las métricas cuentan peticiones HTTP realizadas con API keys. Una
          respuesta HTTP exitosa no equivale a una factura aceptada por el SIAT.
          La latencia p50 es la mediana; el 95% de las solicitudes responde en
          el tiempo p95 o menos. Los gráficos usan hora de Bolivia. El estado
          fiscal incluye todas las facturas de la empresa y no cambia con el
          período ni la API key seleccionados.{" "}
          {data.recorded_since &&
            `Historial disponible desde ${usageTime(data.recorded_since)}.`}
        </p>
      </details>
    </div>
  )
}

export function APIIdentity({
  label,
  value,
}: {
  label: string
  value?: string | null
}) {
  return (
    <div className="grid min-w-0 gap-2">
      <p className="text-xs text-muted-foreground">{label}</p>
      <div>
        <CopyId label={label} value={value} />
      </div>
    </div>
  )
}
