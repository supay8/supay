import { useCallback, useEffect, useState } from "react"
import { useDashboardHost } from "../host-context"
import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { useNavigate, useSearchParams } from "react-router-dom"
import { format } from "date-fns"
import type { DateRange } from "react-day-picker"
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  KeyRound,
  RefreshCw,
  Search,
  X,
} from "lucide-react"

import { formatPosShort } from "../lib/display-names"
import { useIsMobile } from "../hooks/use-mobile"
import { useAuth } from "../auth-context"
import {
  INVOICE_STATUS_LABELS,
  TRANSIENT_STATUSES,
} from "../lib/invoice-status"
import { formatCurrency, formatDateTime, formatTime } from "../lib/format"
import { INVOICE_STATUSES, type InvoiceStatus } from "../lib/types"
import { StatusBadge } from "../components/invoices/status-badge"
import { InvoiceDetailSheet } from "../components/invoices/invoice-detail-sheet"
import { patchInvoiceFilters, readInvoiceFilters } from "../lib/invoice-filters"
import type { InvoiceFilterPatch } from "../lib/invoice-filters"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import { Badge } from "../components/ui/badge"
import { Button } from "../components/ui/button"
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../components/ui/dropdown-menu"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "../components/ui/empty"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "../components/ui/input-group"
import { Calendar } from "../components/ui/calendar"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "../components/ui/popover"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "../components/ui/select"
import { Skeleton } from "../components/ui/skeleton"
import { Spinner } from "../components/ui/spinner"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table"
import type { Invoice } from "../lib/types"

const PAGE_SIZE = 20

function RowActions({
  invoice,
  onOpenDetail,
}: {
  invoice: Invoice
  onOpenDetail: (id: string) => void
}) {
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={`Ver detalle de factura ${invoice.invoice_number}`}
      onClick={(e) => {
        e.stopPropagation()
        onOpenDetail(invoice.id)
      }}
    >
      <ChevronRight />
    </Button>
  )
}

export function InvoicesPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const { posFilter, statuses, range, q, page, selectedId, from, to } =
    readInvoiceFilters(searchParams, INVOICE_STATUSES)
  const [searchDraft, setSearchDraft] = useState({ query: q, value: q })
  // Synchronize only when navigation changes the canonical query (including Back).
  if (searchDraft.query !== q) setSearchDraft({ query: q, value: q })
  const inputValue = searchDraft.value
  const isMobile = useIsMobile()

  const updateFilters = useCallback(
    (patch: InvoiceFilterPatch, replace = false) => {
      setSearchParams((current) => patchInvoiceFilters(current, patch), {
        replace,
        preventScrollReset: true,
      })
    },
    [setSearchParams]
  )

  function setSelectedId(id: string | null) {
    updateFilters({ invoice: id }, id === null)
  }

  const hasActiveFilters =
    posFilter !== "all" ||
    statuses.length > 0 ||
    range !== undefined ||
    inputValue.trim() !== ""

  function clearFilters() {
    setSearchDraft({ query: q, value: "" })
    updateFilters({
      pos: null,
      status: null,
      from: null,
      to: null,
      q: null,
      page: null,
      invoice: null,
    })
  }

  useEffect(() => {
    if (inputValue.trim() === q) return
    const timer = setTimeout(
      () => updateFilters({ q: inputValue.trim() || null, page: null }, true),
      300
    )
    return () => clearTimeout(timer)
  }, [inputValue, q, updateFilters])

  const posQuery = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
    retry: false,
    enabled: companyId !== "",
  })

  const listQuery = useQuery({
    queryKey: [
      "invoices",
      companyId,
      "list",
      { posFilter, statuses, from, to, q, page },
    ],
    queryFn: () =>
      host.listInvoices({
        // NOTE: el backend resuelve el tenant por X-Company-ID; el filtro POS es opcional.
        // No enviamos company_id por query: el scope va en la key + header.
        point_of_sale_id: posFilter === "all" ? undefined : posFilter,
        status: statuses.length > 0 ? statuses : undefined,
        from,
        to,
        q: q || undefined,
        limit: PAGE_SIZE,
        offset: page * PAGE_SIZE,
      }),
    placeholderData: keepPreviousData,
    enabled: companyId !== "",
    refetchInterval: (query) =>
      query.state.data?.items.some((i) => TRANSIENT_STATUSES.includes(i.status))
        ? 5000
        : false,
  })

  const invoices = listQuery.data?.items ?? []
  const total = listQuery.data?.total ?? invoices.length
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const hasTransient = invoices.some((i) =>
    TRANSIENT_STATUSES.includes(i.status)
  )

  function toggleStatus(status: InvoiceStatus) {
    updateFilters({
      status: statuses.includes(status)
        ? statuses.filter((s) => s !== status)
        : [...statuses, status],
      page: null,
    })
  }

  function selectRange(selected: DateRange | undefined) {
    updateFilters({
      from: selected?.from ? format(selected.from, "yyyy-MM-dd") : null,
      to: selected?.to ? format(selected.to, "yyyy-MM-dd") : null,
      page: null,
    })
  }

  const selectedPos = posQuery.data?.items.find((pos) => pos.id === posFilter)

  const quickViews = [
    { label: "Todas", statuses: [] },
    { label: "En proceso", statuses: ["PENDING", "SENDING"] },
    { label: "Aceptadas", statuses: ["ACCEPTED"] },
    { label: "Rechazadas", statuses: ["REJECTED"] },
    { label: "Contingencia", statuses: ["OFFLINE"] },
  ]

  return (
    <div className="flex flex-col gap-5">
      <PageHeader
        title="Facturas"
        description="Consulta lo emitido por tu empresa y su estado ante el SIAT."
      />
      <div
        role="group"
        aria-label="Vistas de facturas"
        className="flex gap-1 overflow-x-auto border-b pb-0.5"
      >
        {quickViews.map((view) => {
          const active =
            view.statuses.length === statuses.length &&
            view.statuses.every((status) =>
              statuses.includes(status as InvoiceStatus)
            )
          return (
            <button
              key={view.label}
              type="button"
              aria-pressed={active}
              onClick={() =>
                updateFilters({ status: view.statuses, page: null })
              }
              className={`shrink-0 border-b-2 px-3 py-3 text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset ${active ? "border-primary font-medium text-foreground" : "border-transparent text-muted-foreground hover:text-foreground"}`}
            >
              {view.label}
            </button>
          )
        })}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <Select
          value={posFilter}
          onValueChange={(v) => {
            updateFilters({ pos: !v || v === "all" ? null : v, page: null })
          }}
        >
          <SelectTrigger
            className="h-9 w-44 text-xs"
            aria-label="Filtrar por punto de venta"
          >
            <SelectValue>
              {posFilter === "all"
                ? "Todos los puntos"
                : selectedPos
                  ? formatPosShort(selectedPos)
                  : "Punto no disponible"}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">Todos los puntos</SelectItem>
            {(posQuery.data?.items ?? []).map((pos) => (
              <SelectItem key={pos.id} value={pos.id}>
                {formatPosShort(pos)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>

        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button variant="outline" className="h-9 min-h-9 text-xs" />
            }
          >
            Estado
            {statuses.length > 0 && (
              <Badge
                variant="secondary"
                className="ml-1 h-4 px-1.5 text-[10px]"
              >
                {statuses.length}
              </Badge>
            )}
            <ChevronDown className="ml-1 size-3 opacity-50" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-52">
            <DropdownMenuLabel>Filtrar por estado</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {INVOICE_STATUSES.map((status) => (
              <DropdownMenuCheckboxItem
                key={status}
                checked={statuses.includes(status)}
                onCheckedChange={() => toggleStatus(status)}
                closeOnClick={false}
              >
                {INVOICE_STATUS_LABELS[status]}
              </DropdownMenuCheckboxItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>

        <Popover>
          <PopoverTrigger
            render={
              <Button variant="outline" className="h-9 min-h-9 text-xs" />
            }
          >
            {range?.from && range?.to
              ? `${format(range.from, "dd/MM")} – ${format(range.to, "dd/MM")}`
              : range?.from
                ? `Desde ${format(range.from, "dd/MM")}`
                : "Fechas"}
          </PopoverTrigger>
          <PopoverContent
            className="w-auto max-w-[calc(100vw-2rem)] overflow-x-auto p-0"
            align="start"
          >
            <Calendar
              mode="range"
              numberOfMonths={isMobile ? 1 : 2}
              selected={range}
              onSelect={selectRange}
            />
          </PopoverContent>
        </Popover>

        {statuses.map((status) => (
          <Badge key={status} variant="outline" className="gap-1 pr-1">
            {INVOICE_STATUS_LABELS[status]}
            <button
              type="button"
              aria-label={`Quitar filtro ${INVOICE_STATUS_LABELS[status]}`}
              className="min-h-6 min-w-6 rounded-full p-1.5 hover:bg-muted"
              onClick={() => toggleStatus(status)}
            >
              <X className="size-3" />
            </button>
          </Badge>
        ))}

        {hasActiveFilters && (
          <Button
            variant="ghost"
            size="sm"
            className="min-h-9"
            onClick={clearFilters}
          >
            Limpiar todo
          </Button>
        )}

        <InputGroup className="order-first h-9 w-full sm:order-none sm:mr-auto sm:max-w-72">
          <InputGroupAddon>
            <Search className="size-3.5" />
          </InputGroupAddon>
          <InputGroupInput
            className="text-xs"
            placeholder="Buscar por N°, NIT o CUF…"
            aria-label="Buscar facturas por número, NIT o CUF"
            value={inputValue}
            onChange={(event) =>
              setSearchDraft({ query: q, value: event.target.value })
            }
          />
        </InputGroup>

        <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
          {listQuery.dataUpdatedAt > 0 && (
            <span className="hidden md:inline">
              Actualizado {formatTime(listQuery.dataUpdatedAt)}
            </span>
          )}
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Actualizar"
            onClick={() => listQuery.refetch()}
          >
            {listQuery.isFetching ? <Spinner /> : <RefreshCw />}
          </Button>
        </div>
      </div>

      {listQuery.isError && (
        <QueryErrorState
          error={listQuery.error}
          onRetry={() => listQuery.refetch()}
        />
      )}

      <div
        className="overflow-x-auto rounded-xl border bg-card"
        aria-busy={listQuery.isFetching}
      >
        {isMobile ? (
          <ul aria-label="Facturas de la empresa" className="divide-y">
            {listQuery.isPending
              ? Array.from({ length: 3 }, (_, index) => (
                  <li key={index} className="space-y-3 p-4">
                    <Skeleton className="h-5 w-2/3" />
                    <Skeleton className="h-5 w-1/3" />
                  </li>
                ))
              : invoices.map((invoice) => (
                  <li key={invoice.id}>
                    <button
                      type="button"
                      aria-label={`Ver factura ${invoice.invoice_number} de ${invoice.customer.name}`}
                      className="flex w-full flex-col gap-3 p-4 text-left outline-none transition-colors hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                      onClick={() => setSelectedId(invoice.id)}
                    >
                      <span className="flex w-full items-center justify-between gap-3">
                        <span className="text-xs font-medium text-muted-foreground">
                          N° {String(invoice.invoice_number).padStart(6, "0")}
                        </span>
                        <StatusBadge status={invoice.status} />
                      </span>
                      <span className="flex w-full items-start justify-between gap-3">
                        <span className="min-w-0 break-words text-sm font-medium">
                          {invoice.customer.name}
                        </span>
                        <span className="shrink-0 text-sm font-semibold tabular-nums">
                          {formatCurrency(invoice.total)}
                        </span>
                      </span>
                      <span className="flex w-full items-end justify-between gap-3 text-xs text-muted-foreground">
                        <span className="min-w-0">
                          {formatDateTime(invoice.issue_date)}
                          {invoice.point_of_sale && (
                            <span className="mt-1 block">
                              {formatPosShort(invoice.point_of_sale)}
                            </span>
                          )}
                        </span>
                        <ChevronRight
                          className="size-4 shrink-0"
                          aria-hidden="true"
                        />
                      </span>
                    </button>
                  </li>
                ))}
          </ul>
        ) : (
          <Table aria-label="Facturas de la empresa">
            <TableHeader>
              <TableRow className="bg-surface/70 hover:bg-surface/70">
                <TableHead className="text-xs font-medium text-muted-foreground">
                  N°
                </TableHead>
                <TableHead className="text-xs font-medium text-muted-foreground">
                  Cliente
                </TableHead>
                <TableHead className="hidden text-xs font-medium text-muted-foreground md:table-cell">
                  Punto de venta
                </TableHead>
                <TableHead className="text-right text-xs font-medium text-muted-foreground">
                  Total
                </TableHead>
                <TableHead className="text-xs font-medium text-muted-foreground">
                  Fecha
                </TableHead>
                <TableHead className="text-xs font-medium text-muted-foreground">
                  Estado
                </TableHead>
                <TableHead className="w-10" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {listQuery.isPending &&
                [...Array(8)].map((_, i) => (
                  <TableRow key={i}>
                    {[...Array(7)].map((_, j) => (
                      <TableCell
                        key={j}
                        className={j === 2 ? "hidden md:table-cell" : ""}
                      >
                        <Skeleton className="h-5 w-full max-w-32" />
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              {!listQuery.isPending &&
                invoices.map((invoice) => (
                  <TableRow
                    key={invoice.id}
                    className="cursor-pointer"
                    onClick={() => setSelectedId(invoice.id)}
                  >
                    <TableCell className="font-mono text-xs">
                      <button
                        type="button"
                        aria-label={`Ver factura ${invoice.invoice_number} de ${invoice.customer.name}`}
                        className="rounded py-2 font-medium underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                        onClick={(event) => {
                          event.stopPropagation()
                          setSelectedId(invoice.id)
                        }}
                      >
                        {String(invoice.invoice_number).padStart(6, "0")}
                      </button>
                    </TableCell>
                    <TableCell>
                      <div className="flex flex-col">
                        <span className="font-medium">
                          {invoice.customer.name}
                        </span>
                        <span className="text-[11px] text-muted-foreground md:hidden">
                          {invoice.point_of_sale
                            ? formatPosShort(invoice.point_of_sale)
                            : "—"}
                        </span>
                      </div>
                    </TableCell>
                    <TableCell className="hidden text-xs text-muted-foreground md:table-cell">
                      <span className="inline-flex items-center gap-1.5">
                        {invoice.point_of_sale
                          ? formatPosShort(invoice.point_of_sale)
                          : "—"}
                      </span>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {formatCurrency(invoice.total)}
                    </TableCell>
                    <TableCell className="text-xs text-muted-foreground">
                      {formatDateTime(invoice.issue_date)}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={invoice.status} />
                    </TableCell>
                    <TableCell>
                      <RowActions
                        invoice={invoice}
                        onOpenDetail={setSelectedId}
                      />
                    </TableCell>
                  </TableRow>
                ))}
            </TableBody>
          </Table>
        )}

        {!listQuery.isPending &&
          !listQuery.isError &&
          invoices.length === 0 && (
            <Empty className="border-t">
              <EmptyHeader>
                <EmptyTitle>
                  {hasActiveFilters
                    ? "Sin resultados con estos filtros"
                    : "Todavía no hay facturas"}
                </EmptyTitle>
                <EmptyDescription>
                  {hasActiveFilters
                    ? "Prueba con otro período, estado o término de búsqueda."
                    : "Las facturas aparecerán aquí cuando tu ERP o punto de venta las envíe a Supay."}
                </EmptyDescription>
              </EmptyHeader>
              <EmptyContent>
                {hasActiveFilters ? (
                  <Button variant="outline" onClick={clearFilters}>
                    Limpiar filtros
                  </Button>
                ) : (
                  <Button
                    variant="outline"
                    onClick={() => navigate("/company/api-keys")}
                  >
                    <KeyRound data-icon="inline-start" />
                    Configurar integración
                  </Button>
                )}
              </EmptyContent>
            </Empty>
          )}
      </div>

      <div className="flex items-center justify-between text-sm text-muted-foreground">
        <span>
          {listQuery.isPending
            ? "Cargando…"
            : listQuery.isError && !listQuery.data
              ? "Conteo no disponible"
              : `${total} ${total === 1 ? "factura" : "facturas"}`}
          {hasTransient && " · actualización automática activa"}
        </span>
        <div className="flex items-center gap-1">
          <Button
            variant="outline"
            size="icon-sm"
            disabled={
              page === 0 || listQuery.isPending || listQuery.isPlaceholderData
            }
            onClick={() =>
              updateFilters({ page: page > 1 ? String(page) : null })
            }
            aria-label="Página anterior"
          >
            <ChevronLeft />
          </Button>
          <span className="px-2 tabular-nums">
            {page + 1} / {totalPages}
          </span>
          <Button
            variant="outline"
            size="icon-sm"
            disabled={
              (page + 1) * PAGE_SIZE >= total ||
              listQuery.isPending ||
              listQuery.isPlaceholderData
            }
            onClick={() => updateFilters({ page: String(page + 2) })}
            aria-label="Página siguiente"
          >
            <ChevronRight />
          </Button>
        </div>
      </div>

      <InvoiceDetailSheet
        invoiceId={selectedId}
        onOpenChange={(open) => !open && setSelectedId(null)}
      />
    </div>
  )
}
