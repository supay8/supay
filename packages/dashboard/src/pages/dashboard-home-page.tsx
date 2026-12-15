import { useQuery } from "@tanstack/react-query"
import { Link } from "react-router-dom"
import {
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  Clock,
  FileText,
  Plug,
  Store,
  XCircle,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { formatCurrency, formatDateTime } from "../lib/format"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Skeleton } from "../components/ui/skeleton"

function Metric({
  label,
  value,
  hint,
  to,
  icon: Icon,
  loading,
  attention = false,
}: {
  label: string
  value: string
  hint: string
  to: string
  icon: LucideIcon
  loading: boolean
  attention?: boolean
}) {
  return (
    <Link
      to={to}
      className="group flex flex-col gap-4 rounded-xl border bg-card p-5 transition-colors outline-none hover:border-primary/30 hover:bg-card/80 focus-visible:ring-2 focus-visible:ring-ring"
    >
      <div className="flex items-center justify-between gap-2 text-sm text-muted-foreground">
        <span>{label}</span>
        <Icon className={`size-4 ${attention ? "text-warning" : ""}`} />
      </div>
      {loading ? (
        <Skeleton className="h-8 w-16" />
      ) : (
        <span className="text-3xl font-semibold tracking-tight tabular-nums">
          {value}
        </span>
      )}
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>{hint}</span>
        <ArrowRight className="size-3.5 transition-transform group-hover:translate-x-0.5" />
      </div>
    </Link>
  )
}

function ActionItem({
  title,
  description,
  to,
  icon: Icon,
}: {
  title: string
  description: string
  to: string
  icon: LucideIcon
}) {
  return (
    <Link
      to={to}
      className="group flex items-center gap-3 rounded-lg p-3 transition-colors outline-none hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring"
    >
      <span className="flex size-9 shrink-0 items-center justify-center rounded-lg border bg-background">
        <Icon className="size-4 text-primary" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium">{title}</p>
        <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
          {description}
        </p>
      </div>
      <ArrowRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
    </Link>
  )
}

export function DashboardHomePage({
  embedded = false,
}: {
  embedded?: boolean
}) {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const posQuery = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
    enabled: !!companyId,
    staleTime: 60_000,
  })
  const pendingQuery = useQuery({
    queryKey: ["invoices", companyId, "home-pending"],
    queryFn: () =>
      host.listInvoices({ status: ["PENDING", "SENDING"], limit: 5 }),
    enabled: !!companyId,
    staleTime: 5_000,
  })
  const rejectedQuery = useQuery({
    queryKey: ["invoices", companyId, "home-rejected"],
    queryFn: () => host.listInvoices({ status: ["REJECTED"], limit: 5 }),
    enabled: !!companyId,
    staleTime: 30_000,
  })
  const offlineQuery = useQuery({
    queryKey: ["invoices", companyId, "home-offline"],
    queryFn: () => host.listInvoices({ status: ["OFFLINE"], limit: 5 }),
    enabled: !!companyId,
    staleTime: 8_000,
  })
  const acceptedQuery = useQuery({
    queryKey: ["invoices", companyId, "home-accepted"],
    queryFn: () => host.listInvoices({ status: ["ACCEPTED"], limit: 20 }),
    enabled: !!companyId && !embedded,
    staleTime: 30_000,
  })

  const queries = [
    posQuery,
    pendingQuery,
    rejectedQuery,
    offlineQuery,
    ...(!embedded ? [acceptedQuery] : []),
  ]
  const failed = queries.find((query) => query.isError)
  const ready = queries.every((query) => query.isSuccess)
  const posList = posQuery.data?.items ?? []
  const configured = posList.filter((pos) => pos.cuis).length
  const posTotal = posQuery.data?.total ?? posList.length
  const accepted = acceptedQuery.data?.items ?? []
  const acceptedTotal = accepted.reduce(
    (sum, invoice) => sum + invoice.total,
    0
  )
  const pending =
    pendingQuery.data?.total ?? pendingQuery.data?.items.length ?? 0
  const rejected =
    rejectedQuery.data?.total ?? rejectedQuery.data?.items.length ?? 0
  const offline =
    offlineQuery.data?.total ?? offlineQuery.data?.items.length ?? 0
  const missingCuis = posList.length - configured
  const needsSetup = posQuery.isSuccess && posTotal === 0
  const allClear =
    ready &&
    posTotal > 0 &&
    rejected === 0 &&
    offline === 0 &&
    missingCuis === 0

  return (
    <div className="flex flex-col gap-6 lg:gap-8">
      {!embedded && (
        <PageHeader
          title="Actividad"
          description={`Supervisa la facturación y la integración de ${activeCompany?.company.business_name ?? "esta empresa"}.`}
          actions={
            <>
              <Button
                nativeButton={false}
                variant="outline"
                render={<Link to="/dashboard?view=resources" />}
              >
                Recursos de integración
              </Button>
              <Button nativeButton={false} render={<Link to="/invoices" />}>
                <FileText data-icon="inline-start" />
                Ver facturas
                <ArrowRight data-icon="inline-end" />
              </Button>
            </>
          }
        />
      )}

      {failed && (
        <QueryErrorState
          error={failed.error}
          onRetry={() => {
            queries.forEach((query) => {
              void query.refetch()
            })
          }}
        />
      )}

      {needsSetup && (
        <section className="flex flex-col justify-between gap-4 rounded-xl border bg-surface p-5 sm:flex-row sm:items-center sm:p-6">
          <div>
            <p className="text-sm font-semibold">
              Prepara tu empresa para facturar
            </p>
            <p className="mt-1 text-sm text-muted-foreground">
              Revisa tus datos, crea un punto de venta y configura el acceso al
              SIAT.
            </p>
          </div>
          <Button
            nativeButton={false}
            className="self-start sm:shrink-0"
            render={<Link to="/setup" />}
          >
            Comenzar configuración
            <ArrowRight data-icon="inline-end" />
          </Button>
        </section>
      )}

      {embedded && (
        <div>
          <h2 className="text-sm font-semibold">
            Estado actual de facturación
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Pendientes y últimos resultados fiscales, independientes del período
            de consumo de API.
          </p>
        </div>
      )}
      <section
        aria-label="Resumen de facturación"
        className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4"
      >
        <Metric
          label="En proceso"
          value={pendingQuery.isSuccess ? String(pending) : "—"}
          hint={
            pendingQuery.isError ? "No disponible" : "Pendientes y enviándose"
          }
          to="/invoices?status=PENDING,SENDING"
          icon={Clock}
          loading={pendingQuery.isPending}
        />
        <Metric
          label="Rechazadas"
          value={rejectedQuery.isSuccess ? String(rejected) : "—"}
          hint={
            rejectedQuery.isError
              ? "No disponible"
              : "Revisar respuesta del SIAT"
          }
          to="/invoices?status=REJECTED"
          icon={XCircle}
          attention={rejected > 0}
          loading={rejectedQuery.isPending}
        />
        <Metric
          label="En contingencia"
          value={offlineQuery.isSuccess ? String(offline) : "—"}
          hint={offlineQuery.isError ? "No disponible" : "Pendientes de envío"}
          to="/operation/contingencia"
          icon={AlertTriangle}
          attention={offline > 0}
          loading={offlineQuery.isPending}
        />
        <Metric
          label="Puntos con CUIS"
          value={posQuery.isSuccess ? `${configured}/${posList.length}` : "—"}
          hint={
            posQuery.isError
              ? "No disponible"
              : "CUIS registrado · no verifica conexión"
          }
          to="/company/siat"
          icon={Store}
          loading={posQuery.isPending}
        />
      </section>

      {!embedded && (
        <div className="grid items-start gap-6 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
          <section
            className="overflow-hidden rounded-xl border bg-card"
            aria-labelledby="recent-title"
          >
            <div className="flex items-center justify-between gap-4 border-b p-5">
              <div>
                <h2 id="recent-title" className="text-sm font-semibold">
                  Últimas facturas aceptadas
                </h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  Consulta cada factura sin perder tu lugar.
                </p>
              </div>
              <Link
                className="shrink-0 rounded text-xs font-medium outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                to="/invoices?status=ACCEPTED"
              >
                Ver todas
              </Link>
            </div>
            {acceptedQuery.isPending ? (
              <div
                className="flex flex-col gap-5 p-5"
                aria-label="Cargando facturas"
              >
                <Skeleton className="h-5 w-3/4" />
                <Skeleton className="h-5 w-2/3" />
                <Skeleton className="h-5 w-3/4" />
              </div>
            ) : acceptedQuery.isError ? (
              <p className="p-5 text-sm text-muted-foreground">
                Las facturas aceptadas no están disponibles. Reintenta la
                consulta.
              </p>
            ) : accepted.length > 0 ? (
              <>
                <ul className="divide-y">
                  {accepted.slice(0, 5).map((invoice) => (
                    <li key={invoice.id}>
                      <Link
                        to={`/invoices?status=ACCEPTED&invoice=${encodeURIComponent(invoice.id)}`}
                        className="flex items-center gap-3 px-5 py-4 transition-colors outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                      >
                        <FileText className="hidden size-4 shrink-0 text-muted-foreground sm:block" />
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-medium">
                            {invoice.customer.name}
                          </p>
                          <p className="mt-1 truncate text-xs text-muted-foreground">
                            N° {String(invoice.invoice_number).padStart(6, "0")}{" "}
                            · {formatDateTime(invoice.issue_date)}
                          </p>
                        </div>
                        <span className="shrink-0 text-sm font-medium tabular-nums">
                          {formatCurrency(invoice.total)}
                        </span>
                        <ArrowRight className="size-3.5 shrink-0 text-muted-foreground" />
                      </Link>
                    </li>
                  ))}
                </ul>
                <div className="flex flex-wrap items-center justify-between gap-2 border-t bg-surface/50 px-5 py-3">
                  <span className="text-xs text-muted-foreground">
                    {accepted.length === 1
                      ? "Suma de la última factura aceptada"
                      : `Suma de las últimas ${accepted.length} aceptadas`}
                  </span>
                  <span className="text-sm font-medium tabular-nums">
                    {formatCurrency(acceptedTotal)}
                  </span>
                </div>
              </>
            ) : (
              <div className="flex flex-col items-start gap-2 p-6">
                <FileText className="mb-1 size-5 text-muted-foreground" />
                <p className="text-sm font-medium">
                  Todavía no hay facturas aceptadas
                </p>
                <p className="text-sm leading-relaxed text-muted-foreground">
                  Aparecerán aquí cuando el SIAT acepte las facturas enviadas
                  por tu sistema.
                </p>
                <Button
                  nativeButton={false}
                  variant="outline"
                  size="sm"
                  className="mt-2"
                  render={<Link to="/company/api-keys" />}
                >
                  Ver integración
                </Button>
              </div>
            )}
          </section>

          <div className="flex flex-col gap-6">
            <section
              className="rounded-xl border bg-card p-2"
              aria-labelledby="attention-title"
            >
              <div className="px-3 pt-3 pb-2">
                <h2 id="attention-title" className="text-sm font-semibold">
                  Tu siguiente paso
                </h2>
                <p className="mt-1 text-xs text-muted-foreground">
                  Prioriza lo que necesita atención.
                </p>
              </div>
              {rejectedQuery.isSuccess && rejected > 0 && (
                <ActionItem
                  title={`Revisar ${rejected} ${rejected === 1 ? "factura rechazada" : "facturas rechazadas"}`}
                  description="Consulta el motivo del rechazo antes de corregirla en tu sistema."
                  to="/invoices?status=REJECTED"
                  icon={XCircle}
                />
              )}
              {offlineQuery.isSuccess && offline > 0 && (
                <ActionItem
                  title={`Gestionar ${offline} en contingencia`}
                  description="Revisa los envíos pendientes y sus eventos."
                  to="/operation/contingencia"
                  icon={AlertTriangle}
                />
              )}
              {posQuery.isSuccess && missingCuis > 0 && (
                <ActionItem
                  title={`Configurar ${missingCuis} ${missingCuis === 1 ? "punto de venta" : "puntos de venta"}`}
                  description="Falta registrar su código de inicio de vigencia (CUIS)."
                  to="/company/siat"
                  icon={Plug}
                />
              )}
              {needsSetup && (
                <ActionItem
                  title="Completar configuración inicial"
                  description="Sigue los pasos para preparar tu empresa."
                  to="/setup"
                  icon={Store}
                />
              )}
              {allClear && (
                <div className="flex items-start gap-3 p-3">
                  <CheckCircle2 className="text-success mt-0.5 size-4 shrink-0" />
                  <div>
                    <p className="text-sm font-medium">
                      Sin rechazos ni contingencias pendientes
                    </p>
                    <p className="mt-1 text-xs leading-relaxed text-muted-foreground">
                      La conectividad y la vigencia de los códigos se revisan en
                      Conexión SIAT.
                    </p>
                  </div>
                </div>
              )}
              {!ready && (
                <p
                  role="status"
                  className="px-3 py-4 text-xs text-muted-foreground"
                >
                  {failed
                    ? "Parte de la información no está disponible. Reintenta para revisar todos los pendientes."
                    : "Consultando pendientes…"}
                </p>
              )}
            </section>
            <section aria-labelledby="access-title">
              <h2
                id="access-title"
                className="mb-2 px-3 text-xs font-medium text-muted-foreground"
              >
                Accesos frecuentes
              </h2>
              <ActionItem
                title="Conexión SIAT"
                description="Autorizaciones, catálogos y configuración."
                to="/company/siat"
                icon={Plug}
              />
              <ActionItem
                title="Puntos de venta"
                description="Consulta las cajas y sucursales de tu empresa."
                to="/company/points-of-sale"
                icon={Store}
              />
            </section>
          </div>
        </div>
      )}
    </div>
  )
}
