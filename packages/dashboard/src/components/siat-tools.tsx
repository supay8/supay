import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { formatPosShort } from "../lib/display-names"
import { formatDateTime } from "../lib/format"
import { saveBlob } from "../lib/download"
import { FormSection, QueryErrorState } from "./shared/page-parts"
import { Button } from "./ui/button"
import { Input } from "./ui/input"
import { Label } from "./ui/label"
import { Textarea } from "./ui/textarea"

function boliviaInput(value?: string | null) {
  return value
    ? new Date(new Date(value).getTime() - 4 * 60 * 60 * 1000)
        .toISOString()
        .slice(0, 23)
    : ""
}

function eventDate(value: string) {
  // Preserve the Bolivia wall time entered in the form; only add precision.
  const withSeconds = value.length === 16 ? `${value}:00` : value
  return withSeconds.includes(".")
    ? withSeconds.padEnd(23, "0")
    : `${withSeconds}.000`
}

export function SiatTools({ kind }: { kind: "event" | "sign" }) {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany!.company.id
  const client = useQueryClient()
  const [posId, setPosId] = useState("")
  const [xml, setXml] = useState("")
  const [reason, setReason] = useState<number | null>(null)
  const [description, setDescription] = useState("")
  const [start, setStart] = useState("")
  const [end, setEnd] = useState("")
  const [cufd, setCufd] = useState("")
  const points = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
  })
  const selected = posId || points.data?.items[0]?.id || ""
  const context = useQuery({
    queryKey: ["event-context", companyId, selected],
    queryFn: () => host.getEventContext!(selected),
    enabled: kind === "event" && !!selected && !!host.getEventContext,
  })
  const pendingEvent = context.data?.event
  const eventCufd =
    context.data?.event_cufd ??
    (!pendingEvent ? context.data?.current_cufd : null)
  const selectedCufd = cufd || eventCufd?.cufd || ""
  const selectedStart = start || boliviaInput(pendingEvent?.start_date)
  const automaticEnd = !!pendingEvent && !pendingEvent.end_date && !end
  const selectedEnd =
    end ||
    boliviaInput(pendingEvent?.end_date) ||
    (automaticEnd ? boliviaInput(new Date().toISOString()) : "")
  const invoiceWindow = context.data?.invoices
  const selectedReason =
    reason ?? (pendingEvent?.reason === "FALLA_SERVIDOR_SIN" ? 2 : 1)
  const selectedDescription = description || pendingEvent?.description || ""
  const contextBlocked =
    kind === "event" &&
    !!host.getEventContext &&
    (context.isPending || context.isError || !context.data?.current_cufd)
  const refreshCufd = useMutation({
    mutationFn: () => host.requestCufd!(selected),
    onSuccess: () => {
      void context.refetch()
      toast.success("CUFD vigente actualizado")
    },
    onError: (error) => toast.error(error.message),
  })
  const operation = useMutation({
    mutationFn: async () => {
      if (!selected) throw new Error("Seleccioná un punto de venta")
      if (kind === "sign") {
        if (!host.signXml) throw new Error("Firma no disponible en este host")
        return host.signXml(selected, xml)
      }
      if (!host.registrarEventoSignificativo)
        throw new Error("Registro de eventos no disponible")
      if (contextBlocked)
        throw new Error(
          "Revisá las credenciales del punto de venta antes de registrar el evento",
        )
      if (!selectedCufd.trim())
        throw new Error(
          "Indicá el CUFD con el que se emitieron las facturas offline",
        )
      const fresh = host.getEventContext ? await context.refetch() : null
      if (fresh?.isError) throw fresh.error
      if (pendingEvent && fresh && fresh.data?.event?.id !== pendingEvent.id)
        throw new Error(
          "La contingencia de este POS cambió. Revisá los datos actualizados antes de registrar",
        )
      const submittedEnd = automaticEnd
        ? boliviaInput(new Date().toISOString())
        : selectedEnd
      if (
        !selectedStart ||
        !submittedEnd ||
        eventDate(submittedEnd) <= eventDate(selectedStart)
      )
        throw new Error(
          "El fin debe ser posterior al inicio de la contingencia",
        )
      const dates = fresh?.data?.invoices ?? invoiceWindow
      if (
        dates?.first_issue_date &&
        eventDate(selectedStart) > boliviaInput(dates.first_issue_date)
      )
        throw new Error(
          `El inicio deja fuera la primera factura: ${formatDateTime(dates.first_issue_date)} (Bolivia). Ajustá el intervalo`,
        )
      if (
        dates?.last_issue_date &&
        eventDate(submittedEnd) < boliviaInput(dates.last_issue_date)
      )
        throw new Error(
          `El fin deja fuera la última factura: ${formatDateTime(dates.last_issue_date)} (Bolivia). Ajustá el intervalo`,
        )
      return host.registrarEventoSignificativo(selected, {
        codigoMotivoEvento: selectedReason,
        descripcion: selectedDescription.trim(),
        cufdEvento: selectedCufd.trim(),
        fechaHoraInicioEvento: eventDate(selectedStart),
        fechaHoraFinEvento: eventDate(submittedEnd),
      })
    },
    onSuccess: (result) => {
      if (kind === "sign") {
        const response = result.raw?.response as
          { xml_firmado?: string } | undefined
        if (response?.xml_firmado)
          saveBlob(
            new Blob([response.xml_firmado], { type: "application/xml" }),
            "factura-firmada.xml",
          )
        else {
          toast.error("La API no devolvió el XML firmado")
          return
        }
      }
      toast.success(
        kind === "sign"
          ? "XML firmado y descargado"
          : `Evento registrado${result.reception_code ? `: ${result.reception_code}` : ""}`,
      )
      void client.invalidateQueries({ queryKey: ["invoices", companyId] })
      void client.invalidateQueries({
        queryKey: ["operation-audit", companyId],
      })
      void client.invalidateQueries({
        queryKey: ["event-context", companyId, selected],
      })
    },
    onError: (error) => toast.error(error.message),
  })
  if (
    (kind === "sign" && !host.signXml) ||
    (kind === "event" && !host.registrarEventoSignificativo)
  )
    return null
  return (
    <FormSection
      title={
        kind === "sign"
          ? "Firma digital de XML"
          : "Registrar evento significativo"
      }
      description={
        kind === "sign"
          ? "Firmá un XML con el certificado activo de la empresa. Descargá el resultado para tu integración."
          : "Registrá el intervalo real de contingencia antes de enviar sus facturas por paquete. Las horas corresponden a Bolivia (UTC−4)."
      }
    >
      {points.isError && (
        <QueryErrorState
          error={points.error}
          onRetry={() => points.refetch()}
        />
      )}
      <form
        onSubmit={(e) => {
          e.preventDefault()
          operation.mutate()
        }}
      >
        <fieldset disabled={operation.isPending} className="grid gap-4">
          <div className="grid gap-2">
            <Label htmlFor={`${kind}-pos`}>Punto de venta</Label>
            <select
              id={`${kind}-pos`}
              required
              value={selected}
              onChange={(e) => {
                setPosId(e.target.value)
                setCufd("")
                setStart("")
                setEnd("")
                setDescription("")
                setReason(null)
                operation.reset()
                refreshCufd.reset()
              }}
              className="h-10 w-full rounded-md border bg-background px-3 text-sm"
            >
              <option value="" disabled>
                Seleccioná un punto de venta
              </option>
              {points.data?.items.map((p) => (
                <option key={p.id} value={p.id}>
                  {formatPosShort(p)}
                </option>
              ))}
            </select>
          </div>
          {kind === "sign" ? (
            <div className="grid gap-2">
              <Label htmlFor="sign-xml">XML de factura</Label>
              <Textarea
                id="sign-xml"
                required
                rows={6}
                value={xml}
                onChange={(e) => setXml(e.target.value)}
                spellCheck={false}
              />
            </div>
          ) : (
            <>
              {host.getEventContext && (
                <div className="grid gap-3 rounded-md border p-3 text-sm">
                  {context.isPending && (
                    <p>Cargando CUFD y contingencia del punto de venta…</p>
                  )}
                  {context.isError && (
                    <QueryErrorState
                      error={context.error}
                      onRetry={() => context.refetch()}
                    />
                  )}
                  {context.data && (
                    <>
                      <p>
                        {pendingEvent
                          ? "Contingencia pendiente detectada. Se usará su CUFD histórico."
                          : "No hay una contingencia local pendiente. Revisá el CUFD y el intervalo antes de registrar."}
                      </p>
                      <div>
                        <p className="font-medium">
                          CUFD vigente para registrar ante el SIAT
                        </p>
                        {context.data.current_cufd ? (
                          <>
                            <p className="break-all font-mono text-xs select-all">
                              {context.data.current_cufd.cufd}
                            </p>
                            <p className="mt-1 text-xs text-muted-foreground">
                              Hasta{" "}
                              {formatDateTime(
                                context.data.current_cufd.valid_to,
                              )}{" "}
                              (Bolivia)
                            </p>
                          </>
                        ) : (
                          <p role="alert" className="text-destructive">
                            Este punto de venta no tiene CUFD vigente.
                            Actualizalo para continuar.
                          </p>
                        )}
                      </div>
                      {!context.data.current_cufd && host.requestCufd && (
                        <Button
                          type="button"
                          variant="outline"
                          disabled={refreshCufd.isPending}
                          onClick={() => refreshCufd.mutate()}
                        >
                          {refreshCufd.isPending
                            ? "Actualizando…"
                            : "Obtener CUFD vigente"}
                        </Button>
                      )}
                      {eventCufd && (
                        <p className="text-xs text-muted-foreground">
                          Vigencia original del CUFD del evento:{" "}
                          {formatDateTime(eventCufd.valid_from)} –{" "}
                          {formatDateTime(eventCufd.valid_to)} (Bolivia).
                        </p>
                      )}
                      {pendingEvent && !eventCufd && (
                        <p role="alert" className="text-destructive">
                          No se encontró el CUFD histórico. Consultá el CUFD de
                          emisión en el detalle de las facturas offline.
                        </p>
                      )}
                      {!!invoiceWindow?.count &&
                        invoiceWindow.first_issue_date &&
                        invoiceWindow.last_issue_date && (
                          <p>
                            {invoiceWindow.count} facturas vinculadas. El
                            intervalo debe cubrir desde{" "}
                            {formatDateTime(invoiceWindow.first_issue_date)}{" "}
                            hasta{" "}
                            {formatDateTime(invoiceWindow.last_issue_date)}{" "}
                            (Bolivia).
                          </p>
                        )}
                    </>
                  )}
                  {refreshCufd.isError && (
                    <p role="alert" className="text-destructive">
                      {refreshCufd.error.message}
                    </p>
                  )}
                </div>
              )}
              <div className="grid gap-2">
                <Label htmlFor="event-description">
                  Descripción de la contingencia
                </Label>
                <Input
                  id="event-description"
                  required
                  value={selectedDescription}
                  onChange={(e) => setDescription(e.target.value)}
                />
              </div>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="event-start">Inicio (hora Bolivia)</Label>
                  <Input
                    id="event-start"
                    type="datetime-local"
                    step="0.001"
                    required
                    max={
                      boliviaInput(invoiceWindow?.first_issue_date) || undefined
                    }
                    value={selectedStart}
                    onChange={(e) => setStart(e.target.value)}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="event-end">Fin (hora Bolivia)</Label>
                  <Input
                    id="event-end"
                    type="datetime-local"
                    step="0.001"
                    required
                    min={
                      boliviaInput(invoiceWindow?.last_issue_date) ||
                      selectedStart
                    }
                    value={selectedEnd}
                    onChange={(e) => setEnd(e.target.value)}
                  />
                  {pendingEvent && !pendingEvent.end_date && (
                    <>
                      <p className="text-xs text-muted-foreground">
                        {automaticEnd
                          ? "El fin se actualizará a la hora de registrar. Podés ingresar una hora manualmente."
                          : "La hora elegida debe incluir todas las facturas vinculadas."}
                      </p>
                      {!automaticEnd && (
                        <Button
                          type="button"
                          variant="outline"
                          onClick={() => setEnd("")}
                        >
                          Usar la hora del registro
                        </Button>
                      )}
                    </>
                  )}
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="event-reason">Código del motivo SIAT</Label>
                  <Input
                    id="event-reason"
                    type="number"
                    required
                    min={1}
                    step={1}
                    value={selectedReason}
                    onChange={(e) => setReason(Number(e.target.value))}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="event-cufd">
                    CUFD de las facturas offline
                  </Label>
                  <Input
                    id="event-cufd"
                    required
                    value={selectedCufd}
                    onChange={(e) => setCufd(e.target.value)}
                    placeholder="CUFD de emisión de las facturas en contingencia"
                  />
                  <p className="text-xs text-muted-foreground">
                    Debe coincidir con el CUFD de emisión que figura en el
                    detalle SIAT de esas facturas.
                  </p>
                </div>
              </div>
            </>
          )}
          <Button
            type="submit"
            disabled={
              !selected ||
              operation.isPending ||
              refreshCufd.isPending ||
              contextBlocked
            }
            className="justify-self-start"
          >
            {operation.isPending
              ? "Procesando…"
              : kind === "sign"
                ? "Firmar y descargar"
                : "Registrar evento"}
          </Button>
        </fieldset>
      </form>
      {operation.isError && (
        <p role="alert" className="mt-3 text-sm text-destructive">
          {operation.error.message}
        </p>
      )}
    </FormSection>
  )
}
