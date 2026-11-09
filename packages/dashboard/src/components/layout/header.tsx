import { Link, useNavigate } from "react-router-dom"
import { useDashboardHost } from "../../host-context"
import { useAuth } from "../../auth-context"
import { Bell, FileX2 } from "lucide-react"
import { useQuery } from "@tanstack/react-query"

import { useDashboardExtensions } from "../../dashboard-context"
import { formatDateTime } from "../../lib/format"
import { NavigationSearch } from "./navigation-search"
import { SidebarUserMenu } from "./user-menu"
import { SupayIcon } from "../logo"
import { useTheme } from "../theme-provider"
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
    queryKey: ["invoices", companyId, "home-rejected"],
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
            className="relative text-muted-foreground hover:text-foreground"
            aria-label={`Notificaciones${total > 0 ? ` (${total})` : ""}`}
          />
        }
      >
        <Bell className="size-4" />
        {total > 0 && (
          <span className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] leading-none font-semibold text-white ring-2 ring-card">
            {total > 9 ? "9+" : total}
          </span>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        sideOffset={8}
        className="w-96 max-w-[calc(100vw-2rem)] overflow-hidden rounded-xl p-0 shadow-lg"
      >
        <div className="flex items-center justify-between border-b border-border/60 px-4 py-3">
          <span className="text-sm font-semibold tracking-tight">
            Notificaciones
          </span>
          {rejectedQuery.isSuccess && total > 0 && (
            <Badge
              variant="secondary"
              className="h-5 rounded-full px-2 text-[11px] font-medium"
            >
              {total} {total === 1 ? "nueva" : "nuevas"}
            </Badge>
          )}
        </div>

        {rejectedQuery.isPending || rejectedQuery.isError ? (
          <div
            className="px-4 py-8 text-center text-sm text-muted-foreground"
            role="status"
          >
            {rejectedQuery.isPending
              ? "Consultando notificaciones…"
              : "No se pudieron consultar las notificaciones."}
            {rejectedQuery.isError && (
              <div>
                <Button
                  variant="outline"
                  size="sm"
                  className="mt-3"
                  onClick={() => rejectedQuery.refetch()}
                >
                  Reintentar
                </Button>
              </div>
            )}
          </div>
        ) : items.length === 0 ? (
          <div className="flex flex-col items-center px-4 py-10 text-center">
            <div className="mb-3 flex size-9 items-center justify-center rounded-full border border-border/60 bg-muted/40">
              <Bell className="size-4 text-muted-foreground" />
            </div>
            <span className="text-sm font-medium">Todo al día</span>
            <span className="mt-1 text-xs text-muted-foreground">
              No tienes alertas de facturación pendientes.
            </span>
          </div>
        ) : (
          <>
            <div className="max-h-80 overflow-y-auto p-1">
              {items.map((invoice) => (
                <DropdownMenuItem
                  key={invoice.id}
                  onClick={() =>
                    navigate(
                      `/invoices?status=REJECTED&invoice=${encodeURIComponent(invoice.id)}`
                    )
                  }
                  className="items-start gap-3 rounded-lg px-3 py-2.5"
                >
                  <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md bg-destructive/10 text-destructive">
                    <FileX2 className="size-3.5" />
                  </span>
                  <span className="flex min-w-0 flex-col gap-0.5">
                    <span className="text-[13px] leading-snug font-medium">
                      Factura {String(invoice.invoice_number).padStart(6, "0")}{" "}
                      rechazada por el SIAT
                    </span>
                    <span className="truncate text-xs text-muted-foreground">
                      {invoice.customer.name} ·{" "}
                      {formatDateTime(invoice.issue_date)}
                    </span>
                  </span>
                </DropdownMenuItem>
              ))}
            </div>
            <DropdownMenuSeparator className="m-0" />
            <div className="p-1">
              <Button
                variant="ghost"
                size="sm"
                className="w-full justify-center text-xs text-muted-foreground hover:text-foreground"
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

export function AppHeader({
  scope = "company",
}: {
  scope?: "account" | "company"
}) {
  const { slots } = useDashboardExtensions()
  const { activeCompany } = useAuth()
  const { theme } = useTheme()
  const environment = activeCompany?.company.ambiente
  const sandbox = activeCompany?.company.sandbox

  const envLabel = sandbox
    ? "SIAT simulado"
    : environment === "PRODUCCION"
      ? "SIAT Producción"
      : "SIAT Piloto"
  const envDot = sandbox
    ? "bg-info"
    : environment === "PRODUCCION"
      ? "bg-success"
      : "bg-warning"
  const envTitle = sandbox
    ? "Ejecución simulada: no envía facturas al SIN."
    : environment === "PRODUCCION"
      ? "Conectado al ambiente de producción del SIN."
      : "Operación real conectada al ambiente de pruebas del SIN."

  return (
    <header className="sticky top-0 z-30 flex min-h-15 w-full flex-wrap items-center justify-between gap-3 border-b bg-card px-4 py-3 md:h-15 md:flex-nowrap md:py-0 lg:px-6">
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2 sm:gap-3">
        <SidebarTrigger className="text-muted-foreground hover:text-foreground" />
       
        <SidebarUserMenu compact showName align="start" />
        {scope === "company" ? (
          <>
            <span aria-hidden="true" className="text-muted-foreground/40">
              /
            </span>
            <OrganizationSwitcher />
            <WorkspaceSwitcher />
          </>
        ) : null}
      </div>
      <div
        className={`flex shrink-0 items-center justify-end gap-2 sm:gap-3 ${scope === "company" ? "w-full md:w-auto" : "w-auto"}`}
      >
        <div className="flex shrink-0 items-center gap-1.5 sm:gap-2">
          {scope === "company" && environment && (
            <div
              title={envTitle}
              aria-label={`${envLabel}. ${envTitle}`}
              className="flex h-7 items-center gap-1.5 rounded-md border bg-surface/50 px-2 text-[11px] text-muted-foreground"
            >
              <span
                aria-hidden="true"
                className={`size-1.5 rounded-full ${envDot}`}
              />
              <span className="hidden lg:inline">{envLabel}</span>
            </div>
          )}
          <NavigationSearch />
          {scope === "company" && slots?.headerActions}
          {scope === "company" && <NotificationsMenu />}
        </div>
      </div>
    </header>
  )
}
