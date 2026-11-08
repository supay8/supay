import { Link, useLocation, useNavigate } from "react-router-dom"
import { useDashboardHost } from "../../host-context"
import { useAuth } from "../../auth-context"
import { Bell, MessageSquarePlus } from "lucide-react"
import { useQuery } from "@tanstack/react-query"

import { useFeedback } from "../../components/feedback/feedback-provider"

import { findActiveNav } from "../../lib/nav-config"
import { useDashboardExtensions } from "../../dashboard-context"
import { formatDateTime } from "../../lib/format"
import { NavigationSearch } from "./navigation-search"
import { WorkspaceSwitcher } from "./workspace-switcher"
import { OrganizationSwitcher } from "../../components/layout/organization-switcher"
import { Badge } from "../../components/ui/badge"
import { Button } from "../../components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../components/ui/dropdown-menu"
import { SidebarTrigger } from "../../components/ui/sidebar"
import type { Invoice } from "../../lib/types"

function NotificationsMenu() {
  const host = useDashboardHost()
  const navigate = useNavigate()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""

  const rejectedQuery = useQuery({
    queryKey: ["invoices", companyId, "rejected-count"],
    queryFn: () => host.listInvoices({ status: ["REJECTED"], limit: 5 }),
    staleTime: 15_000,
    refetchInterval: 30_000,
    retry: false,
    enabled: companyId !== "",
  })

  const total = rejectedQuery.data?.total ?? 0
  const items = (rejectedQuery.data?.items ?? []) as Invoice[]

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={`Notificaciones${total > 0 ? ` (${total})` : ""}`}
          />
        }
      >
        <Bell className="size-4" />
        {total > 0 && (
          <span className="absolute top-1.5 right-1.5 size-1.5 rounded-full bg-destructive" />
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        sideOffset={10}
        className="w-80 max-w-[calc(100vw-2rem)] p-0"
      >
        <div className="flex items-center justify-between border-b border-border/60 px-4 py-3">
          <span className="text-sm font-semibold tracking-tight">
            Notificaciones
          </span>
          <Badge variant="secondary" className="h-4 px-1.5 text-[10px]">
            {rejectedQuery.isSuccess
              ? `${total} ${total === 1 ? "nueva" : "nuevas"}`
              : "—"}
          </Badge>
        </div>

        {rejectedQuery.isPending || rejectedQuery.isError ? (
          <div
            className="px-4 py-6 text-sm text-muted-foreground"
            role="status"
          >
            {rejectedQuery.isPending
              ? "Consultando notificaciones…"
              : "No se pudieron consultar las notificaciones."}
            {rejectedQuery.isError && (
              <Button
                variant="outline"
                size="sm"
                className="mt-3"
                onClick={() => rejectedQuery.refetch()}
              >
                Reintentar
              </Button>
            )}
          </div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center py-8 text-center">
            <Bell className="mb-3 size-8 text-muted-foreground/20" />
            <span className="text-[13px] font-medium">Todo al día</span>
            <span className="mt-1 text-xs text-muted-foreground">
              No tienes alertas de facturación pendientes.
            </span>
          </div>
        ) : (
          <>
            <div className="max-h-64 overflow-y-auto py-1">
              {items.map((invoice) => (
                <DropdownMenuItem
                  key={invoice.id}
                  onClick={() =>
                    navigate(
                      `/invoices?status=REJECTED&invoice=${encodeURIComponent(invoice.id)}`
                    )
                  }
                  className="flex-col items-start gap-0.5 px-4 py-2.5"
                >
                  <span className="w-full text-[13px] font-medium">
                    Factura {String(invoice.invoice_number).padStart(6, "0")}{" "}
                    rechazada por el SIAT
                  </span>
                  <span className="w-full text-xs text-muted-foreground">
                    {invoice.customer.name} ·{" "}
                    {formatDateTime(invoice.issue_date)}
                  </span>
                </DropdownMenuItem>
              ))}
            </div>
            <DropdownMenuSeparator className="m-0" />
            <div className="p-1.5">
              <Button
                variant="ghost"
                size="sm"
                className="w-full text-xs"
                onClick={() => navigate("/invoices?status=REJECTED")}
              >
                Ver todas las rechazadas
              </Button>
            </div>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function AppHeader() {
  const location = useLocation()
  const { navSections, slots } = useDashboardExtensions()
  const { activeCompany } = useAuth()
  const { openFeedback } = useFeedback()
  const crumbs = findActiveNav(location.pathname, navSections)
  const environment = activeCompany?.company.ambiente

  return (
    <header className="sticky top-0 z-20 grid min-h-16 shrink-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 border-b bg-background px-4 py-3 sm:px-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)]">
      <div className="col-start-1 row-start-1 flex min-w-0 flex-wrap items-center gap-2 lg:flex-nowrap">
        <SidebarTrigger />
        <OrganizationSwitcher />
        <WorkspaceSwitcher />
        {environment && !activeCompany?.company.sandbox && (
          <Badge
            variant="outline"
            className="shrink-0 gap-1.5 px-2 py-1 text-[10px] font-medium"
          >
            <span
              aria-hidden="true"
              className={`size-1.5 rounded-full ${environment === "PRODUCCION" ? "bg-success" : "bg-warning"}`}
            />
            {environment === "PRODUCCION" ? "Producción" : "Piloto"}
          </Badge>
        )}
      </div>

      {crumbs?.child && (
        <nav
          aria-label="Ruta de navegación"
          className="col-span-2 col-start-1 row-start-2 flex min-w-0 justify-center lg:col-span-1 lg:col-start-2 lg:row-start-1"
        >
          <ol className="flex min-w-0 items-center justify-center gap-1.5 text-[13px]">
            {crumbs.parent && crumbs.child !== crumbs.parent && (
              <li className="flex min-w-0 items-center gap-1.5">
                {crumbs.parentTo && crumbs.parentTo !== crumbs.childTo ? (
                  <Link
                    to={crumbs.parentTo}
                    className="truncate rounded font-medium text-muted-foreground outline-none hover:text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {crumbs.parent}
                  </Link>
                ) : (
                  <span className="truncate font-medium text-muted-foreground">
                    {crumbs.parent}
                  </span>
                )}
                <span
                  aria-hidden="true"
                  className="shrink-0 text-muted-foreground/60"
                >
                  /
                </span>
              </li>
            )}
            <li className="min-w-0">
              <span
                aria-current="page"
                title={crumbs.child}
                className="block truncate font-medium"
              >
                {crumbs.child}
              </span>
            </li>
          </ol>
        </nav>
      )}

      <div className="col-start-2 row-start-1 flex items-center gap-1.5 justify-self-end sm:gap-2 lg:col-start-3">
        <NavigationSearch />
        {slots?.headerActions}
        <Button
          variant="ghost"
          size="sm"
          aria-label="Enviar feedback"
          className="h-9 gap-2 px-2.5"
          onClick={openFeedback}
        >
          <MessageSquarePlus className="size-4" />
          <span>Feedback</span>
        </Button>
        <NotificationsMenu />
      </div>
    </header>
  )
}
