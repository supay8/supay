import { Link } from "react-router-dom"
import { useQuery } from "@tanstack/react-query"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import type { APIUsageOverview } from "../lib/types"
import { usageBuckets, usageMS, usageNumber, usageTime } from "../lib/api-usage"
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "./ui/table"
import { CopyId } from "./copy-id"

export function APIOverview({
  data,
  range,
}: {
  data: APIUsageOverview
  range: string
}) {
  const t = data.totals
  const errors = t.client_errors + t.server_errors
  const buckets = usageBuckets(data, range)
  const max = Math.max(1, ...buckets.map((b) => b.requests))
  return (
    <div className="grid gap-6">
      <div className="grid grid-cols-2 divide-x divide-y rounded-lg border sm:grid-cols-4 sm:divide-y-0">
        {[
          ["Solicitudes", usageNumber(t.requests), "Autenticadas con API key"],
          [
            "Respuestas exitosas",
            t.requests
              ? `${((100 * t.successes) / t.requests).toFixed(1)}%`
              : "—",
            "HTTP 2xx y 3xx",
          ],
          [
            "Errores",
            usageNumber(errors),
            `${usageNumber(t.client_errors)} de cliente · ${usageNumber(t.server_errors)} de servidor`,
          ],
          [
            "Latencia p95",
            usageMS(t.p95_ms),
            "El 95% respondió en este tiempo o menos",
          ],
        ].map(([label, value, hint]) => (
          <div key={label} className="grid gap-2 p-5">
            <p className="text-xs text-muted-foreground">{label}</p>
            <p className="text-2xl font-medium tracking-tight tabular-nums md:text-3xl">
              {value}
            </p>
            <p className="text-[11px] text-muted-foreground">{hint}</p>
          </div>
        ))}
      </div>
      <section className="rounded-lg border" aria-label="Tráfico de la API">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
          <div>
            <h2 className="text-sm font-medium">Tráfico de solicitudes</h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {range === "24h" ? "Por hora" : "Por día"} · Hora de Bolivia
            </p>
          </div>
          <div className="flex gap-4 text-xs text-muted-foreground">
            <span>
              <span className="mr-1 inline-block size-2 rounded-sm bg-foreground" />
              Solicitudes
            </span>
            <span>
              <span className="mr-1 inline-block size-2 rounded-sm bg-destructive" />
              Errores HTTP
            </span>
          </div>
        </div>
        <div className="px-4 pt-5 pb-3">
          <svg
            viewBox="0 0 900 190"
            className="h-44 w-full"
            role="img"
            aria-label={`${usageNumber(t.requests)} solicitudes y ${usageNumber(errors)} errores en el período seleccionado`}
          >
            {[0, 1, 2, 3].map((i) => (
              <line
                key={i}
                x1="0"
                x2="900"
                y1={10 + i * 55}
                y2={10 + i * 55}
                stroke="currentColor"
                className="text-border"
                strokeDasharray="3 5"
              />
            ))}
            {buckets.map((b, i) => {
              const width = 900 / buckets.length
              const height = (b.requests / max) * 155
              return (
                <g key={b.at}>
                  <title>
                    {usageTime(b.at)} · {b.requests} solicitudes · {b.errors}{" "}
                    errores
                  </title>
                  <rect
                    x={i * width + 2}
                    y={170 - Math.max(1, height)}
                    width={Math.max(1, width - 4)}
                    height={Math.max(1, height)}
                    rx="2"
                    fill="currentColor"
                    className={
                      b.requests
                        ? "text-foreground/80 hover:text-foreground"
                        : "text-muted"
                    }
                  />
                  <rect
                    x={i * width + 2}
                    y={170 - (b.errors / max) * 155}
                    width={Math.max(1, width - 4)}
                    height={(b.errors / max) * 155}
                    rx="2"
                    className="fill-destructive"
                  />
                </g>
              )
            })}
          </svg>
          <div className="flex justify-between px-1 text-[10px] text-muted-foreground">
            <span>{usageTime(data.from)}</span>
            <span>{usageTime(data.to)}</span>
          </div>
        </div>
        {t.requests === 0 && (
          <p className="border-t px-5 py-4 text-xs text-muted-foreground">
            Todavía no hay solicitudes registradas en este período. Hacé una
            consulta desde tu integración con una API key para ver su actividad.
          </p>
        )}
      </section>
      <div className="grid gap-6 xl:grid-cols-2">
        <section className="min-w-0 rounded-lg border">
          <div className="flex items-center justify-between border-b p-4">
            <h2 className="text-sm font-medium">Consumo por API key</h2>
            <Link
              className="text-xs text-muted-foreground hover:text-foreground"
              to="/company/api-keys"
            >
              Administrar claves →
            </Link>
          </div>
          <div className="divide-y">
            {data.keys.map((key) => (
              <div
                key={key.id}
                className="flex items-center justify-between gap-4 px-4 py-3"
              >
                <div className="min-w-0">
                  <p className="text-sm font-medium">
                    {key.name}{" "}
                    {!key.active && (
                      <span className="text-xs font-normal text-muted-foreground">
                        Revocada
                      </span>
                    )}
                  </p>
                  <p className="mt-1 truncate font-mono text-[10px] text-muted-foreground">
                    {key.prefix}…
                  </p>
                </div>
                <div className="text-right">
                  <p className="text-sm tabular-nums">
                    {usageNumber(key.requests)}{" "}
                    <span className="text-xs text-muted-foreground">
                      solicitudes
                    </span>
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {usageNumber(key.errors)} errores
                  </p>
                </div>
              </div>
            ))}
            {!data.keys.length && (
              <p className="p-5 text-xs text-muted-foreground">
                Creá una API key para conectar tu integración.
              </p>
            )}
          </div>
        </section>
        <section className="min-w-0 rounded-lg border">
          <div className="border-b p-4">
            <h2 className="text-sm font-medium">Endpoints más utilizados</h2>
          </div>
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Endpoint</TableHead>
                  <TableHead className="text-right">Llamadas</TableHead>
                  <TableHead className="text-right">p95</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.endpoints.map((endpoint) => (
                  <TableRow key={`${endpoint.method} ${endpoint.route}`}>
                    <TableCell>
                      <p className="font-mono text-[11px]">
                        <span className="mr-2 text-muted-foreground">
                          {endpoint.method}
                        </span>
                        {endpoint.route}
                      </p>
                      <p className="mt-1 text-[10px] text-muted-foreground">
                        {usageNumber(endpoint.errors)} errores
                      </p>
                    </TableCell>
                    <TableCell className="text-right text-xs tabular-nums">
                      {usageNumber(endpoint.requests)}
                    </TableCell>
                    <TableCell className="text-right text-xs tabular-nums">
                      {usageMS(endpoint.p95_ms)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {!data.endpoints.length && (
              <p className="p-5 text-xs text-muted-foreground">
                Los endpoints aparecerán con las primeras solicitudes.
              </p>
            )}
          </div>
        </section>
      </div>
      <p className="text-[11px] leading-relaxed text-muted-foreground">
        Las métricas cuentan peticiones HTTP realizadas con API keys. Una
        respuesta HTTP exitosa no equivale a una factura aceptada por el SIAT.{" "}
        {data.recorded_since
          ? `Historial disponible desde ${usageTime(data.recorded_since)} (Bolivia).`
          : "El historial comienza con las primeras llamadas después de activar el monitoreo."}
      </p>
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

export function APIHomeSummary() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const company = activeCompany?.company.id ?? ""
  const usage = useQuery({
    queryKey: ["api-usage", company, "24h", ""],
    queryFn: () => host.getAPIUsage!({ range: "24h" }),
    enabled: !!company && !!host.getAPIUsage,
    refetchInterval: 30000,
    retry: false,
  })
  if (!host.getAPIUsage) return null
  return (
    <section className="rounded-lg border">
      <div className="flex items-center justify-between gap-3 border-b px-5 py-3">
        <h2 className="text-sm font-medium">
          Tu API{" "}
          <span className="ml-2 text-xs font-normal text-muted-foreground">
            Últimas 24 horas
          </span>
        </h2>
        <Link
          className="text-xs text-muted-foreground hover:text-foreground"
          to="/api"
        >
          Monitorear API →
        </Link>
      </div>
      {usage.isError ? (
        <p role="alert" className="p-5 text-xs text-muted-foreground">
          No se pudo cargar el consumo.{" "}
          <button
            type="button"
            className="underline"
            onClick={() => usage.refetch()}
          >
            Reintentar
          </button>
        </p>
      ) : (
        <div className="grid grid-cols-3 divide-x">
          {[
            [
              "Solicitudes",
              usage.data ? usageNumber(usage.data.totals.requests) : "—",
            ],
            [
              "Errores HTTP",
              usage.data
                ? usageNumber(
                    usage.data.totals.client_errors +
                      usage.data.totals.server_errors
                  )
                : "—",
            ],
            ["Latencia p95", usageMS(usage.data?.totals.p95_ms)],
          ].map(([label, value]) => (
            <div className="grid gap-2 p-4 sm:p-5" key={label}>
              <p className="text-[11px] text-muted-foreground">{label}</p>
              <p className="text-xl font-medium tabular-nums">{value}</p>
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
