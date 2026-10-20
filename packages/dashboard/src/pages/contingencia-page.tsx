import {
  auditDate,
  auditSelectClass,
  exportAuditCsv,
} from "../lib/operation-audit"
import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useSearchParams } from "react-router-dom"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { SiatTools } from "../components/siat-tools"
import { QueryErrorState } from "../components/shared/page-parts"
import {
  AuditGuide,
  AuditInvoiceTable,
  AuditPager,
} from "../components/operation-audit"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table"

function EventDetail({ id, companyId }: { id: string; companyId: string }) {
  const host = useDashboardHost()
  const detail = useQuery({
    queryKey: ["operation-audit", companyId, "event", id],
    queryFn: () => host.getContingencyAudit!(id),
    refetchInterval: 15000,
  })
  if (detail.isPending) return <p role="status">Cargando evento…</p>
  if (detail.isError)
    return (
      <QueryErrorState error={detail.error} onRetry={() => detail.refetch()} />
    )
  const { event: e, invoices } = detail.data
  const start = new Date(e.start_date).getTime()
  const end = e.end_date ? new Date(e.end_date).getTime() : null
  const outside = invoices.filter((invoice) => {
    const issued = new Date(invoice.issue_date).getTime()
    return issued < start || (end !== null && issued > end)
  })
  return (
    <div className="grid gap-5">
      <p className="text-sm">
        {e.is_synced
          ? "Evento registrado ante el SIAT"
          : e.end_date
            ? "Evento cerrado, pendiente de registrar ante el SIAT"
            : "Contingencia local abierta"}
        . El registro del evento no confirma la aceptación de sus facturas.
      </p>
      <dl className="grid gap-4 rounded-md border p-4 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-muted-foreground">Punto de venta</dt>
          <dd>
            {e.pos_description} · Suc {e.codigo_sucursal} · POS{" "}
            {e.codigo_punto_venta}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Recepción del evento SIAT</dt>
          <dd className="break-all font-mono select-all">
            {e.siat_event_code || "Pendiente"}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Inicio (Bolivia)</dt>
          <dd>{auditDate(e.start_date)}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Fin (Bolivia)</dt>
          <dd>{e.end_date ? auditDate(e.end_date) : "Evento abierto"}</dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-muted-foreground">Motivo / descripción</dt>
          <dd>
            {e.reason === "FALLA_SERVIDOR_SIN"
              ? "Inaccesibilidad del SIN"
              : e.reason === "FALLA_CONEXION_INTERNET"
                ? "Corte de Internet"
                : e.reason}
            {e.description && ` · ${e.description}`}
          </dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-muted-foreground">CUFD histórico del evento</dt>
          <dd className="break-all font-mono text-xs select-all">
            {e.cufd || "No disponible"}
          </dd>
        </div>
      </dl>
      {outside.length > 0 && (
        <div
          role="alert"
          className="grid gap-2 rounded-md border border-destructive/40 p-4 text-sm"
        >
          <p className="font-medium">Facturas fuera del intervalo del evento</p>
          <p>
            Estas facturas no pueden enviarse con este intervalo.
            {e.is_synced
              ? " El evento ya fue registrado ante el SIAT; requiere conciliación. Cambiar solo las fechas locales no corrige el registro enviado."
              : " Revisá las fechas de todas las facturas antes de registrar el evento."}
          </p>
          <ul className="list-inside list-disc">
            {outside.map((invoice) => (
              <li key={invoice.id}>
                <Link
                  className="underline"
                  to={`/invoices?invoice=${encodeURIComponent(invoice.id)}`}
                >
                  Factura {String(invoice.invoice_number).padStart(6, "0")}
                </Link>
                {" · "}
                {auditDate(invoice.issue_date)} (Bolivia)
              </li>
            ))}
          </ul>
        </div>
      )}
      <div className="grid gap-3 rounded-md border p-4 text-sm sm:grid-cols-3">
        <p>
          <strong>{e.offline_count}</strong> por enviar
        </p>
        <p>
          <strong>{e.sent_count + e.sending_count}</strong> por confirmar
        </p>
        <p>
          <strong>{e.accepted_count}</strong> aceptadas
        </p>
        <p>
          <strong>{e.observed_count}</strong> observadas
        </p>
        <p>
          <strong>{e.rejected_count}</strong> rechazadas
        </p>
        <p>
          <strong>{e.batch_count}</strong> lotes
        </p>
      </div>
      {e.last_error && (
        <details className="rounded-md border p-3 text-sm">
          <summary>Último problema de recuperación de este POS</summary>
          <p className="mt-2 break-words">{e.last_error}</p>
          {e.next_attempt_at && (
            <p className="mt-2 text-muted-foreground">
              Próximo intento programado: {auditDate(e.next_attempt_at)}{" "}
              (Bolivia).
            </p>
          )}
        </details>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          nativeButton={false}
          render={
            <Link
              to={`/operation/lotes?pos=${e.point_of_sale_id}&event=${e.id}`}
            />
          }
        >
          Ver lotes de este evento
        </Button>
        <Button
          variant="outline"
          onClick={() =>
            exportAuditCsv(`evento-${e.id}.csv`, [
              ["Factura", "Cliente", "Estado", "CUF", "Total"],
              ...invoices.map((i) => [
                i.invoice_number,
                i.customer_name,
                i.status,
                i.cuf,
                i.total,
              ]),
            ])
          }
        >
          Exportar facturas CSV
        </Button>
      </div>
      <h3 className="font-medium">Todas las facturas del evento</h3>
      <AuditInvoiceTable invoices={invoices} />
      <p className="break-all text-xs text-muted-foreground">
        ID local del evento: {e.id}
      </p>
    </div>
  )
}

export function ContingenciaPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const [params, setParams] = useSearchParams()
  const [toolsOpen, setToolsOpen] = useState(false)
  const [search, setSearch] = useState(params.get("q") ?? "")
  const pos = params.get("pos") ?? ""
  const status = params.get("status") ?? ""
  const page = Math.max(0, Number(params.get("page") ?? 1) - 1) || 0
  const eventId = params.get("event")
  function change(key: string, value: string) {
    setParams((old) => {
      const next = new URLSearchParams(old)
      if (value) next.set(key, value)
      else next.delete(key)
      if (key !== "event") next.delete("page")
      return next
    })
  }
  const points = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
    enabled: !!companyId,
  })
  const history = useQuery({
    queryKey: [
      "operation-audit",
      companyId,
      "events",
      pos,
      status,
      params.get("q"),
      page,
    ],
    queryFn: () =>
      host.listContingencyAudit!({
        point_of_sale_id: pos || undefined,
        status,
        q: params.get("q") || undefined,
        limit: 20,
        offset: page * 20,
      }),
    enabled: !!companyId && !!host.listContingencyAudit,
    refetchInterval: 15000,
  })
  const uncertain = useQuery({
    queryKey: ["invoices", companyId, "uncertain", pos],
    queryFn: () =>
      host.listInvoices({
        status: ["SENDING"],
        point_of_sale_id: pos || undefined,
        limit: 20,
      }),
    enabled: !!companyId,
    retry: false,
    refetchInterval: 15000,
  })
  const items = history.data?.items ?? []
  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-8 pb-12">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">
            Contingencia y auditoría
          </h1>
          <p className="text-sm text-muted-foreground">
            Seguí cada evento desde la caída del servicio hasta la confirmación
            de sus facturas.
          </p>
        </div>
        <Button onClick={() => setToolsOpen(true)}>
          Registrar evento significativo
        </Button>
      </div>
      <AuditGuide />
      <section className="grid gap-4" aria-label="Historial de contingencias">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-medium">Historial de eventos</h2>
            <p className="text-sm text-muted-foreground">
              Los eventos registrados y sus facturas aceptadas permanecen
              disponibles para auditoría.
            </p>
          </div>
          <Button
            variant="outline"
            size="sm"
            disabled={history.isFetching || !host.listContingencyAudit}
            onClick={() => history.refetch()}
          >
            Actualizar eventos
          </Button>
        </div>
        <div className="flex flex-wrap gap-2">
          <select
            aria-label="Punto de venta del historial"
            value={pos}
            onChange={(e) => change("pos", e.target.value)}
            className={auditSelectClass}
          >
            <option value="">Todos los puntos de venta</option>
            {points.data?.items.map((p) => (
              <option key={p.id} value={p.id}>
                {p.description} · Suc {p.codigo_sucursal} · POS{" "}
                {p.codigo_punto_venta}
              </option>
            ))}
          </select>
          <select
            aria-label="Registro del evento"
            value={status}
            onChange={(e) => change("status", e.target.value)}
            className={auditSelectClass}
          >
            <option value="">Todos los eventos</option>
            <option value="PENDING">Pendientes de registro</option>
            <option value="REGISTERED">Registrados ante SIAT</option>
          </select>
          <form
            className="flex flex-1 gap-2"
            onSubmit={(e) => {
              e.preventDefault()
              change("q", search)
            }}
          >
            <Input
              aria-label="Buscar evento o recepción SIAT"
              placeholder="Evento, recepción o descripción"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <Button variant="outline" type="submit">
              Buscar
            </Button>
          </form>
        </div>
        {points.isError && (
          <QueryErrorState
            error={points.error}
            onRetry={() => points.refetch()}
          />
        )}
        {!host.listContingencyAudit ? (
          <p className="rounded-md border p-4 text-sm">
            Actualizá el host para habilitar el historial de eventos.
          </p>
        ) : history.isPending ? (
          <p role="status">Cargando eventos…</p>
        ) : history.isError ? (
          <QueryErrorState
            error={history.error}
            onRetry={() => history.refetch()}
          />
        ) : (
          history.data && (
            <>
              <div className="overflow-x-auto rounded-md border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Evento / POS</TableHead>
                      <TableHead>Intervalo (Bolivia)</TableHead>
                      <TableHead>Registro SIAT</TableHead>
                      <TableHead>Facturas</TableHead>
                      <TableHead>Acciones</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {items.map((e) => (
                      <TableRow key={e.id}>
                        <TableCell>
                          <p className="font-medium">{e.pos_description}</p>
                          <p className="text-xs text-muted-foreground">
                            Suc {e.codigo_sucursal} · POS {e.codigo_punto_venta}
                          </p>
                          <p className="max-w-52 truncate text-xs text-muted-foreground">
                            {e.description || e.reason}
                          </p>
                        </TableCell>
                        <TableCell className="text-xs">
                          <p>{auditDate(e.start_date)}</p>
                          <p className="text-muted-foreground">
                            {e.end_date
                              ? `Hasta ${auditDate(e.end_date)}`
                              : "Abierto"}
                          </p>
                        </TableCell>
                        <TableCell>
                          <span className="rounded-full bg-muted px-2 py-1 text-xs">
                            {e.is_synced ? "Registrado" : "Pendiente"}
                          </span>
                          <p className="mt-2 max-w-40 break-all font-mono text-xs">
                            {e.siat_event_code || "Sin recepción del evento"}
                          </p>
                        </TableCell>
                        <TableCell className="text-xs">
                          <p>
                            {e.invoice_count} en total · {e.accepted_count}{" "}
                            aceptadas
                          </p>
                          <p className="text-muted-foreground">
                            {e.offline_count} por enviar ·{" "}
                            {e.sent_count + e.sending_count} por confirmar
                          </p>
                          {e.observed_count + e.rejected_count > 0 && (
                            <p className="text-destructive">
                              {e.observed_count + e.rejected_count} con
                              observaciones o rechazo
                            </p>
                          )}
                        </TableCell>
                        <TableCell>
                          <div className="flex flex-col items-start gap-1">
                            <Button
                              size="sm"
                              variant="outline"
                              onClick={() => change("event", e.id)}
                              aria-label={`Ver evento ${e.siat_event_code || e.id}`}
                            >
                              Ver evento
                            </Button>
                            <Link
                              className="text-xs underline underline-offset-4"
                              to={`/operation/lotes?pos=${e.point_of_sale_id}&event=${e.id}`}
                            >
                              Ver lotes ({e.batch_count})
                            </Link>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))}
                    {items.length === 0 && (
                      <TableRow>
                        <TableCell colSpan={5} className="py-8 text-center">
                          No hay eventos con estos filtros.
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </div>
              <AuditPager
                page={page}
                total={history.data.total}
                onChange={(p) =>
                  setParams((old) => {
                    const next = new URLSearchParams(old)
                    next.set("page", String(p + 1))
                    return next
                  })
                }
              />
              <Button
                className="justify-self-start"
                size="sm"
                variant="ghost"
                disabled={items.length === 0}
                onClick={() =>
                  exportAuditCsv("eventos-contingencia-pagina.csv", [
                    [
                      "Evento",
                      "POS",
                      "Inicio",
                      "Fin",
                      "Registrado SIAT",
                      "Recepción evento",
                      "CUFD",
                      "Facturas",
                      "Aceptadas",
                      "Por enviar",
                      "Por confirmar",
                    ],
                    ...items.map((e) => [
                      e.id,
                      e.pos_description,
                      auditDate(e.start_date),
                      auditDate(e.end_date),
                      e.is_synced,
                      e.siat_event_code,
                      e.cufd,
                      e.invoice_count,
                      e.accepted_count,
                      e.offline_count,
                      e.sent_count + e.sending_count,
                    ]),
                  ])
                }
              >
                Exportar página CSV
              </Button>
            </>
          )
        )}
      </section>
      <section className="grid gap-3 border-t pt-6">
        <h2 className="font-medium">Emisiones en conciliación</h2>
        <p className="text-sm text-muted-foreground">
          Una factura “Enviando” conserva su CUF mientras Supay consulta si fue
          recibida. No vuelvas a emitir esa venta.
        </p>
        {uncertain.isError ? (
          <QueryErrorState
            error={uncertain.error}
            onRetry={() => uncertain.refetch()}
          />
        ) : uncertain.isPending ? (
          <p>Cargando emisiones…</p>
        ) : (
          <>
            <p className="text-sm">
              {uncertain.data.total} emisiones por conciliar.
            </p>
            <div className="flex flex-wrap gap-2">
              {uncertain.data.items.map((i) => (
                <Link
                  className="rounded-md border px-3 py-2 text-sm underline"
                  key={i.id}
                  to={`/invoices?invoice=${i.id}`}
                >
                  Factura {String(i.invoice_number).padStart(6, "0")}
                </Link>
              ))}
            </div>
            {uncertain.data.total > 20 && (
              <Link to="/invoices?status=SENDING" className="text-sm underline">
                Ver todas las emisiones en conciliación
              </Link>
            )}
          </>
        )}
      </section>
      <Dialog open={toolsOpen} onOpenChange={setToolsOpen}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>Registrar evento significativo</DialogTitle>
            <DialogDescription>
              Revisá el POS, su CUFD histórico y el intervalo real en hora de
              Bolivia.
            </DialogDescription>
          </DialogHeader>
          <SiatTools kind="event" />
        </DialogContent>
      </Dialog>
      <Dialog
        open={!!eventId}
        onOpenChange={(open) => {
          if (!open) change("event", "")
        }}
      >
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-4xl">
          <DialogHeader>
            <DialogTitle>Auditoría del evento</DialogTitle>
            <DialogDescription>
              Registro del evento, CUFD histórico, lotes y estado actual de
              todas sus facturas.
            </DialogDescription>
          </DialogHeader>
          {eventId && host.getContingencyAudit && (
            <EventDetail
              key={`${companyId}:${eventId}`}
              id={eventId}
              companyId={companyId}
            />
          )}
        </DialogContent>
      </Dialog>
    </div>
  )
}
