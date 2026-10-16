import { Link, useLocation, Outlet } from "react-router-dom"

import { useDashboardExtensions } from "../../dashboard-context"
import { AppHeader } from "../../components/layout/header"
import { SidebarUserMenu } from "../../components/layout/user-menu"
import { FeedbackProvider } from "../../components/feedback/feedback-provider"
import { SupayIcon } from "../../components/logo"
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
} from "../../components/ui/sidebar"
import { useAuth } from "../../auth-context"
import { isNavItemActive } from "../../lib/nav-config"
import { useTheme } from "../theme-provider"

function NavItems({ sectionIndex }: { sectionIndex: number }) {
  const location = useLocation()
  const { isMobile, setOpenMobile } = useSidebar()
  const { navSections } = useDashboardExtensions()
  const section = navSections[sectionIndex]
  if (!section) return null

  return (
    <SidebarMenu>
      {section.items.map((item) => {
        const active = isNavItemActive(location.pathname, item.to)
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
              className="h-9 rounded-md px-3 text-[13px] font-normal transition-colors data-[active=true]:font-medium"
            >
              <item.icon />
              <span>{item.label}</span>
            </SidebarMenuButton>
          </SidebarMenuItem>
        )
      })}
    </SidebarMenu>
  )
}

export function AppShell() {
  const { navSections, slots } = useDashboardExtensions()
  const { activeCompany } = useAuth()
  const { theme } = useTheme()
  const currentTheme = theme === "dark" ? "dark" : "light"

  return (
    <FeedbackProvider>
      <SidebarProvider defaultOpen={true}>
        <a
          href="#main-content"
          className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:p-3 focus:shadow-lg"
        >
          Ir al contenido
        </a>
        <Sidebar collapsible="icon">
          <SidebarHeader className="h-16 justify-center border-b border-border/60">
            <div className="flex items-center gap-2 px-2 group-data-[collapsible=icon]:hidden">
              <SupayIcon
                size={28}
                theme={currentTheme}
                className="shrink-0 text-primary"
                color="currentColor"
              />
              <span className="text-sm font-semibold tracking-tight">
                Supay
              </span>
            </div>
            <div className="hidden justify-center group-data-[collapsible=icon]:flex">
              <SupayIcon
                size={28}
                theme={currentTheme}
                className="text-primary"
                color="currentColor"
              />
            </div>
          </SidebarHeader>
          <SidebarContent className="gap-1 px-2 py-3 group-data-[collapsible=icon]:px-0">
            {navSections.map((section, index) => (
              <SidebarGroup key={section.label}>
                <SidebarGroupLabel className="text-[11px] font-medium tracking-normal text-muted-foreground">
                  {section.label}
                </SidebarGroupLabel>
                <SidebarGroupContent>
                  <NavItems sectionIndex={index} />
                </SidebarGroupContent>
              </SidebarGroup>
            ))}
          </SidebarContent>
          <SidebarFooter className="border-t border-border/60">
            {slots?.sidebarFooter}
            <SidebarUserMenu />
          </SidebarFooter>
          <SidebarRail />
        </Sidebar>
        <SidebarInset>
          <AppHeader />
          <main
            id="main-content"
            tabIndex={-1}
            className="min-w-0 flex-1 p-4 outline-none sm:p-6 lg:px-8 lg:py-8"
          >
            <div className="mx-auto w-full max-w-7xl">
              <Outlet key={activeCompany?.company.id} />
            </div>
          </main>
        </SidebarInset>
      </SidebarProvider>
    </FeedbackProvider>
  )
}
