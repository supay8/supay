import type { CSSProperties } from "react"
import { ArrowLeft } from "lucide-react"
import { Link, useLocation, Outlet, useNavigate } from "react-router-dom"

import { useSidebarNavigation } from "../../hooks/use-sidebar-navigation"
import { AppHeader } from "./header"
import { FeedbackProvider } from "../feedback/feedback-provider"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  useSidebar,
} from "../ui/sidebar"
import { Button } from "../ui/button"
import { useAuth } from "../../auth-context"
import { useDashboardExtensions } from "../../dashboard-context"
import { isNavItemActive } from "../../lib/nav-config"
import type { NavSection } from "../../lib/nav-config"

function NavigationItems({
  section,
  exact,
}: {
  section: NavSection
  exact: boolean
}) {
  const { pathname } = useLocation()
  const { isMobile, setOpenMobile } = useSidebar()
  const { settingsNavSections } = useDashboardExtensions()
  return (
    <SidebarMenu>
      {section.items.map((item) => {
        const active = exact
          ? pathname.replace(/\/+$/, "") === item.to
          : isNavItemActive(pathname, item.to, settingsNavSections)
        return (
          <SidebarMenuItem key={item.to}>
            <SidebarMenuButton
              render={
                <Link
                  to={item.to}
                  aria-current={active ? "page" : undefined}
                  onClick={() => {
                    if (isMobile) setOpenMobile(false)
                  }}
                />
              }
              isActive={active}
              tooltip={item.label}
              className="h-9 rounded-md px-3 text-[13px] font-normal data-[active=true]:bg-secondary data-[active=true]:font-medium data-[active=true]:text-secondary-foreground"
            >
              <item.icon aria-hidden="true" />
              <span>{item.label}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        )
      })}
    </SidebarMenu>
  )
}

function ContextNavigation({
  scope,
  sandbox,
}: {
  scope: "account" | "company"
  sandbox: boolean
}) {
  const navigation = useSidebarNavigation(scope)
  const { slots } = useDashboardExtensions()
  const { isMobile, setOpenMobile } = useSidebar()
  const sections = sandbox
    ? navigation.sections
    : navigation.sections
        .map((section) => ({
          ...section,
          items: section.items.filter((item) => item.to !== "/sandbox"),
        }))
        .filter((section) => section.items.length > 0)
  return (
    <Sidebar
      collapsible="icon"
      className={
        sandbox
          ? "top-[5.75rem] h-[calc(100svh-5.75rem)]"
          : "top-15 h-[calc(100svh-3.75rem)]"
      }
    >
      {navigation.back && (
        <SidebarHeader className="border-b border-sidebar-border px-3 py-3">
          <SidebarMenuButton
            render={
              <Link
                to={navigation.back.to}
                onClick={() => {
                  if (isMobile) setOpenMobile(false)
                }}
              />
            }
            tooltip={navigation.back.label}
            className="text-muted-foreground"
          >
            <ArrowLeft aria-hidden="true" />
            <span>{navigation.back.label}</span>
          </SidebarMenuButton>
        </SidebarHeader>
      )}
      <SidebarContent className="gap-3 px-2 py-3 group-data-[collapsible=icon]:px-0">
        <nav
          key={navigation.context}
          aria-label={navigation.label}
          className="sidebar-context-enter"
          data-context={navigation.context}
        >
          {sections.map((section) => (
            <SidebarGroup key={section.label} className="mb-2">
              <SidebarGroupLabel className="mb-1 px-3 text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                {section.label}
              </SidebarGroupLabel>
              <SidebarGroupContent>
                <NavigationItems section={section} exact={navigation.exact} />
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
        </nav>
      </SidebarContent>
      {slots?.sidebarFooter && (
        <SidebarFooter className="border-t border-sidebar-border group-data-[collapsible=icon]:hidden">
          {slots.sidebarFooter}
        </SidebarFooter>
      )}
      <SidebarRail />
    </Sidebar>
  )
}

export function AppShell({
  scope = "company",
}: {
  scope?: "account" | "company"
}) {
  const { activeCompany, exitSandbox } = useAuth()
  const navigate = useNavigate()
  return (
    <FeedbackProvider>
      <SidebarProvider
        defaultOpen
        className="flex-col"
        style={{ "--sidebar-width": "13.5rem" } as CSSProperties}
      >
        <a
          href="#main-content"
          className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:p-3 focus:shadow-lg"
        >
          Ir al contenido
        </a>
        <div className="sticky top-0 z-30">
          {activeCompany?.company.sandbox && (
            <div className="flex min-h-8 items-center justify-between gap-2 bg-amber-500 px-3 py-1 text-[11px] font-semibold text-amber-950 sm:justify-center sm:gap-3 sm:px-4 sm:text-xs">
              <span
                role="status"
                aria-live="polite"
                className="whitespace-nowrap"
              >
                <span className="hidden sm:inline">
                  Estás en tu sandbox personal · Datos simulados; sin validez
                  fiscal
                </span>
                <span className="sm:hidden">Sandbox personal</span>
              </span>
              <Button
                variant="outline"
                aria-label="Salir del sandbox"
                className="h-6 shrink-0 border-amber-950/30 bg-transparent px-2 text-[11px] text-amber-950 hover:bg-amber-950/10 sm:px-2.5"
                onClick={() => {
                  exitSandbox()
                  navigate("/companies", { replace: true })
                }}
              >
                <span className="sm:hidden">Salir</span>
                <span className="hidden sm:inline">Salir del sandbox</span>
              </Button>
            </div>
          )}
          <AppHeader scope={scope} />
        </div>
        <div className="flex min-w-0 flex-1">
          <ContextNavigation
            scope={scope}
            sandbox={Boolean(activeCompany?.company.sandbox)}
          />
          <SidebarInset>
            <main
              id="main-content"
              tabIndex={-1}
              className="min-w-0 flex-1 p-4 outline-none sm:p-6"
            >
              <div className="mx-auto w-full max-w-7xl [&>div]:mx-auto [&>div]:w-full">
                <Outlet
                  key={
                    scope === "company" ? activeCompany?.company.id : "account"
                  }
                />
              </div>
            </main>
          </SidebarInset>
        </div>
      </SidebarProvider>
    </FeedbackProvider>
  )
}
