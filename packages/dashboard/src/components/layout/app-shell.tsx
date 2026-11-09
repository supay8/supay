import type { CSSProperties } from "react"
import { ArrowLeft } from "lucide-react"
import { Link, useLocation, Outlet } from "react-router-dom"

import { useDashboardExtensions } from "../../dashboard-context"
import { AppHeader } from "./header"
import { FeedbackProvider } from "../feedback/feedback-provider"
import {
  Sidebar,
  SidebarContent,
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
import { useAuth } from "../../auth-context"
import {
  ACCOUNT_NAV_SECTIONS,
  SETTINGS_SECTIONS,
  findSettingsSection,
  isNavItemActive,
} from "../../lib/nav-config"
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
  return (
    <SidebarMenu>
      {section.items.map((item) => {
        const active = exact
          ? pathname.replace(/\/+$/, "") === item.to
          : isNavItemActive(pathname, item.to)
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

function ContextNavigation({ scope }: { scope: "account" | "company" }) {
  const { pathname } = useLocation()
  const { navSections, slots } = useDashboardExtensions()
  const { isMobile, setOpenMobile } = useSidebar()
  const settings =
    !!findSettingsSection(pathname) &&
    navSections.some((section) =>
      section.items.some((item) => item.to === "/company")
    )
  const sections =
    scope === "account"
      ? ACCOUNT_NAV_SECTIONS
      : navSections
          .map((section) => ({
            ...section,
            items: section.items.filter((item) => item.to !== "/company"),
          }))
          .filter((section) => section.items.length > 0)
  return (
    <Sidebar collapsible="icon" className="top-15 h-[calc(100svh-3.75rem)]">
      {scope === "company" && (
        <SidebarHeader className="border-b border-sidebar-border px-3 py-3">
          <SidebarMenuButton
            render={
              <Link
                to="/companies"
                onClick={() => {
                  if (isMobile) setOpenMobile(false)
                }}
              />
            }
            tooltip="Mi cuenta"
            className="text-muted-foreground"
          >
            <ArrowLeft aria-hidden="true" />
            <span>Mi cuenta</span>
          </SidebarMenuButton>
        </SidebarHeader>
      )}
      <SidebarContent className="gap-3 px-2 py-3 group-data-[collapsible=icon]:px-0">
        <nav
          aria-label={
            scope === "account"
              ? "Navegación de cuenta"
              : "Navegación de empresa"
          }
        >
          {sections.map((section) => (
            <SidebarGroup key={section.label} className="mb-2">
              <SidebarGroupLabel className="mb-1 px-3 text-[10px] font-medium tracking-wider text-muted-foreground uppercase">
                {section.label}
              </SidebarGroupLabel>
              <SidebarGroupContent>
                <NavigationItems
                  section={section}
                  exact={scope === "account"}
                />
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
        </nav>
        {scope === "company" && (
          <details
            open={settings && pathname !== "/company/api-keys"}
            className="group-data-[collapsible=icon]:hidden"
          >
            <summary className="mx-2 cursor-pointer rounded-md px-3 py-2 text-[13px] text-muted-foreground outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring">
              Configuración de empresa
            </summary>
            <nav aria-label="Configuración de empresa" className="mt-2">
              {SETTINGS_SECTIONS.map((section) => ({
                ...section,
                items: section.items.filter(
                  (item) => item.to !== "/company/api-keys"
                ),
              })).map((section) => (
                <SidebarGroup key={section.label}>
                  <SidebarGroupLabel className="text-[10px] uppercase">
                    {section.label}
                  </SidebarGroupLabel>
                  <SidebarGroupContent>
                    <NavigationItems section={section} exact />
                  </SidebarGroupContent>
                </SidebarGroup>
              ))}
            </nav>
          </details>
        )}
      </SidebarContent>
    
      <SidebarRail />
    </Sidebar>
  )
}

export function AppShell({
  scope = "company",
}: {
  scope?: "account" | "company"
}) {
  const { activeCompany } = useAuth()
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
        <AppHeader scope={scope} />
        <div className="flex min-w-0 flex-1">
          <ContextNavigation scope={scope} />
          <SidebarInset>
            <main
              id="main-content"
              tabIndex={-1}
              className="min-w-0 flex-1 p-4 outline-none sm:p-6"
            >
              <div className="mx-auto w-full max-w-[1600px] [&>div]:mx-0 [&>div]:w-full">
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
