import { useMemo, useState } from "react"
import { useDashboardHost } from "../host-context"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useSearchParams } from "react-router-dom"
import { toast } from "sonner"
import { Upload, ArrowRight, Check } from "lucide-react"

import { ApiError } from "../host"
import { useAuth } from "../auth-context"
import { formatCurrency, formatDateTime } from "../lib/format"
import { formatInvoiceTitle, formatPosShort } from "../lib/display-names"
import { QueryErrorState } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select"
import { Skeleton } from "../components/ui/skeleton"
import { cn } from "../lib/utils"
import { AuditGuide, BatchHistory } from "../components/operation-audit"

/** ==============================================================
 * LOTES (Envío Masivo / Paquete) - Estilo Minimalista
 * ============================================================== */
export function LotesPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const posId = searchParams.get("pos") ?? ""
  const [selected, setSelected] = useState<Record<string, boolean>>({})
  const [mode, setMode] = useState<"paquete" | "masiva">("paquete")

  const posQuery = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
    enabled: companyId !== "",
    staleTime: 60_000,
  })

  const posList = posQuery.data?.items ?? []
  const effectivePos = posId || posList[0]?.id || ""
  const effectivePosObj = posList.find((p) => p.id === effectivePos)

  const offlineQuery = useQuery({
    queryKey: ["invoices", companyId, "batch-pending", effectivePos, mode],
    queryFn: () =>
      host.listInvoices({
        point_of_sale_id: effectivePos || undefined,
        status: mode === "paquete" ? ["OFFLINE"] : ["PENDING"],
        limit: 50,
      }),
    enabled: companyId !== "" && effectivePos !== "",
    staleTime: 8_000,
    retry: false,
  })

  const offline = useMemo(
    () => offlineQuery.data?.items ?? [],
    [offlineQuery.data]
  )
  const ids = useMemo(
    () => offline.filter((i) => selected[i.id]).map((i) => i.id),
    [offline, selected]
  )
  const selectedTotal = useMemo(
    () =>
      offline
        .filter((i) => selected[i.id])
        .reduce((acc, i) => acc + i.total, 0),
    [offline, selected]
  )

  const sendMutation = useMutation({
    mutationFn: async () => {
      if (mode === "paquete") {
        if (!host.enviarPaquete)
          throw new ApiError(405, "NOT_SUPPORTED", "Host sin enviarPaquete")
        return host.enviarPaquete(effectivePos, {
          point_of_sale_id: effectivePos,
          invoice_ids: ids,
        })
      }
      if (!host.enviarMasiva)
        throw new ApiError(405, "NOT_SUPPORTED", "Host sin enviarMasiva")
      return host.enviarMasiva(effectivePos, {
        point_of_sale_id: effectivePos,
        invoice_ids: ids,
      })
    },
    onSuccess: async (res) => {
      const firstBatch = res.batch_ids?.[0]
      if (firstBatch)
        setSearchParams((old) => {
          const next = new URLSearchParams(old)
          next.set("batch", firstBatch)
          return next
        })
      toast.info("Envío registrado. Consultá su validación en el historial.")
      setSelected({})
      queryClient.invalidateQueries({ queryKey: ["invoices", companyId] })
      queryClient.invalidateQueries({
        queryKey: ["operation-audit", companyId],
      })
    },
    onError: (e) =>
      toast.error(
        e instanceof ApiError ? e.message : "No se pudo enviar el lote"
      ),
  })

  function toggle(id: string, v: boolean) {
    setSelected((s) => ({ ...s, [id]: v }))
  }
  function selectAll(v: boolean) {
    const next: Record<string, boolean> = {}
    if (v)
      offline.forEach((i) => {
        next[i.id] = true
      })
    setSelected(next)
  }

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-8 pb-12">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold tracking-tight">
          Lotes y validación SIAT
        </h1>
        <p className="text-sm text-muted-foreground">
          Consultá la aceptación de tus envíos y auditá sus facturas, recepción
          y respuestas del SIAT.
        </p>
      </div>

      <AuditGuide />
      <div className="flex flex-col gap-6">
        {/* Controles */}
        <div className="grid gap-6 sm:grid-cols-2">
          {/* Canal de Envío */}
          <div className="flex flex-col gap-2">
            <Label className="text-xs uppercase tracking-wider text-muted-foreground">
              Canal de Envío
            </Label>
            <Select
              value={mode}
              onValueChange={(v) => {
                setMode(v as "paquete" | "masiva")
                setSelected({})
              }}
            >
              <SelectTrigger className="h-10 w-70 shadow-sm">
                {/* FIX: Le decimos exactamente qué texto mostrar según el estado */}
                <SelectValue placeholder="Selecciona un canal">
                  {mode === "paquete"
                    ? "Paquete Contingencia"
                    : "Masiva (Sector 30 y otros)"}
                </SelectValue>
              </SelectTrigger>
              <SelectContent className="z-50 p-1 shadow-md">
                <SelectItem
                  value="paquete"
                  className="cursor-pointer rounded-md py-2.5 transition-colors focus:bg-accent/80"
                >
                  Paquete Contingencia
                </SelectItem>
                <SelectItem
                  value="masiva"
                  className="cursor-pointer rounded-md py-2.5 transition-colors focus:bg-accent/80"
                >
                  Masiva (Sector 30 y otros)
                </SelectItem>
              </SelectContent>
            </Select>
          </div>

          {/* Punto de Venta */}
          <div className="flex flex-col gap-2">
            <Label className="text-xs uppercase tracking-wider text-muted-foreground">
              Punto de Venta
            </Label>
            <Select
              value={effectivePos || undefined}
              onValueChange={(v) => {
                setSelected({})
                setSearchParams((old) => {
                  const next = new URLSearchParams(old)
                  next.set("pos", v ?? "")
                  next.delete("page")
                  next.delete("event")
                  next.delete("batch")
                  return next
                })
              }}
            >
              <SelectTrigger className="h-10 w-70  shadow-sm">
                {/* FIX: Si tenemos el objeto seleccionado, mostramos su nombre bonito, si no, el placeholder */}
                <SelectValue placeholder="Seleccionar...">
                  {effectivePosObj
                    ? formatPosShort(effectivePosObj)
                    : "Seleccionar..."}
                </SelectValue>
              </SelectTrigger>
              <SelectContent className="z-50 p-1 shadow-md">
                <SelectGroup>
                  <SelectLabel>Seleccionar</SelectLabel>
                  {posList.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {formatPosShort(p)}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </div>
        </div>

        <BatchHistory pointOfSaleId={effectivePos} />
        <div className="border-t pt-6">
          <h2 className="font-medium">Preparar un nuevo envío</h2>
          <p className="text-sm text-muted-foreground">
            Esta selección muestra solo documentos pendientes de envío. Los
            lotes ya enviados se consultan en el historial.
          </p>
        </div>
        {posQuery.isError && (
          <QueryErrorState
            error={posQuery.error}
            onRetry={() => posQuery.refetch()}
          />
        )}
        {offlineQuery.isError && (
          <QueryErrorState
            error={offlineQuery.error}
            onRetry={() => offlineQuery.refetch()}
          />
        )}
        {/* Lista Minimalista */}
        <div className="rounded-md border border-border">
          <div className="flex items-center justify-between border-b border-border bg-muted/20 px-4 py-3">
            <span className="text-sm font-medium">
              Pendientes{" "}
              {effectivePosObj ? `en ${formatPosShort(effectivePosObj)}` : ""}
              <span className="ml-2 text-muted-foreground font-normal">
                ({offline.length})
              </span>
            </span>
            {offline.length > 0 && (
              <div className="flex items-center gap-2">
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-7 text-xs"
                  onClick={() => selectAll(true)}
                >
                  Todas
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  className="h-7 text-xs"
                  onClick={() => selectAll(false)}
                >
                  Ninguna
                </Button>
              </div>
            )}
          </div>

          <div className="p-0">
            {offlineQuery.isPending && !!effectivePos ? (
              <div className="flex flex-col gap-0 divide-y divide-border/50">
                {[...Array(3)].map((_, i) => (
                  <Skeleton key={i} className="h-12 w-full rounded-none" />
                ))}
              </div>
            ) : offlineQuery.isError ? null : offline.length === 0 ? (
              <div className="p-8 text-center text-sm text-muted-foreground">
                No hay facturas pendientes en este punto de venta.
              </div>
            ) : (
              <ul className="max-h-[360px] overflow-y-auto divide-y divide-border/50 scrollbar-thin">
                {offline.map((i) => (
                  <li key={i.id}>
                    <label className="flex cursor-pointer items-center gap-3 px-4 py-3 hover:bg-accent/40 transition-colors">
                      <input
                        type="checkbox"
                        className="size-4 rounded-sm border-muted-foreground/30 text-primary focus:ring-primary/20"
                        checked={!!selected[i.id]}
                        onChange={(e) => toggle(i.id, e.target.checked)}
                      />
                      <div className="flex flex-1 items-center justify-between min-w-0">
                        <div className="flex flex-col">
                          <span className="text-sm font-medium truncate">
                            {formatInvoiceTitle(i)}{" "}
                            <span className="text-muted-foreground font-normal mx-1">
                              /
                            </span>{" "}
                            {i.customer.name}
                          </span>
                          <span className="text-xs text-muted-foreground">
                            {formatDateTime(i.issue_date)}
                          </span>
                        </div>
                        <span className="text-sm font-mono tracking-tight">
                          {formatCurrency(i.total)}
                        </span>
                      </div>
                    </label>
                  </li>
                ))}
              </ul>
            )}
          </div>

          {/* Acción Inferior Integrada */}
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-t border-border bg-muted/10 p-4">
            <div className="text-sm">
              <span className="text-muted-foreground">Seleccionadas:</span>{" "}
              <span className="font-medium">{ids.length}</span>
              {selectedTotal > 0 && (
                <span className="ml-3 text-muted-foreground">
                  Total:{" "}
                  <span className="font-medium text-foreground">
                    {formatCurrency(selectedTotal)}
                  </span>
                </span>
              )}
            </div>
            <Button
              disabled={
                !effectivePos ||
                ids.length === 0 ||
                sendMutation.isPending ||
                offlineQuery.isError
              }
              onClick={() => sendMutation.mutate()}
              className="w-full sm:w-auto"
            >
              {sendMutation.isPending ? "Enviando..." : "Enviar Selección"}
              {!sendMutation.isPending && (
                <ArrowRight className="ml-2 h-4 w-4" />
              )}
            </Button>
          </div>
        </div>
      </div>
    </div>
  )
}

/** ==============================================================
 * COMPRAS (Envío TAR.GZ) - Estilo Minimalista
 * ============================================================== */
export function ComprasPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const [posId, setPosId] = useState("")
  const [file, setFile] = useState<File | null>(null)
  const [description, setDescription] = useState("")
  const [count, setCount] = useState(1)
  const [purchaseType, setPurchaseType] = useState(1)
  const [year, setYear] = useState(() => new Date().getFullYear())
  const [month, setMonth] = useState(() => new Date().getMonth() + 1)

  const points = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
    enabled: !!companyId,
  })

  const effectivePos = posId || points.data?.items[0]?.id || ""

  const send = useMutation({
    mutationFn: async () => {
      if (!host.enviarCompras || !file)
        throw new Error("Seleccioná un archivo TAR.GZ")
      if (!file.size || file.size > 5 * 1024 * 1024)
        throw new Error("El archivo no debe superar los 5 MB")

      const bytes = await file.arrayBuffer()
      const hash = await crypto.subtle.digest("SHA-256", bytes)
      const hashArchivo = Array.from(new Uint8Array(hash), (b) =>
        b.toString(16).padStart(2, "0")
      ).join("")

      const archivo = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader()
        reader.onload = () => resolve(String(reader.result).split(",")[1])
        reader.onerror = () => reject(new Error("No se pudo leer el archivo"))
        reader.readAsDataURL(file)
      })

      return host.enviarCompras(effectivePos, {
        descripcion: description.trim(),
        tipo_compra: purchaseType,
        archivo,
        hash_archivo: hashArchivo,
        cantidad_facturas: count,
        gestion: year,
        periodo: month,
        fecha_envio: new Date().toISOString(),
      })
    },
    onSuccess: (result) => {
      toast.success(
        result.reception_code
          ? `Recibido. Código: ${result.reception_code}`
          : "Paquete enviado"
      )
      setFile(null)
    },
    onError: (error) => toast.error(error.message),
  })

  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-10 pb-12">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold tracking-tight">
          Registro de Compras
        </h1>
        <p className="text-sm text-muted-foreground">
          Envía el paquete comprimido (.tar.gz) generado por tu sistema.
          Calculamos el hash automáticamente.
        </p>
      </div>

      {points.isError && (
        <QueryErrorState
          error={points.error}
          onRetry={() => points.refetch()}
        />
      )}

      <form
        onSubmit={(e) => {
          e.preventDefault()
          send.mutate()
        }}
      >
        <fieldset disabled={send.isPending} className="flex flex-col gap-8">
          <div className="grid gap-6 sm:grid-cols-2">
            <div className="flex flex-col gap-2">
              <Label className="text-xs text-muted-foreground uppercase tracking-wider">
                Punto de Venta
              </Label>
              <Select
                value="Seleccionar"
                onValueChange={(v) => setPosId(v ?? "")}
              >
                <SelectTrigger>
                  <SelectValue placeholder="Seleccionar..." />
                </SelectTrigger>
                <SelectContent>
                  <SelectGroup>
                    <SelectLabel>Seleccionar POS</SelectLabel>
                    {points.data?.items.map((p) => (
                      <SelectItem key={p.id} value={p.id}>
                        {formatPosShort(p)}
                      </SelectItem>
                    ))}
                  </SelectGroup>
                </SelectContent>
              </Select>
            </div>

            <div className="flex flex-col gap-2">
              <Label className="text-xs text-muted-foreground uppercase tracking-wider">
                Descripción
              </Label>
              <Input
                required
                placeholder="Ej. Compras Enero 2024"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </div>
          </div>

          <div className="flex flex-col gap-2">
            <Label className="text-xs text-muted-foreground uppercase tracking-wider">
              Archivo (TAR.GZ)
            </Label>
            <div className="relative group">
              <Input
                key={file ? "selected" : "empty"}
                type="file"
                accept=".tar.gz,.tgz"
                required
                className="absolute inset-0 z-10 w-full h-full opacity-0 cursor-pointer"
                onChange={(e) => setFile(e.target.files?.[0] ?? null)}
              />
              <div
                className={cn(
                  "flex flex-col items-center justify-center rounded-md border border-dashed p-8 transition-colors text-center",
                  file
                    ? "border-primary bg-primary/5"
                    : "border-border hover:border-foreground/50 hover:bg-accent/20"
                )}
              >
                {file ? (
                  <div className="flex flex-col items-center gap-2">
                    <div className="bg-primary/10 p-2 rounded-full text-primary">
                      <Check className="h-5 w-5" />
                    </div>
                    <div>
                      <p className="text-sm font-medium">{file.name}</p>
                      <p className="text-xs text-muted-foreground">
                        {(file.size / 1024).toFixed(1)} KB
                      </p>
                    </div>
                  </div>
                ) : (
                  <div className="flex flex-col items-center gap-2 text-muted-foreground">
                    <Upload className="h-6 w-6 mb-1" />
                    <p className="text-sm font-medium text-foreground">
                      Seleccionar archivo
                    </p>
                    <p className="text-xs">Máximo 5 MB (.tar.gz)</p>
                  </div>
                )}
              </div>
            </div>
          </div>

          <div className="grid gap-6 sm:grid-cols-4">
            <div className="flex flex-col gap-2">
              <Label className="text-xs text-muted-foreground uppercase tracking-wider">
                Cant.
              </Label>
              <Input
                type="number"
                min={1}
                required
                value={count}
                onChange={(e) => setCount(Number(e.target.value))}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label className="text-xs text-muted-foreground uppercase tracking-wider">
                Tipo
              </Label>
              <Input
                type="number"
                min={1}
                required
                value={purchaseType}
                onChange={(e) => setPurchaseType(Number(e.target.value))}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label className="text-xs text-muted-foreground uppercase tracking-wider">
                Mes
              </Label>
              <Input
                type="number"
                min={1}
                max={12}
                required
                value={month}
                onChange={(e) => setMonth(Number(e.target.value))}
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label className="text-xs text-muted-foreground uppercase tracking-wider">
                Año
              </Label>
              <Input
                type="number"
                min={2000}
                required
                value={year}
                onChange={(e) => setYear(Number(e.target.value))}
              />
            </div>
          </div>

          <div className="flex flex-col gap-3 pt-2">
            <Button
              type="submit"
              className="w-full"
              disabled={!effectivePos || !file || send.isPending}
            >
              {send.isPending ? "Procesando..." : "Enviar al SIAT"}
            </Button>

            {send.isError && (
              <p className="text-sm text-destructive font-medium text-center">
                {send.error.message}
              </p>
            )}
          </div>
        </fieldset>
      </form>
    </div>
  )
}
