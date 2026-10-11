import { NavLink, useLocation, Outlet } from "react-router-dom"

import { useDashboardExtensions } from "../../dashboard-context"
import { AppHeader } from "../../components/layout/header"
import { SidebarUserMenu } from "../../components/layout/user-menu"
import { FeedbackProvider } from "../../components/feedback/feedback-provider"
import {  SupayIcon } from "../../components/logo"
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
} from "../../components/ui/sidebar"
import { useAuth } from "../../auth-context"
import { useTheme } from "../theme-provider"

function NavItems({ sectionIndex }: { sectionIndex: number }) {
  const location = useLocation()
  const { navSections } = useDashboardExtensions()
  const section = navSections[sectionIndex]
  if (!section) return null
  

  return (
    <SidebarMenu>
      {section.items.map((item) => {
        const active =
          location.pathname === item.to ||
          location.pathname.endsWith(item.to + "/")
        return (
          <SidebarMenuItem key={item.to}>
            <SidebarMenuButton
              render={<NavLink to={item.to} />}
              isActive={active}
              tooltip={item.label}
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
  const { navSections } = useDashboardExtensions()
  const { activeCompany } = useAuth()
  const {theme} = useTheme();
  const currentTheme = theme === "dark" ? "dark" : "light";
  

  return (
    <FeedbackProvider>
    <SidebarProvider>
      <a href="#main-content" className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:left-2 focus:z-50 focus:rounded-md focus:bg-background focus:p-3 focus:shadow-lg">Ir al contenido</a>
      <Sidebar collapsible="icon">
        <SidebarHeader className="h-14 justify-center border-b border-border/60">
          <div className="flex items-center gap-2 px-2 group-data-[collapsible=icon]:hidden">
            <SupayIcon size={28} theme={currentTheme } className="shrink-0 text-primary" color="currentColor" />
            <span className="text-sm font-semibold tracking-tight">Supay</span>
          </div>
          <div className="hidden group-data-[collapsible=icon]:flex justify-center">
            <SupayIcon size={28} theme={currentTheme} className="text-primary" color="currentColor" />
          </div>
        </SidebarHeader>
        <SidebarContent>
          {navSections.map((section, index) => (
            <SidebarGroup key={section.label}>
              <SidebarGroupLabel className="text-xs font-semibold tracking-wider uppercase">
                {section.label}
              </SidebarGroupLabel>
              <SidebarGroupContent>
                <NavItems sectionIndex={index} />
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
        </SidebarContent>
        <SidebarFooter className="border-t border-border/60">
          <SidebarUserMenu />
        </SidebarFooter>
        <SidebarRail />
      </Sidebar>
      <SidebarInset>
        <AppHeader />
        <main id="main-content" tabIndex={-1} className="flex-1 min-w-0 p-4 outline-none md:p-6">
          <Outlet key={activeCompany?.company.id} />
        </main>
      </SidebarInset>
    </SidebarProvider>
    </FeedbackProvider>
  )
}
