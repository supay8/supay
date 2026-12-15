import { useEffect, useRef, useState } from "react"
import { CopyId } from "../copy-id"
import { useDashboardHost } from "../../host-context"
import { useAuth } from "../../auth-context"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check, Copy, Download, ExternalLink, FileText } from "lucide-react"
import { toast } from "sonner"

import { ApiError } from "../../host"
import { formatCurrency, formatDateTime } from "../../lib/format"
import {
  formatCustomer,
  formatInvoiceTitle,
  formatPosShort,
} from "../../lib/display-names"
import { saveBlob } from "../../lib/download"
import { cn } from "../../lib/utils"
import type { Invoice } from "../../lib/types"
import { INVOICE_STATUS_DESCRIPTIONS } from "../../lib/invoice-status"
import { StatusBadge } from "../../components/invoices/status-badge"
import { AnnulDialog } from "../../components/invoices/annul-dialog"
import { Alert, AlertDescription, AlertTitle } from "../../components/ui/alert"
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
import { Button } from "../../components/ui/button"
import { Label } from "../../components/ui/label"
import { ScrollArea } from "../../components/ui/scroll-area"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "../../components/ui/dialog"
import { Skeleton } from "../../components/ui/skeleton"
import { Spinner } from "../../components/ui/spinner"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../../components/ui/table"
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "../../components/ui/tabs"

/** Estados con CUF cuya representación gráfica puede generarse. */
const PRINTABLE_STATUSES: Invoice["status"][] = [
  "ACCEPTED",
  "SENT",
  "OBSERVED",
  "CANCELLED",
  "OFFLINE",
]

function DetailRow({
  label,
  value,
}: {
  label: string
  value: React.ReactNode
}) {
  return (
    <div className="flex items-start justify-between gap-4 text-[13px]">
      <span className="text-muted-foreground">{label}</span>
      <span className="text-right font-medium">{value}</span>
    </div>
  )
}

interface InvoiceDetailSheetProps {
  invoiceId: string | null
  onOpenChange: (open: boolean) => void
}

/** Detalle de factura en un diálogo con vista previa del PDF. */
export function InvoiceDetailSheet({
  invoiceId,
  onOpenChange,
}: InvoiceDetailSheetProps) {
  const host = useDashboardHost()
  const [annulOpen, setAnnulOpen] = useState(false)
  const [revertOpen, setRevertOpen] = useState(false)
  const [copied, setCopied] = useState(false)
  const queryClient = useQueryClient()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""

  const detail = useQuery({
    queryKey: ["invoices", companyId, invoiceId],
    queryFn: () => host.getInvoice(invoiceId!),
    enabled: invoiceId !== null,
    refetchInterval: (query) =>
      query.state.data &&
      ["PENDING", "SENDING"].includes(query.state.data.status)
        ? 4000
        : false,
  })

  const revertMutation = useMutation({
    mutationFn: () => host.revertAnnul(invoiceId!),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["invoices", companyId] })
      toast.success("Anulación revertida")
      setRevertOpen(false)
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo revertir la anulación"
      )
    },
  })

  const siatVerifyMutation = useMutation({
    mutationFn: () => host.getSiatStatus(invoiceId!),
    onSuccess: (data) => {
      queryClient.invalidateQueries({ queryKey: ["invoices", companyId] })
      const msg =
        data && typeof data === "object" && "estado" in data
          ? String((data as Record<string, unknown>)["estado"])
          : "Estado actualizado desde el SIAT"
      toast.success(msg)
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo verificar ante el SIAT"
      )
    },
  })

  const downloadMutation = useMutation({
    mutationFn: async (format: "pdf" | "xml") => {
      const id = invoiceId!
      const blob =
        format === "pdf"
          ? await host.downloadInvoicePdf(id)
          : await host.downloadInvoiceXml!(id)
      const num = invoice
        ? formatInvoiceTitle(invoice).replace("N° ", "")
        : "sin-numero"
      saveBlob(blob, `factura-${num}.${format}`)
    },
    onError: (error) => {
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo descargar el comprobante"
      )
    },
  })

  const invoice: Invoice | undefined = detail.data
  const printable =
    invoice !== undefined &&
    Boolean(invoice.cuf) &&
    PRINTABLE_STATUSES.includes(invoice.status)

  const pdf = useQuery({
    queryKey: ["invoice-pdf", companyId, invoiceId, invoice?.status],
    queryFn: async () => {
      const blob = await host.downloadInvoicePdf(invoiceId!)
      return blob.type === "application/pdf"
        ? blob
        : new Blob([blob], { type: "application/pdf" })
    },
    enabled: invoiceId !== null && printable,
    staleTime: 5 * 60_000,
    retry: 1,
  })
  // El iframe recibe una URL de objeto propia del efecto: se crea y revoca
  // en el mismo ciclo (seguro con StrictMode y al cambiar de factura).
  const pdfFrame = useRef<HTMLIFrameElement>(null)
  useEffect(() => {
    const frame = pdfFrame.current
    if (!pdf.data || !frame) return
    const url = URL.createObjectURL(pdf.data)
    frame.src = url
    return () => {
      frame.removeAttribute("src")
      URL.revokeObjectURL(url)
    }
  }, [pdf.data, printable])
  function openPdf() {
    if (!pdf.data) return
    const url = URL.createObjectURL(pdf.data)
    window.open(url, "_blank", "noopener")
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  }

  async function copyCuf(cuf: string) {
    try {
      await navigator.clipboard.writeText(cuf)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      toast.error("No se pudo copiar. Seleccioná el CUF y copialo manualmente.")
    }
  }

  return (
    <>
      <Dialog open={invoiceId !== null} onOpenChange={onOpenChange}>
        <DialogContent
          className={cn(
            "flex max-h-[90dvh] flex-col gap-0 overflow-hidden p-0",
            printable ? "h-[90dvh] sm:max-w-5xl lg:h-auto" : "sm:max-w-md"
          )}
        >
          <DialogHeader className="border-b px-5 py-4 pr-12">
            <div className="flex items-center justify-between gap-3">
              <DialogTitle className="text-sm font-medium">
                {invoice ? `Factura ${formatInvoiceTitle(invoice)}` : "Factura"}
              </DialogTitle>
              {invoice && <StatusBadge status={invoice.status} />}
            </div>
          </DialogHeader>

          {detail.isPending && (
            <div className="flex flex-col gap-3 p-5">
              {[...Array(6)].map((_, i) => (
                <Skeleton key={i} className="h-5 w-full" />
              ))}
            </div>
          )}

          {detail.isError && (
            <div className="p-5">
              <Alert variant="destructive">
                <AlertTitle>No se pudo cargar el detalle</AlertTitle>
                <AlertDescription>
                  {detail.error instanceof ApiError
                    ? detail.error.message
                    : String(detail.error)}
                </AlertDescription>
              </Alert>
            </div>
          )}

          {invoice && (
            <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
              {printable && (
                <section
                  aria-label="Vista previa del PDF"
                  className="flex h-[42dvh] shrink-0 flex-col border-b bg-surface lg:h-auto lg:min-h-[70dvh] lg:flex-1 lg:border-r lg:border-b-0"
                >
                  <div className="flex items-center justify-between gap-2 border-b px-4 py-2">
                    <span className="flex items-center gap-2 text-xs text-muted-foreground">
                      <FileText className="size-3.5" />
                      Representación gráfica
                    </span>
                    <div className="flex items-center gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={!pdf.data}
                        onClick={openPdf}
                      >
                        <ExternalLink data-icon="inline-start" />
                        Abrir
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={downloadMutation.isPending}
                        onClick={() => downloadMutation.mutate("pdf")}
                      >
                        <Download data-icon="inline-start" />
                        Descargar
                      </Button>
                    </div>
                  </div>
                  <div className="relative min-h-0 flex-1">
                    {pdf.isPending && (
                      <div className="absolute inset-0 flex items-center justify-center gap-2 text-sm text-muted-foreground">
                        <Spinner className="size-4" />
                        Generando vista previa…
                      </div>
                    )}
                    {pdf.isError && (
                      <div className="p-4">
                        <Alert variant="destructive">
                          <AlertTitle>No se pudo mostrar el PDF</AlertTitle>
                          <AlertDescription>
                            {pdf.error instanceof ApiError
                              ? pdf.error.message
                              : "Intenta de nuevo o descárgalo."}
                          </AlertDescription>
                        </Alert>
                        <Button
                          size="sm"
                          variant="outline"
                          className="mt-3"
                          onClick={() => pdf.refetch()}
                        >
                          Reintentar
                        </Button>
                      </div>
                    )}
                    <iframe
                      ref={pdfFrame}
                      title={`PDF de la factura ${formatInvoiceTitle(invoice)}`}
                      className={cn(
                        "absolute inset-0 size-full",
                        !pdf.data && "invisible"
                      )}
                    />
                  </div>
                </section>
              )}
              <div className="flex min-h-0 flex-1 flex-col lg:w-[400px] lg:flex-none">
              <Tabs
                defaultValue="resumen"
                className="flex min-h-0 flex-1 flex-col gap-0"
              >
                <div className="border-b px-5 pt-3">
                  <TabsList className="h-8 text-xs">
                    <TabsTrigger value="resumen">Resumen</TabsTrigger>
                    <TabsTrigger value="items">
                      Ítems ({invoice.items.length})
                    </TabsTrigger>
                    <TabsTrigger value="siat">SIAT</TabsTrigger>
                  </TabsList>
                </div>

                <ScrollArea className="min-h-0 flex-1">
                  <TabsContent
                    value="resumen"
                    className="mt-0 flex flex-col gap-4 p-5"
                  >
                    <div
                      className="rounded-lg border bg-surface p-4"
                      aria-label="Estado fiscal"
                    >
                      <p className="text-xs font-semibold">
                        Qué significa este estado
                      </p>
                      <p className="mt-2 text-xs leading-relaxed text-muted-foreground">
                        {INVOICE_STATUS_DESCRIPTIONS[invoice.status]}
                      </p>
                    </div>
                    <DetailRow
                      label="Factura"
                      value={formatInvoiceTitle(invoice)}
                    />
                    <DetailRow
                      label="Cliente"
                      value={formatCustomer(invoice.customer)}
                    />
                    <DetailRow
                      label="Punto de venta"
                      value={
                        invoice.point_of_sale?.id
                          ? formatPosShort(invoice.point_of_sale)
                          : invoice.point_of_sale_id || "No disponible"
                      }
                    />
                    <DetailRow
                      label="Emisión"
                      value={formatDateTime(invoice.issue_date)}
                    />
                    <details className="rounded-lg border p-3">
                      <summary className="cursor-pointer rounded text-xs font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring">
                        Identificadores para API / SDK
                      </summary>
                      <div className="mt-3 grid gap-3">
                        <div className="grid gap-1">
                          <span className="text-[11px] text-muted-foreground">
                            invoiceId
                          </span>
                          <CopyId value={invoice.id} label="invoiceId" />
                        </div>
                        <div className="grid gap-1">
                          <span className="text-[11px] text-muted-foreground">
                            posId
                          </span>
                          <CopyId
                            value={invoice.point_of_sale_id}
                            label="posId"
                          />
                        </div>
                        <div className="grid gap-1">
                          <span className="text-[11px] text-muted-foreground">
                            branchId
                          </span>
                          <CopyId
                            value={invoice.point_of_sale?.branch_id}
                            label="branchId"
                          />
                        </div>
                      </div>
                    </details>
                    {invoice.fecha_anulacion && (
                      <DetailRow
                        label="Anulada"
                        value={formatDateTime(invoice.fecha_anulacion)}
                      />
                    )}
                    <div className="my-2 border-t" />
                    <DetailRow
                      label="Subtotal"
                      value={formatCurrency(invoice.subtotal)}
                    />
                    {invoice.discount > 0 && (
                      <DetailRow
                        label="Descuento"
                        value={`−${formatCurrency(invoice.discount)}`}
                      />
                    )}
                    <DetailRow
                      label="Total"
                      value={
                        <span className="text-base">
                          {formatCurrency(invoice.total)}
                        </span>
                      }
                    />
                  </TabsContent>

                  <TabsContent value="items" className="mt-0 p-4">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>Descripción</TableHead>
                          <TableHead className="text-right">Cant.</TableHead>
                          <TableHead className="text-right">Subtotal</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {invoice.items.map((item) => (
                          <TableRow key={item.id}>
                            <TableCell>{item.description}</TableCell>
                            <TableCell className="text-right">
                              {item.quantity}
                            </TableCell>
                            <TableCell className="text-right">
                              {formatCurrency(item.subtotal)}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </TabsContent>

                  <TabsContent
                    value="siat"
                    className="mt-0 flex flex-col gap-3 p-5"
                  >
                    {invoice.cufd_record?.cufd && (
                      <div className="grid gap-1 rounded-md border p-3">
                        <Label className="text-xs text-muted-foreground">
                          CUFD de emisión
                        </Label>
                        <p className="break-all font-mono text-xs select-all">
                          {invoice.cufd_record.cufd}
                        </p>
                        <p className="text-xs text-muted-foreground">
                          Vigencia original:{" "}
                          {formatDateTime(invoice.cufd_record.valid_from)} –{" "}
                          {formatDateTime(invoice.cufd_record.valid_to)}{" "}
                          (Bolivia)
                        </p>
                      </div>
                    )}
                    {invoice.cuf ? (
                      <div className="flex items-center justify-between gap-3 rounded-md border p-3">
                        <div className="min-w-0">
                          <Label className="text-xs text-muted-foreground">
                            CUF
                          </Label>
                          <p className="truncate font-mono text-xs">
                            {invoice.cuf}
                          </p>
                        </div>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onClick={() => copyCuf(invoice.cuf!)}
                          aria-label="Copiar CUF"
                        >
                          {copied ? <Check /> : <Copy />}
                        </Button>
                      </div>
                    ) : (
                      <p className="text-sm text-muted-foreground">
                        Aún sin CUF: la factura no fue enviada al SIAT.
                      </p>
                    )}
                    {invoice.siat_reception_code && (
                      <DetailRow
                        label="Código de recepción"
                        value={invoice.siat_reception_code}
                      />
                    )}
                    {invoice.siat_mensajes && (
                      <Alert variant="destructive">
                        <AlertTitle>Mensajes del SIAT</AlertTitle>
                        <AlertDescription>
                          {Array.isArray(invoice.siat_mensajes)
                            ? invoice.siat_mensajes
                                .map((m) => `${m.codigo}: ${m.descripcion}`)
                                .join(" · ")
                            : invoice.siat_mensajes}
                        </AlertDescription>
                      </Alert>
                    )}
                    {invoice.motivo_anulacion !== null &&
                      invoice.motivo_anulacion !== undefined && (
                        <DetailRow
                          label="Motivo anulación (SIAT)"
                          value={String(invoice.motivo_anulacion)}
                        />
                      )}
                    {invoice.contingency_event_id && (
                      <details className="rounded-md border p-3">
                        <summary className="cursor-pointer text-xs font-medium">
                          Detalle técnico
                        </summary>
                        <p className="mt-2 truncate font-mono text-[11px] text-muted-foreground">
                          Evento contingencia: {invoice.contingency_event_id}
                        </p>
                      </details>
                    )}
                    <div className="flex flex-wrap gap-2 pt-1">
                      {host.downloadInvoiceXml && invoice.cuf && (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={downloadMutation.isPending}
                          onClick={() => downloadMutation.mutate("xml")}
                        >
                          <Download data-icon="inline-start" />
                          XML firmado
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={siatVerifyMutation.isPending}
                        onClick={() => siatVerifyMutation.mutate()}
                      >
                        {siatVerifyMutation.isPending && (
                          <Spinner data-icon="inline-start" />
                        )}
                        Verificar en SIAT
                      </Button>
                    </div>
                  </TabsContent>
                </ScrollArea>
              </Tabs>

              <div className="flex items-center gap-2 border-t bg-background p-3">
                {(invoice.status === "ACCEPTED" ||
                  invoice.status === "OBSERVED") && (
                  <Button
                    size="sm"
                    variant="destructive"
                    onClick={() => setAnnulOpen(true)}
                  >
                    Anular…
                  </Button>
                )}
                {invoice.status === "REJECTED" && (
                  <p className="text-muted-foreground text-xs">
                    Rechazada por el SIAT. Corregila desde tu ERP/POS vía API (
                    <span className="font-mono">POST /v1/invoices/emit</span>{" "}
                    con el payload corregido); la rechazada queda para
                    auditoría.
                  </p>
                )}
                {invoice.status === "CANCELLED" && (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setRevertOpen(true)}
                  >
                    Revertir anulación
                  </Button>
                )}
                {(invoice.status === "PENDING" ||
                  invoice.status === "SENDING") && (
                  <p className="flex items-center gap-2 text-sm text-muted-foreground">
                    <Spinner className="size-4" />
                    Pendiente de confirmación del SIAT. No vuelvas a emitir esta
                    venta.
                  </p>
                )}
                {invoice.status === "OFFLINE" && (
                  <p className="text-sm text-muted-foreground">
                    Emitida fuera de línea. Supay gestionará su envío y
                    validación cuando se recupere el SIAT; puedes consultar los
                    lotes en Operación → Lotes.
                  </p>
                )}
              </div>
              </div>
            </div>
          )}
        </DialogContent>
      </Dialog>

      <AnnulDialog
        invoiceId={invoice?.id ?? null}
        invoiceNumber={invoice?.invoice_number ?? null}
        open={annulOpen}
        onOpenChange={setAnnulOpen}
      />

      <AlertDialog open={revertOpen} onOpenChange={setRevertOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>¿Revertir la anulación?</AlertDialogTitle>
            <AlertDialogDescription>
              La factura {invoice?.invoice_number} volverá a tener validez
              oficial ante el SIAT.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancelar</AlertDialogCancel>
            <AlertDialogAction
              disabled={revertMutation.isPending}
              onClick={(event) => {
                event.preventDefault()
                revertMutation.mutate()
              }}
            >
              Revertir anulación
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
