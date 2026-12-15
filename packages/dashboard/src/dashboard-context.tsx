import * as React from "react"
import type { DashboardConfig } from "./config"
import type { NavSection } from "./lib/nav-config"

export interface DashboardPages {
  login?: React.ComponentType
  signup?: React.ComponentType
}

export interface DashboardExtensions {
  config: DashboardConfig
  navSections: NavSection[]
  /** Menú de cuenta personal (ya mezclado con extensiones del host). */
  accountNavSections: NavSection[]
  /** Menú de configuración de empresa (ya mezclado con extensiones). */
  settingsNavSections: NavSection[]
  /** Reemplazo de páginas del núcleo (login/signup) por las del host. */
  pages?: DashboardPages
  /** Prefijo de la app (router basename). */
  basename?: string
  capabilities?: Record<string, unknown>
  slots?: {
    headerActions?: React.ReactNode
    sidebarFooter?: React.ReactNode
  }
}

const DashboardExtensionsContext = React.createContext<DashboardExtensions | null>(null)

export function DashboardExtensionsProvider({
  value,
  children,
}: {
  value: DashboardExtensions
  children: React.ReactNode
}) {
  return (
    <DashboardExtensionsContext.Provider value={value}>
      {children}
    </DashboardExtensionsContext.Provider>
  )
}

export function useDashboardExtensions(): DashboardExtensions {
  const ctx = React.useContext(DashboardExtensionsContext)
  if (!ctx) throw new Error("useDashboardExtensions must be used within SupayDashboard")
  return ctx
}

/** Modo de despliegue: "self-hosted" o "cloud". */
export function useDashboardMode(): DashboardConfig["mode"] {
  return useDashboardExtensions().config.mode
}

/**
 * Capacidad aportada por el host vía `capabilities` (p. ej. `billing`).
 * Devuelve `undefined` si el host no la declara; úsalo para ocultar UI premium.
 */
export function useCapability<T = unknown>(key: string): T | undefined {
  return useDashboardExtensions().capabilities?.[key] as T | undefined
}
