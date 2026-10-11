import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { formatPosShort } from "../lib/display-names"
import { saveBlob } from "../lib/download"
import { FormSection, QueryErrorState } from "./shared/page-parts"
import { Button } from "./ui/button"
import { Input } from "./ui/input"
import { Label } from "./ui/label"
import { Textarea } from "./ui/textarea"

export function SiatTools({ kind }: { kind: "event" | "sign" }) {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany!.company.id
  const client = useQueryClient()
  const [posId, setPosId] = useState("")
  const [xml, setXml] = useState("")
  const [reason, setReason] = useState(1)
  const [description, setDescription] = useState("")
  const [start, setStart] = useState("")
  const [end, setEnd] = useState("")
  const [cufd, setCufd] = useState("")
  const points = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId)
  })
  const selected = posId || points.data?.items[0]?.id || ""
  const operation = useMutation({
    mutationFn: async () => {
      if (!selected) throw new Error("Seleccioná un punto de venta")
      if (kind === "sign") {
        if (!host.signXml) throw new Error("Firma no disponible en este host")
        return host.signXml(selected, xml)
      }
      if (!host.registrarEventoSignificativo)
        throw new Error("Registro de eventos no disponible")
      if (end <= start)
        throw new Error(
          "El fin debe ser posterior al inicio de la contingencia"
        )
      return host.registrarEventoSignificativo(selected, {
        codigoMotivoEvento: reason,
        descripcion: description.trim(),
        cufdEvento: cufd.trim(),
        fechaHoraInicioEvento: `${start}:00.000`,
        fechaHoraFinEvento: `${end}:00.000`
      })
    },
    onSuccess: (result) => {
      if (kind === "sign") {
        const response = result.raw?.response as
          { xml_firmado?: string } | undefined
        if (response?.xml_firmado)
          saveBlob(
            new Blob([response.xml_firmado], { type: "application/xml" }),
            "factura-firmada.xml"
          )
        else {
          toast.error("La API no devolvió el XML firmado")
          return
        }
      }
      toast.success(
        kind === "sign"
          ? "XML firmado y descargado"
          : `Evento registrado${result.reception_code ? `: ${result.reception_code}` : ""}`
      )
      void client.invalidateQueries({ queryKey: ["invoices", companyId] })
    },
    onError: (error) => toast.error(error.message)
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
              onChange={(e) => setPosId(e.target.value)}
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
              <div className="grid gap-2">
                <Label htmlFor="event-description">
                  Descripción de la contingencia
                </Label>
                <Input
                  id="event-description"
                  required
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                />
              </div>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="event-start">Inicio (hora Bolivia)</Label>
                  <Input
                    id="event-start"
                    type="datetime-local"
                    required
                    value={start}
                    onChange={(e) => setStart(e.target.value)}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="event-end">Fin (hora Bolivia)</Label>
                  <Input
                    id="event-end"
                    type="datetime-local"
                    required
                    min={start}
                    value={end}
                    onChange={(e) => setEnd(e.target.value)}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="event-reason">Código del motivo SIAT</Label>
                  <Input
                    id="event-reason"
                    type="number"
                    required
                    min={1}
                    step={1}
                    value={reason}
                    onChange={(e) => setReason(Number(e.target.value))}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="event-cufd">CUFD del evento (opcional)</Label>
                  <Input
                    id="event-cufd"
                    value={cufd}
                    onChange={(e) => setCufd(e.target.value)}
                    placeholder="Usar el vigente"
                  />
                </div>
              </div>
            </>
          )}
          <Button
            type="submit"
            disabled={!selected || operation.isPending}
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
