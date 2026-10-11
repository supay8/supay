import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "react-router-dom"
import { 
  CheckCircle2, 
  Info, 
  List, 
  PackageCheck, 
  Settings2, 
  WifiOff 
} from "lucide-react"

import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { SiatTools } from "../components/siat-tools"
import { formatCurrency, formatDateTime } from "../lib/format"
import { formatInvoiceTitle, formatPosShort } from "../lib/display-names"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog"
import { Button } from "../components/ui/button"
import { Skeleton } from "../components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table"

export function ContingenciaPage() {
  const host = useDashboardHost()
  const navigate = useNavigate()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  
  const [toolsOpen, setToolsOpen] = useState(false)

  const offlineQuery = useQuery({
    queryKey: ["invoices", companyId, "contingencia"],
    queryFn: () => host.listInvoices({ status: ["OFFLINE"], limit: 50 }),
    refetchInterval: 8000,
    retry: false,
    enabled: companyId !== "",
  })

  const offline = offlineQuery.data?.items ?? []
  const total = offlineQuery.data?.total ?? 0

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-10 pb-12">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold tracking-tight">Contingencia SIAT</h1>
        <p className="text-sm text-muted-foreground">
          Gestión de facturas emitidas fuera de línea por cortes de conexión con Impuestos Nacionales.
        </p>
      </div>

      {/* Banner Informativo Minimalista */}
      <div className="flex items-start gap-3 rounded-md border border-border bg-muted/20 p-4">
        <Info className="mt-0.5 h-4 w-4 shrink-0 text-muted-foreground" />
        <div className="text-sm text-muted-foreground leading-relaxed">
          <strong className="font-medium text-foreground">¿Cómo funciona?</strong> Cuando el SIAT no responde, tu sistema cambia a modo local. 
          Las facturas emitidas tienen validez bajo un <em>evento de contingencia</em>. 
          El sistema intentará reenviarlas automáticamente, pero puedes forzar el envío masivo desde aquí.
        </div>
      </div>

      <div className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <h3 className="text-sm font-medium">Facturas pendientes de envío</h3>
          <p className="text-sm text-muted-foreground">Documentos en espera de sincronización con el SIAT.</p>
        </div>

        {offlineQuery.isPending && (
          <div className="flex flex-col gap-0 divide-y divide-border/50 rounded-md border border-border">
            {[...Array(4)].map((_, i) => (
              <Skeleton key={i} className="h-14 w-full rounded-none" />
            ))}
          </div>
        )}

        {offlineQuery.isError && (
          <QueryErrorState
            error={offlineQuery.error}
            onRetry={() => offlineQuery.refetch()}
          />
        )}

        {!offlineQuery.isPending && !offlineQuery.isError && (
          <div>
            {offline.length === 0 ? (
              // Empty State Minimalista
              <div className="flex flex-col items-center justify-center rounded-md border border-dashed border-border py-16 px-4 text-center bg-muted/5">
                <CheckCircle2 className="h-6 w-6 text-muted-foreground mb-3" />
                <h3 className="text-sm font-medium text-foreground">Sincronización al día</h3>
                <p className="mt-1 text-sm text-muted-foreground">
                  No hay facturas atrapadas en modo contingencia.
                </p>
              </div>
            ) : (
              <div className="flex flex-col gap-6">
                {/* Banner de Advertencia Plano */}
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 rounded-md border border-border bg-muted/10 p-4">
                  <div className="flex items-center gap-3">
                    <WifiOff className="h-4 w-4 text-amber-500" />
                    <div className="flex flex-col">
                      <h4 className="text-sm font-medium text-foreground">
                        Modo contingencia activo
                      </h4>
                      <p className="text-sm text-muted-foreground">
                        Tienes {total} factura{total !== 1 ? 's' : ''} esperando ser enviada{total !== 1 ? 's' : ''}.
                      </p>
                    </div>
                  </div>
                  <Button
                    variant="default"
                    className="w-full sm:w-auto"
                    onClick={() => {
                      const firstPos = offline[0]?.point_of_sale_id
                      navigate(firstPos ? `/operation/lotes?pos=${firstPos}` : "/operation/lotes")
                    }}
                  >
                    <PackageCheck className="mr-2 h-4 w-4" />
                    Armar Lote para Enviar
                  </Button>
                </div>

                {/* Tabla Minimalista */}
                <div className="rounded-md border border-border">
                  <div className="overflow-x-auto">
                    <Table>
                      <TableHeader>
                        <TableRow className="hover:bg-transparent bg-muted/20">
                          <TableHead className="w-[120px] text-xs uppercase tracking-wider text-muted-foreground">N° Factura</TableHead>
                          <TableHead className="text-xs uppercase tracking-wider text-muted-foreground">Cliente</TableHead>
                          <TableHead className="hidden text-xs uppercase tracking-wider text-muted-foreground md:table-cell">Punto de Venta</TableHead>
                          <TableHead className="hidden text-xs uppercase tracking-wider text-muted-foreground lg:table-cell">Emisión</TableHead>
                          <TableHead className="text-right text-xs uppercase tracking-wider text-muted-foreground">Total</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {offline.map((invoice) => (
                          <TableRow key={invoice.id} className="transition-colors hover:bg-accent/40">
                            <TableCell className="font-mono text-sm font-medium">
                              {formatInvoiceTitle(invoice)}
                            </TableCell>
                            <TableCell>
                              <div className="flex flex-col">
                                <span className="text-sm font-medium">{invoice.customer.name}</span>
                                <span className="text-xs text-muted-foreground md:hidden">
                                  {invoice.point_of_sale ? formatPosShort(invoice.point_of_sale) : "Sin PDV"}
                                </span>
                              </div>
                            </TableCell>
                            <TableCell className="hidden text-sm text-muted-foreground md:table-cell">
                              {invoice.point_of_sale ? formatPosShort(invoice.point_of_sale) : "—"}
                            </TableCell>
                            <TableCell className="hidden text-sm text-muted-foreground lg:table-cell">
                              {formatDateTime(invoice.issue_date)}
                            </TableCell>
                            <TableCell className="text-right font-mono text-sm tracking-tight">
                              {formatCurrency(invoice.total)}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </div>
                  
                  {/* Footer de la tabla integrado */}
                  <div className="flex items-center justify-between border-t border-border bg-muted/10 px-4 py-3">
                    <span className="text-xs text-muted-foreground">
                      Mostrando hasta 50 documentos recientes.
                    </span>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => navigate("/invoices?status=OFFLINE")}
                      className="h-8 text-xs"
                    >
                      <List className="mr-2 h-3 w-3" />
                      Ver todas
                    </Button>
                  </div>
                </div>
              </div>
            )}
          </div>
        )}
      </div>

      <div className="h-px w-full bg-border/60" />

      {/* Herramientas Avanzadas - Estilo Plano */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-6">
        <div className="flex-1 flex flex-col gap-1">
          <h4 className="text-sm font-medium flex items-center gap-2">
            <Settings2 className="h-4 w-4 text-muted-foreground" />
            Herramientas Avanzadas del SIAT
          </h4>
          <p className="text-sm text-muted-foreground">
            El registro del evento significativo es manejado automáticamente en segundo plano. 
            Solo abre estas herramientas si soporte técnico te lo indica.
          </p>
        </div>
        <div className="shrink-0">
          <Button variant="secondary" onClick={() => setToolsOpen(true)}>
            Abrir herramientas
          </Button>
        </div>
      </div>

      {/* Modal de Eventos Significativos */}
      <Dialog open={toolsOpen} onOpenChange={setToolsOpen}>
        <DialogContent className="sm:max-w-3xl overflow-y-auto max-h-[90vh]">
          <DialogHeader className="mb-4">
            <DialogTitle>Herramientas de Contingencia SIAT</DialogTitle>
            <DialogDescription>
              Gestión manual de eventos significativos y códigos de autorización.
            </DialogDescription>
          </DialogHeader>
          
          <SiatTools kind="event" />
          
        </DialogContent>
      </Dialog>
    </div>
  )
}