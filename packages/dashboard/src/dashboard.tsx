import * as React from "react"
import { BrowserRouter } from "react-router-dom"
import type { QueryClient } from "@tanstack/react-query"
import type { DashboardHost } from "./host"
import type { DashboardConfig } from "./config"
import type { NavSection } from "./lib/nav-config"
import {
  ACCOUNT_NAV_SECTIONS,
  NAV_SECTIONS,
  SETTINGS_SECTIONS,
  mergeNavSections,
} from "./lib/nav-config"
import { DashboardHostProvider } from "./host-context"
import { AuthProvider } from "./auth-context"
import { DashboardExtensionsProvider, type DashboardPages } from "./dashboard-context"
import { DashboardProviders } from "./providers"
import { DashboardRoutes, type DashboardRoute } from "./routing"

type NavSectionsExtension =
  | NavSection[]
  | ((defaults: NavSection[]) => NavSection[])

export interface SupayDashboardProps {
  mode?: "self-hosted" | "cloud"
  host: DashboardHost
  config?: DashboardConfig
  /**
   * Rutas extra para Cloud (ej /billing, /usage). Cada ruta indica su `scope`
   * (company por defecto, settings, account o public).
   */
  routes?: DashboardRoute[]
  /** Menú de empresa: secciones extra o función de merge con los defaults. */
  navSections?: NavSectionsExtension
  /** Menú de cuenta personal (/companies, /account/*). */
  accountNavSections?: NavSectionsExtension
  /** Menú de configuración de empresa (/company/*). */
  settingsNavSections?: NavSectionsExtension
  /** Reemplaza páginas del núcleo, p. ej. login/signup con Better Auth. */
  pages?: DashboardPages
  /** Prefijo si la app no vive en la raíz (router basename). */
  basename?: string
  queryClient?: QueryClient
  capabilities?: Record<string, unknown>
  slots?: {
    headerActions?: React.ReactNode
    sidebarFooter?: React.ReactNode
  }
  /** Si true, no crea BrowserRouter interno (útil si host ya provee router) */
  disableRouter?: boolean
}

function SupayDashboardInner({
  routes,
}: {
  routes?: DashboardRoute[]
}) {
  return <DashboardRoutes extraRoutes={routes} />
}

export function SupayDashboard({
  mode = "self-hosted",
  host,
  config,
  routes,
  navSections,
  accountNavSections,
  settingsNavSections,
  pages,
  basename,
  queryClient,
  capabilities,
  slots,
  disableRouter,
}: SupayDashboardProps) {
  const mergedNav = mergeNavSections(NAV_SECTIONS, navSections)
  const mergedAccountNav = mergeNavSections(ACCOUNT_NAV_SECTIONS, accountNavSections)
  const mergedSettingsNav = mergeNavSections(SETTINGS_SECTIONS, settingsNavSections)
  const dashboardConfig: DashboardConfig = {
    ...config,
    mode: config?.mode ?? mode,
  }

  const content = (
    <DashboardHostProvider host={host}>
      <AuthProvider loginPath={dashboardConfig.loginPath} basename={basename}>
      <DashboardExtensionsProvider
        value={{
          config: dashboardConfig,
          navSections: mergedNav,
          accountNavSections: mergedAccountNav,
          settingsNavSections: mergedSettingsNav,
          pages,
          basename,
          capabilities,
          slots,
        }}
      >
        <DashboardProviders queryClient={queryClient}>
          {disableRouter ? (
            <SupayDashboardInner routes={routes} />
          ) : (
            <BrowserRouter basename={basename}>
              <SupayDashboardInner routes={routes} />
            </BrowserRouter>
          )}
        </DashboardProviders>
      </DashboardExtensionsProvider>
      </AuthProvider>
    </DashboardHostProvider>
  )

  return content
}

export type { DashboardRoute, NavSection }
