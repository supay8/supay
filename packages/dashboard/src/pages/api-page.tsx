import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useSearchParams } from "react-router-dom"
import {
  Activity,
  ArrowDownToLine,
  SlidersHorizontal,
  RefreshCw,
} from "lucide-react"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import type { APIRequest, APIUsageParams } from "../lib/types"
import { usageMS, usageNumber, usageTime, usageBytes } from "../lib/api-usage"
import { exportAuditCsv } from "../lib/operation-audit"
import { APIOverview, APIIdentity } from "../components/api-monitor"
import { APIResources } from "./api-resources"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import {
  Popover,
  PopoverTrigger,
  PopoverContent,
} from "../components/ui/popover"
import { Skeleton } from "../components/ui/skeleton"
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "../components/ui/sheet"
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "../components/ui/table"

const selectClass =
  "h-9 rounded-md border bg-background px-3 text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"

function RequestSearch({
  query,
  onSearch,
}: {
  query: string
  onSearch: (value: string) => void
}) {
  const [search, setSearch] = useState(query)
  return (
    <form
      className="flex min-w-52 flex-1 gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        onSearch(search.trim())
      }}
    >
      <Input
        className="h-9 text-xs"
        aria-label="Buscar solicitud"
        placeholder="Buscar por request ID, recurso o endpoint…"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      <Button size="sm" variant="outline" type="submit">
        Buscar
      </Button>
    </form>
  )
}

export function APIPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const [params, setParams] = useSearchParams()
  const [selection, setSelection] = useState<{
    company: string
    request: APIRequest
  } | null>(null)
  const selected = selection?.company === companyId ? selection.request : null
  const setSelected = (request: APIRequest | null) =>
    setSelection(request ? { company: companyId, request } : null)
  const view = ["requests", "resources"].includes(params.get("view") ?? "")
    ? params.get("view")!
    : "overview"
  const range = (
    ["24h", "7d", "30d"].includes(params.get("range") ?? "")
      ? params.get("range")
      : "24h"
  ) as APIUsageParams["range"]
  const key = params.get("key") ?? ""
  const page = Math.max(0, Number(params.get("page") ?? 1) - 1) || 0
  const filters: APIUsageParams = {
    range,
    key_id: key || undefined,
    status: params.get("status") || undefined,
    method: params.get("method") || undefined,
    q: params.get("q") || undefined,
    limit: 25,
    offset: page * 25,
  }
  const overview = useQuery({
    queryKey: ["api-usage", companyId, range, key],
    queryFn: () => host.getAPIUsage!({ range, key_id: key || undefined }),
    enabled: !!companyId && !!host.getAPIUsage && view !== "resources",
    refetchInterval: 30000,
    retry: false,
  })
  const requests = useQuery({
    queryKey: ["api-requests", companyId, filters],
    queryFn: () => host.listAPIRequests!(filters),
    enabled: !!companyId && !!host.listAPIRequests && view === "requests",
    refetchInterval: 30000,
    retry: false,
  })
  const keys = useQuery({
    queryKey: ["api-keys", companyId],
    queryFn: () => host.listApiKeys(companyId),
    enabled: !!companyId && view !== "resources",
    retry: false,
  })
  function change(name: string, value: string) {
    setParams((old) => {
      const next = new URLSearchParams(old)
      if (value) next.set(name, value)
      else next.delete(name)
      if (name !== "page") next.delete("page")
      return next
    })
  }
  const items = requests.data?.items ?? []
  const total = requests.data?.total ?? 0
  const unsupported = !host.getAPIUsage || !host.listAPIRequests
  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6 pb-10">
      <PageHeader
        title="Actividad"
        description="Solicitudes, rendimiento y resultados fiscales."
        actions={
          view !== "resources" ? (
            <div className="flex flex-wrap items-center gap-2">
              <select
                className={selectClass}
                aria-label="Período de consumo"
                value={range}
                onChange={(e) => change("range", e.target.value)}
              >
                <option value="24h">Últimas 24 horas</option>
                <option value="7d">Últimos 7 días</option>
                <option value="30d">Últimos 30 días</option>
              </select>
              <Popover>
                <PopoverTrigger
                  render={
                    <Button
                      variant="outline"
                      size="icon"
                      aria-label="Filtrar actividad"
                      className="relative h-9 w-9"
                    />
                  }
                >
                  <SlidersHorizontal className="size-4" />
                  {key && (
                    <span
                      aria-hidden="true"
                      className="absolute right-1 top-1 size-1.5 rounded-full bg-primary"
                    />
                  )}
                </PopoverTrigger>
                <PopoverContent align="end" className="w-72">
                  <p className="text-xs font-medium">API key</p>
                  <select
                    className={`${selectClass} max-w-64`}
                    aria-label="API key de consumo"
                    value={key}
                    onChange={(e) => change("key", e.target.value)}
                  >
                    <option value="">Todas las API keys</option>
                    {key && !keys.data?.some((k) => k.id === key) && (
                      <option value={key}>Clave seleccionada</option>
                    )}
                    {keys.data?.map((k) => (
                      <option key={k.id} value={k.id}>
                        {k.name}
                        {!k.is_active ? " · Revocada" : ""}
                      </option>
                    ))}
                  </select>

                  {key && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => change("key", "")}
                    >
                      Quitar filtro
                    </Button>
                  )}
                </PopoverContent>
              </Popover>
              <Button
                size="icon"
                variant="ghost"
                aria-label="Actualizar métricas API"
                disabled={
                  overview.isFetching || requests.isFetching || unsupported
                }
                onClick={() => {
                  void overview.refetch()
                  if (view === "requests") void requests.refetch()
                }}
              >
                <RefreshCw
                  className={`size-3.5 ${overview.isFetching || requests.isFetching ? "animate-spin" : ""}`}
                />
              </Button>
            </div>
          ) : undefined
        }
      />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <nav
          className="flex gap-5 border-b text-sm"
          aria-label="Secciones de actividad"
        >
          {[
            ["overview", "Resumen"],
            ["requests", "Solicitudes"],
            ["resources", "Recursos SDK"],
          ].map(([id, label]) => (
            <button
              key={id}
              type="button"
              aria-current={view === id ? "page" : undefined}
              onClick={() => change("view", id === "overview" ? "" : id)}
              className={`border-b-2 px-1 pb-3 transition-colors ${view === id ? "border-primary font-medium text-foreground" : "border-transparent text-muted-foreground hover:text-foreground"}`}
            >
              {label}
            </button>
          ))}
        </nav>
      </div>
      {keys.isError && view !== "resources" && (
        <QueryErrorState error={keys.error} onRetry={() => keys.refetch()} />
      )}
      {view === "overview" &&
        (unsupported ? (
          <div className="rounded-lg border p-8 text-sm text-muted-foreground">
            El monitoreo todavía no está disponible en esta instalación.
            Actualizá la API para comenzar a registrar solicitudes. Los
            identificadores están disponibles en Recursos SDK.
          </div>
        ) : overview.isPending ? (
          <div className="grid gap-4">
            <Skeleton className="h-32 w-full" />
            <Skeleton className="h-72 w-full" />
          </div>
        ) : overview.isError ? (
          <QueryErrorState
            error={overview.error}
            onRetry={() => overview.refetch()}
          />
        ) : (
          <APIOverview
            key={`${range}:${key}`}
            data={overview.data}
            range={range!}
          />
        ))}
      {view === "resources" && <APIResources companyId={companyId} />}
      {view === "requests" && (
        <section
          className="grid gap-4"
          aria-label="Historial de solicitudes API"
        >
          <div className="flex flex-wrap gap-2">
            <RequestSearch
              key={filters.q ?? ""}
              query={filters.q ?? ""}
              onSearch={(value) => change("q", value)}
            />
            <select
              className={selectClass}
              aria-label="Estado HTTP"
              value={filters.status ?? ""}
              onChange={(e) => change("status", e.target.value)}
            >
              <option value="">Todos los estados</option>
              {["2xx", "3xx", "4xx", "5xx"].map((s) => (
                <option key={s}>{s}</option>
              ))}
            </select>
            <select
              className={selectClass}
              aria-label="Método HTTP"
              value={filters.method ?? ""}
              onChange={(e) => change("method", e.target.value)}
            >
              <option value="">Todos los métodos</option>
              {["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"].map(
                (m) => (
                  <option key={m}>{m}</option>
                )
              )}
            </select>
            <Button
              size="sm"
              variant="outline"
              disabled={!items.length || requests.isPlaceholderData}
              onClick={() =>
                exportAuditCsv("supay-api-solicitudes-pagina.csv", [
                  [
                    "Fecha UTC",
                    "Request ID",
                    "API key ID",
                    "Método",
                    "Ruta",
                    "HTTP",
                    "Duración ms",
                    "Tipo de recurso",
                    "ID recurso",
                  ],
                  ...items.map((r) => [
                    r.requested_at,
                    r.request_id,
                    r.api_key_id,
                    r.method,
                    r.route,
                    r.status,
                    r.duration_ms,
                    r.resource_type,
                    r.resource_id,
                  ]),
                ])
              }
            >
              <ArrowDownToLine className="size-3.5" />
              Exportar página
            </Button>
          </div>
          {unsupported ? (
            <p className="rounded-lg border p-6 text-sm text-muted-foreground">
              El historial requiere activar el monitoreo en tu API.
            </p>
          ) : requests.isError ? (
            <QueryErrorState
              error={requests.error}
              onRetry={() => requests.refetch()}
            />
          ) : requests.isPending ? (
            <Skeleton className="h-64 w-full" />
          ) : (
            <>
              <div className="overflow-x-auto rounded-lg border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Estado</TableHead>
                      <TableHead>Solicitud</TableHead>
                      <TableHead>API key</TableHead>
                      <TableHead className="text-right">Duración</TableHead>
                      <TableHead className="text-right">Hora Bolivia</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {items.map((r) => (
                      <TableRow key={r.id}>
                        <TableCell>
                          <span
                            className={`rounded border px-1.5 py-0.5 font-mono text-[11px] ${r.status >= 500 ? "border-destructive/30 bg-destructive/5 text-destructive" : r.status >= 400 ? "border-warning/30 text-warning" : "text-muted-foreground"}`}
                          >
                            {r.status}
                          </span>
                        </TableCell>
                        <TableCell>
                          <button
                            type="button"
                            aria-label={`Ver solicitud ${r.request_id}`}
                            onClick={() => setSelected(r)}
                            className="grid gap-1 text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
                          >
                            <span className="font-mono text-xs">
                              <span className="mr-2 text-muted-foreground">
                                {r.method}
                              </span>
                              {r.route}
                            </span>
                            <span className="max-w-56 truncate font-mono text-[10px] text-muted-foreground">
                              {r.request_id}
                            </span>
                          </button>
                        </TableCell>
                        <TableCell>
                          <p className="text-xs">{r.key_name}</p>
                          <p className="mt-1 font-mono text-[10px] text-muted-foreground">
                            {r.key_prefix}…
                          </p>
                        </TableCell>
                        <TableCell className="text-right text-xs tabular-nums">
                          {usageMS(r.duration_ms)}
                        </TableCell>
                        <TableCell className="text-right text-[11px] tabular-nums text-muted-foreground">
                          {usageTime(r.requested_at)}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
                {!items.length && (
                  <div className="grid justify-items-center gap-2 p-12 text-center">
                    <Activity className="mb-1 size-5 text-muted-foreground" />
                    <p className="text-sm font-medium">
                      Sin solicitudes para estos filtros
                    </p>
                    <p className="max-w-sm text-xs text-muted-foreground">
                      Las llamadas con API keys aparecerán aquí. Podés ampliar
                      el período o consultar otra clave.
                    </p>
                  </div>
                )}
              </div>
              <div className="flex items-center justify-between gap-3 text-xs text-muted-foreground">
                <span>
                  {usageNumber(total)} solicitudes · Página {page + 1} de{" "}
                  {Math.max(1, Math.ceil(total / 25))}
                </span>
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={page === 0 || requests.isPlaceholderData}
                    onClick={() => change("page", String(page))}
                  >
                    Anterior
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={
                      (page + 1) * 25 >= total || requests.isPlaceholderData
                    }
                    onClick={() => change("page", String(page + 2))}
                  >
                    Siguiente
                  </Button>
                </div>
              </div>
            </>
          )}
        </section>
      )}
      <Sheet
        open={!!selected}
        onOpenChange={(open) => {
          if (!open) setSelected(null)
        }}
      >
        <SheetContent className="flex flex-col overflow-y-auto sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>Detalle de solicitud</SheetTitle>
            <SheetDescription>
              Metadatos de la llamada a tu API.
            </SheetDescription>
          </SheetHeader>
          {selected && (
            <div className="grid gap-6 p-5">
              <div className="flex items-center justify-between">
                <span className="font-mono text-sm">
                  {selected.method} · HTTP {selected.status}
                </span>
                <span className="text-xs text-muted-foreground">
                  {usageMS(selected.duration_ms)}
                </span>
              </div>
              <APIIdentity label="Request ID" value={selected.request_id} />
              <APIIdentity label="Endpoint" value={selected.route} />
              <APIIdentity label="API key ID" value={selected.api_key_id} />
              <div className="text-xs text-muted-foreground">
                {selected.key_name} · {usageTime(selected.requested_at)}{" "}
                (Bolivia) · {usageBytes(selected.response_bytes)}
              </div>
              {selected.resource_id && (
                <>
                  <APIIdentity
                    label={
                      selected.resource_type === "invoice"
                        ? "invoiceId"
                        : selected.resource_type === "pos"
                          ? "posId"
                          : "branchId"
                    }
                    value={selected.resource_id}
                  />
                  {selected.resource_type === "invoice" && (
                    <Link
                      className="text-sm underline underline-offset-4"
                      to={`/invoices?invoice=${encodeURIComponent(selected.resource_id)}`}
                    >
                      Ver factura relacionada →
                    </Link>
                  )}
                </>
              )}
              <p className="border-t pt-4 text-xs leading-relaxed text-muted-foreground">
                El Request ID también se devuelve en el header X-Request-ID. El
                historial conserva metadatos de la llamada, sin cuerpos ni
                credenciales.
              </p>
            </div>
          )}
        </SheetContent>
      </Sheet>
    </div>
  )
}
