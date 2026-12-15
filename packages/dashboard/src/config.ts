import type * as React from "react"

export type DashboardMode = "self-hosted" | "cloud"

export interface DashboardBranding {
  /** Nombre de producto mostrado en login/signup (por defecto "Supay"). */
  title?: string
  /** Logo en login/signup (por defecto el isotipo de Supay). */
  logo?: React.ReactNode
  /** Subtítulo bajo el título en login. */
  tagline?: string
}

export interface DashboardConfig {
  mode: DashboardMode
  branding?: DashboardBranding
  /** companyId por defecto para single-tenant self-hosted */
  defaultCompanyId?: string
  /** Ruta de acceso para sesiones expiradas (por defecto "/login"). */
  loginPath?: string
}
