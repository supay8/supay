import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useSearchParams } from "react-router-dom"
import { toast } from "sonner"
import { useAuth } from "../auth-context"
import { useDashboardHost } from "../host-context"
import type { AuditInvoice, AuditMessage, BatchAudit } from "../lib/types"
import { formatCurrency } from "../lib/format"
import {
  auditDate,
  auditSelectClass,
  exportAuditCsv,
} from "../lib/operation-audit"
import { saveBlob } from "../lib/download"
import { Button } from "./ui/button"
import { Input } from "./ui/input"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "./ui/dialog"
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "./ui/table"
import { QueryErrorState } from "./shared/page-parts"
import { StatusBadge } from "./invoices/status-badge"

export function AuditGuide() {
  return (
    <div className="grid gap-2 rounded-lg border bg-muted/20 p-4 text-sm sm:grid-cols-3">
      <p>
        <strong>1. En contingencia</strong>
        <br />
        <span className="text-muted-foreground">
          Factura guardada, pendiente de envío.
        </span>
      </p>
      <p>
        <strong>2. Enviada · 901</strong>
        <br />
        <span className="text-muted-foreground">
          Recepción del paquete; falta confirmar su validación.
        </span>
      </p>
      <p>
        <strong>3. Aceptada · 908</strong>
        <br />
        <span className="text-muted-foreground">
          Aceptación confirmada por el SIAT. Un 904 requiere revisar
          observaciones.
        </span>
      </p>
    </div>
  )
}

export function BatchAuditStatus({ batch }: { batch: BatchAudit }) {
  const accepted = batch.status === "ACCEPTED"
  const label = accepted
    ? "Aceptado por SIAT"
    : batch.status === "REJECTED"
      ? "Rechazado"
      : batch.last_siat_code === 904
        ? "Con observaciones"
        : batch.status === "UNKNOWN"
          ? "Recepción por conciliar"
          : batch.status === "SENDING"
            ? "Envío en curso"
            : "Pendiente de validación"
  return (
    <span
      className={`inline-flex rounded-full px-2 py-1 text-xs font-medium ${accepted ? "bg-success/10 text-success" : batch.status === "REJECTED" || batch.last_siat_code === 904 ? "bg-destructive/10 text-destructive" : "bg-muted text-foreground"}`}
    >
      {label}
    </span>
  )
}

export function AuditPager({
  page,
  total,
  onChange,
}: {
  page: number
  total: number
  onChange: (page: number) => void
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 text-sm">
      <p className="text-muted-foreground">
        {total} registro{total === 1 ? "" : "s"} · Página {page + 1} de{" "}
        {Math.max(1, Math.ceil(total / 20))}
      </p>
      <div className="flex gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={page === 0}
          onClick={() => onChange(page - 1)}
        >
          Anterior
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={(page + 1) * 20 >= total}
          onClick={() => onChange(page + 1)}
        >
          Siguiente
        </Button>
      </div>
    </div>
  )
}

export function AuditInvoiceTable({
  invoices,
  withPosition = false,
}: {
  invoices: AuditInvoice[]
  withPosition?: boolean
}) {
  return (
    <div className="overflow-x-auto rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            {withPosition && <TableHead>Archivo</TableHead>}
            <TableHead>Factura / cliente</TableHead>
            <TableHead>Estado actual</TableHead>
            <TableHead>CUF</TableHead>
            <TableHead className="text-right">Total</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {invoices.map((i) => (
            <TableRow key={i.id}>
              {withPosition && <TableCell>{i.position + 1}</TableCell>}
              <TableCell>
                <Link
                  className="font-medium underline underline-offset-4"
                  to={`/invoices?invoice=${encodeURIComponent(i.id)}`}
                >
                  N° {String(i.invoice_number).padStart(6, "0")}
                </Link>
                <p className="text-xs text-muted-foreground">
                  {i.customer_name}
                </p>
              </TableCell>
              <TableCell>
                <StatusBadge status={i.status} />
              </TableCell>
              <TableCell>
                <span className="block max-w-52 break-all font-mono text-xs select-all">
                  {i.cuf || "Sin CUF"}
                </span>
              </TableCell>
              <TableCell className="text-right">
                {formatCurrency(i.total)}
              </TableCell>
            </TableRow>
          ))}
          {invoices.length === 0 && (
            <TableRow>
              <TableCell colSpan={withPosition ? 5 : 4}>
                No hay facturas vinculadas a este registro.
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  )
}

export function AuditMessages({
  messages,
}: {
  messages: AuditMessage[] | string | null | undefined
}) {
  let parsed = messages
  if (typeof parsed === "string") {
    try {
      parsed = JSON.parse(parsed) as AuditMessage[]
    } catch {
      return <p className="break-words text-sm">{String(parsed)}</p>
    }
  }
  if (!Array.isArray(parsed) || parsed.length === 0)
    return (
      <p className="text-xs text-muted-foreground">
        Sin observaciones en esta respuesta.
      </p>
    )
  return (
    <ul className="grid gap-1 text-sm">
      {parsed.map((m, index) => (
        <li key={index}>
          <span className="font-mono">{m.codigo}</span>: {m.descripcion}
          {m.numero_archivo != null && (
            <span> · Archivo {m.numero_archivo}</span>
          )}
          {m.numero_detalle != null && (
            <span> · Detalle {m.numero_detalle}</span>
          )}
        </li>
      ))}
    </ul>
  )
}

function BatchDetail({ id, companyId }: { id: string; companyId: string }) {
  const host = useDashboardHost()
  const client = useQueryClient()
  const detail = useQuery({
    queryKey: ["operation-audit", companyId, "batch", id],
    queryFn: () => host.getBatchAudit!(id),
    refetchInterval: 15000,
  })
  const validation = useMutation({
    mutationFn: () => {
      const batch = detail.data!.batch
      const validate =
        batch.type === "PAQUETE" ? host.validarPaquete : host.validarMasiva
      if (!validate)
        throw new Error("La validación no está disponible en este host")
      return validate(batch.id)
    },
    onSuccess: async (result) => {
      await Promise.all([
        client.invalidateQueries({ queryKey: ["operation-audit", companyId] }),
        client.invalidateQueries({ queryKey: ["invoices", companyId] }),
      ])
      if (result.ok && result.status === "ACCEPTED" && result.siat_code === 908)
        toast.success(result.message ?? "Aceptación confirmada por SIAT")
      else
        toast.info(
          result.message ?? "Consulta realizada. Revisá el resultado del SIAT."
        )
    },
    onError: (error) => toast.error(error.message),
  })
  if (detail.isPending) return <p role="status">Cargando auditoría del lote…</p>
  if (detail.isError)
    return (
      <QueryErrorState error={detail.error} onRetry={() => detail.refetch()} />
    )
  const { batch, invoices, checks } = detail.data
  const canValidate =
    !!batch.reception_code &&
    !["ACCEPTED", "REJECTED", "SENDING", "UNKNOWN"].includes(batch.status)
  return (
    <div className="grid gap-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <BatchAuditStatus batch={batch} />
        <Button
          disabled={!canValidate || validation.isPending}
          onClick={() => validation.mutate()}
        >
          {validation.isPending
            ? "Consultando SIAT…"
            : "Consultar validación SIAT"}
        </Button>
      </div>
      {!batch.reception_code && (
        <p className="rounded-md border p-3 text-sm">
          No se confirmó un código de recepción. Este envío requiere
          conciliación; revisá los CUF antes de realizar otro envío.
        </p>
      )}
      {batch.status !== "ACCEPTED" && (
        <p className="text-sm text-muted-foreground">
          El envío y el registro del evento no prueban la aceptación de las
          facturas. La aceptación se confirma con la validación del SIAT.
        </p>
      )}
      {validation.isError && (
        <p role="alert" className="text-sm text-destructive">
          {validation.error.message}
        </p>
      )}
      {validation.data && (
        <p role="status" className="rounded-md border p-3 text-sm">
          {validation.data.message}
        </p>
      )}
      <dl className="grid gap-4 rounded-md border p-4 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-muted-foreground">Recepción SIAT</dt>
          <dd className="break-all font-mono select-all">
            {batch.reception_code || "Sin confirmar"}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Punto de venta</dt>
          <dd>
            {batch.pos_description} · Suc {batch.codigo_sucursal} · POS{" "}
            {batch.codigo_punto_venta}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Enviado (Bolivia)</dt>
          <dd>{auditDate(batch.sent_at)}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Última consulta (Bolivia)</dt>
          <dd>
            {auditDate(batch.last_check_at)}
            {batch.last_siat_code != null &&
              ` · Código ${batch.last_siat_code}`}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Evento SIAT</dt>
          <dd>{batch.event_code ?? "No corresponde"}</dd>
        </div>
        <div>
          <dt className="text-muted-foreground">Sector / documentos</dt>
          <dd>
            {batch.sector} / {batch.invoice_count}
          </dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-muted-foreground">CUFD del envío</dt>
          <dd className="break-all font-mono text-xs select-all">
            {batch.cufd || "No disponible"}
          </dd>
        </div>
      </dl>
      <section className="grid gap-3">
        <h3 className="font-medium">Facturas incluidas en el envío original</h3>
        <AuditInvoiceTable invoices={invoices} withPosition />
      </section>
      <section className="grid gap-3">
        <h3 className="font-medium">Historial de consultas al SIAT</h3>
        {checks.length === 0 ? (
          <div className="rounded-md border p-3 text-sm">
            <p>No hay consultas registradas en el nuevo historial.</p>
            <p className="text-muted-foreground">
              Los envíos anteriores conservan su estado y última consulta; las
              nuevas validaciones se registran desde esta versión.
            </p>
            <AuditMessages messages={batch.messages} />
          </div>
        ) : (
          <ol className="grid gap-3">
            {checks.map((c) => (
              <li key={c.id} className="rounded-md border p-3">
                <p className="mb-2 text-sm font-medium">
                  {auditDate(c.checked_at)} · SIAT {c.siat_code} ·{" "}
                  {c.siat_code === 908 && c.transaccion
                    ? "Validación confirmada"
                    : c.siat_code === 904
                      ? "Con observaciones"
                      : c.siat_code === 901
                        ? "En procesamiento"
                        : "Revisar respuesta"}
                </p>
                <AuditMessages messages={c.messages} />
              </li>
            ))}
          </ol>
        )}
      </section>
      <details className="rounded-md border p-3 text-sm">
        <summary>Identidad del lote y hash</summary>
        <p className="mt-2 break-all font-mono text-xs">
          {batch.id}
          <br />
          SHA-256: {batch.hash || "No disponible"}
        </p>
      </details>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          onClick={() =>
            exportAuditCsv(`lote-${batch.id}.csv`, [
              ["Factura", "Cliente", "Estado", "CUF", "Total", "Archivo"],
              ...invoices.map((i) => [
                i.invoice_number,
                i.customer_name,
                i.status,
                i.cuf,
                i.total,
                i.position + 1,
              ]),
            ])
          }
        >
          Exportar facturas CSV
        </Button>
        <Button
          variant="outline"
          onClick={() =>
            saveBlob(
              new Blob([JSON.stringify(detail.data, null, 2)], {
                type: "application/json",
              }),
              `auditoria-lote-${batch.id}.json`
            )
          }
        >
          Descargar auditoría JSON
        </Button>
      </div>
    </div>
  )
}

export function BatchHistory({ pointOfSaleId }: { pointOfSaleId: string }) {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const [params, setParams] = useSearchParams()
  const [search, setSearch] = useState(params.get("q") ?? "")
  const status = params.get("batch_status") ?? ""
  const page = Math.max(0, Number(params.get("page") ?? 1) - 1) || 0
  const eventId = params.get("event") ?? undefined
  const id = params.get("batch")
  function change(key: string, value: string) {
    setParams((p) => {
      const next = new URLSearchParams(p)
      if (value) next.set(key, value)
      else next.delete(key)
      if (key !== "batch") next.delete("page")
      return next
    })
  }
  const history = useQuery({
    queryKey: [
      "operation-audit",
      companyId,
      "batches",
      pointOfSaleId,
      eventId,
      status,
      params.get("q"),
      page,
    ],
    queryFn: () =>
      host.listBatchAudit!({
        point_of_sale_id: pointOfSaleId,
        event_id: eventId,
        status,
        q: params.get("q") || undefined,
        limit: 20,
        offset: page * 20,
      }),
    enabled: !!companyId && !!pointOfSaleId && !!host.listBatchAudit,
    refetchInterval: 15000,
  })
  if (!host.listBatchAudit || !host.getBatchAudit)
    return (
      <p className="rounded-md border p-4 text-sm">
        Este host todavía no ofrece el historial de lotes. Actualizá la conexión
        para habilitar la auditoría.
      </p>
    )
  const items = history.data?.items ?? []
  return (
    <section className="grid gap-4" aria-label="Historial de lotes">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="font-medium">Historial de envíos y validaciones</h2>
          <p className="text-sm text-muted-foreground">
            Incluye lotes pendientes, aceptados y observados de este POS. Los
            envíos permanecen visibles al recargar.
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={() => history.refetch()}
          disabled={history.isFetching}
        >
          Actualizar historial
        </Button>
      </div>
      {eventId && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border p-3 text-sm">
          <p>
            Filtrando por evento: <span className="font-mono">{eventId}</span>
          </p>
          <Button variant="ghost" size="sm" onClick={() => change("event", "")}>
            Ver todos los eventos
          </Button>
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <form
          className="flex flex-1 gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            change("q", search)
          }}
        >
          <Input
            aria-label="Buscar lote o recepción SIAT"
            placeholder="Buscar lote o recepción SIAT"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <Button variant="outline" type="submit">
            Buscar
          </Button>
        </form>
        <select
          aria-label="Estado del lote"
          className={auditSelectClass}
          value={status}
          onChange={(e) => change("batch_status", e.target.value)}
        >
          <option value="">Todos los estados</option>
          <option value="WAITING">Pendientes de validación</option>
          <option value="ACCEPTED">Aceptados</option>
          <option value="OBSERVED">Con observaciones</option>
          <option value="REJECTED">Rechazados</option>
          <option value="UNKNOWN">Recepción por conciliar</option>
        </select>
      </div>
      {history.isPending && <p role="status">Cargando historial…</p>}
      {history.isError && (
        <QueryErrorState
          error={history.error}
          onRetry={() => history.refetch()}
        />
      )}
      {history.data && (
        <>
          <div className="overflow-x-auto rounded-md border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Envío (Bolivia)</TableHead>
                  <TableHead>Recepción / tipo</TableHead>
                  <TableHead>Facturas</TableHead>
                  <TableHead>Validación SIAT</TableHead>
                  <TableHead>Acción</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((b) => (
                  <TableRow key={b.id}>
                    <TableCell>{auditDate(b.sent_at)}</TableCell>
                    <TableCell>
                      <p className="max-w-60 break-all font-mono text-xs">
                        {b.reception_code || "Sin recepción confirmada"}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        {b.type === "PAQUETE" ? "Contingencia" : "Masiva"} ·
                        Sector {b.sector}
                      </p>
                    </TableCell>
                    <TableCell>{b.invoice_count}</TableCell>
                    <TableCell>
                      <BatchAuditStatus batch={b} />
                      <p className="mt-1 text-xs text-muted-foreground">
                        {b.last_siat_code != null
                          ? `SIAT ${b.last_siat_code} · `
                          : ""}
                        {b.last_check_at
                          ? auditDate(b.last_check_at)
                          : "Aún sin consulta de validación"}
                      </p>
                    </TableCell>
                    <TableCell>
                      <Button
                        variant="outline"
                        size="sm"
                        aria-label={`Ver lote ${b.reception_code || b.id}`}
                        onClick={() => change("batch", b.id)}
                      >
                        Ver y validar
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
                {items.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={5} className="py-8 text-center">
                      No hay lotes con estos filtros.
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
            variant="ghost"
            size="sm"
            disabled={items.length === 0}
            onClick={() =>
              exportAuditCsv("historial-lotes-pagina.csv", [
                [
                  "Lote",
                  "Recepción SIAT",
                  "POS",
                  "Estado",
                  "Código SIAT",
                  "Enviado",
                  "Última consulta",
                  "Facturas",
                  "Evento",
                ],
                ...items.map((b) => [
                  b.id,
                  b.reception_code,
                  b.pos_description,
                  b.status,
                  b.last_siat_code,
                  auditDate(b.sent_at),
                  auditDate(b.last_check_at),
                  b.invoice_count,
                  b.event_id,
                ]),
              ])
            }
          >
            Exportar página CSV
          </Button>
        </>
      )}
      <Dialog
        open={!!id}
        onOpenChange={(open) => {
          if (!open) change("batch", "")
        }}
      >
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-4xl">
          <DialogHeader>
            <DialogTitle>Auditoría del lote</DialogTitle>
            <DialogDescription>
              Recepción, facturas incluidas y confirmaciones del SIAT. Horas de
              Bolivia.
            </DialogDescription>
          </DialogHeader>
          {id && (
            <BatchDetail
              key={`${companyId}:${id}`}
              id={id}
              companyId={companyId}
            />
          )}
        </DialogContent>
      </Dialog>
    </section>
  )
}
