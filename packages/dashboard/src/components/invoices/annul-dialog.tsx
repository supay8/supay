import { useMemo, useState } from "react"
import { useDashboardHost } from "../../host-context"
import { useAuth } from "../../auth-context"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"

import { ApiError } from "../../host"
import { MOTIVOS_ANULACION } from "../../lib/invoice-status"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../../components/ui/alert-dialog"
import { Label } from "../../components/ui/label"
import { RadioGroup, RadioGroupItem } from "../../components/ui/radio-group"

interface AnnulDialogProps {
  invoiceId: string | null
  invoiceNumber: number | null
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function AnnulDialog({
  invoiceId,
  invoiceNumber,
  open,
  onOpenChange,
}: AnnulDialogProps) {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const catalog = useQuery({
    queryKey: ["company-catalog", companyId, "motivos-anulacion"],
    queryFn: () =>
      host.getCompanyCatalog?.(companyId, "motivos-anulacion") ??
      Promise.resolve({ items: [] }),
    enabled: open && companyId !== "",
    staleTime: 5 * 60 * 1000,
  })
  const motivos = useMemo(() => {
    const items = (catalog.data as { items?: { codigo?: number; descripcion?: string }[] } | undefined)?.items ?? []
    const synced = items
      .filter((i) => typeof i.codigo === "number" && i.codigo > 0)
      .map((i) => ({ codigo: i.codigo as number, label: capitalize(i.descripcion ?? String(i.codigo)) }))
    return synced.length > 0 ? synced : MOTIVOS_ANULACION
  }, [catalog.data])
  const [selected, setMotivo] = useState<string | null>(null)
  // Si la selección no pertenece al catálogo vigente, se usa el primer motivo.
  const motivo = motivos.some((m) => String(m.codigo) === selected)
    ? (selected as string)
    : String(motivos[0].codigo)
  const queryClient = useQueryClient()

  const mutation = useMutation({
    mutationFn: () => host.annulInvoice(invoiceId!, Number(motivo)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["invoices", companyId] })
      toast.success(`Factura ${invoiceNumber} anulada ante el SIAT`)
      onOpenChange(false)
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo anular la factura"
      )
    },
  })

  return (
    <AlertDialog open={open} onOpenChange={onOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>¿Anular la factura {invoiceNumber}?</AlertDialogTitle>
          <AlertDialogDescription>
            La factura quedará anulada oficialmente ante el SIAT. Esta acción se
            informa a Impuestos.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <RadioGroup value={motivo} onValueChange={setMotivo} className="gap-2">
          {motivos.map((m) => (
            <Label
              key={m.codigo}
              className="flex cursor-pointer items-start gap-2 rounded-md border p-3 font-normal has-[button[data-state=checked]]:border-ring"
            >
              <RadioGroupItem value={String(m.codigo)} className="mt-0.5" />
              <span>{m.label}</span>
            </Label>
          ))}
        </RadioGroup>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancelar</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={mutation.isPending}
            onClick={(event) => {
              event.preventDefault()
              mutation.mutate()
            }}
          >
            Anular definitivamente
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

function capitalize(text: string) {
  const lower = text.toLocaleLowerCase("es")
  return lower.charAt(0).toLocaleUpperCase("es") + lower.slice(1)
}
