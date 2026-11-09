import {
  Activity,
  Bell,
  User,
  AlertTriangle,
  Boxes,
  Building2,
  FileText,
  KeyRound,
  Layers,
  LayoutDashboard,
  MapPin,
  Package,
  Plug,
  Settings,
  ShieldCheck,
  ShoppingCart,
  Store,
  Users,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"

export interface NavItem {
  label: string
  to: string
  icon: LucideIcon
}

export interface NavSection {
  label: string
  /** Los ítems son rutas de primer nivel: el breadcrumb muestra solo el ítem. */
  flat: boolean
  items: NavItem[]
}

export const NAV_SECTIONS: NavSection[] = [
  {
    label: "Espacio de trabajo",
    flat: true,
    items: [
      { label: "Actividad", to: "/dashboard", icon: LayoutDashboard },
      { label: "API keys", to: "/company/api-keys", icon: KeyRound },
      { label: "Sandbox", to: "/sandbox", icon: Plug },
      { label: "Facturas", to: "/invoices", icon: FileText },
      { label: "Clientes", to: "/customers", icon: Users },
      {
        label: "Contingencia",
        to: "/operation/contingencia",
        icon: AlertTriangle,
      },
      { label: "Lotes", to: "/operation/lotes", icon: Boxes },
      { label: "Compras", to: "/operation/compras", icon: ShoppingCart },
      { label: "Configuración", to: "/company", icon: Settings }
    ],
  }
]

/** Personal account navigation is independent of every company. */
export const ACCOUNT_NAV_SECTIONS: NavSection[] = [
  {
    label: "Cuenta personal",
    flat: true,
    items: [
      { label: "Empresas", to: "/companies", icon: Building2 },
      { label: "Perfil", to: "/account/profile", icon: User },
      { label: "Actividad", to: "/account/activity", icon: Activity },
      { label: "Notificaciones", to: "/account/notifications", icon: Bell },
      { label: "Seguridad", to: "/account/security", icon: ShieldCheck },
      { label: "Configuración", to: "/account/settings", icon: Settings },
    ],
  },
]

/** Configuration destinations are local navigation, not global sidebar entries. */
export const SETTINGS_SECTIONS: NavSection[] = [
  {
    label: "Empresa",
    flat: false,
    items: [
      { label: "Datos generales", to: "/company", icon: Building2 },
      { label: "Sucursales", to: "/company/branches", icon: MapPin },
      { label: "Puntos de venta", to: "/company/points-of-sale", icon: Store },
    ],
  },
  {
    label: "Facturación SIAT",
    flat: false,
    items: [
      { label: "Parámetros SIAT", to: "/company/fiscal", icon: Settings },
      { label: "Conexión SIAT", to: "/company/siat", icon: Plug },
      {
        label: "Certificado digital",
        to: "/company/certificates",
        icon: ShieldCheck,
      },
      { label: "Actividades y sectores", to: "/company/sectors", icon: Layers },
      { label: "Catálogo SIN", to: "/products", icon: Package },
      { label: "Catálogos fiscales", to: "/catalogs", icon: Layers },
    ],
  },
  {
    label: "Integración",
    flat: false,
    items: [
      { label: "Notificaciones", to: "/company/integration", icon: Settings },
      { label: "API keys", to: "/company/api-keys", icon: KeyRound },
    ],
  },
]

export function findSettingsSection(pathname: string): NavSection | undefined {
  const normalized = pathname.replace(/\/+$/, "") || "/"
  return SETTINGS_SECTIONS.find((section) =>
    section.items.some((item) => item.to === normalized)
  )
}

export function isNavItemActive(pathname: string, to: string): boolean {
  const normalized = pathname.replace(/\/+$/, "") || "/"
  return (
    normalized === to ||
    (to === "/company" && !!findSettingsSection(normalized))
  )
}

export interface ActiveNav {
  parent?: string
  parentTo?: string
  child?: string
  childTo?: string
}

const CHILD_OVERRIDES: Record<string, string> = {
  "/account": "Mi cuenta",
}

export function mergeNavSections(
  defaults: NavSection[],
  extensions?: NavSection[] | ((defaults: NavSection[]) => NavSection[])
): NavSection[] {
  if (!extensions) return defaults
  if (typeof extensions === "function") return extensions(defaults)
  return [...defaults, ...extensions]
}

export function findActiveNav(
  pathname: string,
  sections: NavSection[] = NAV_SECTIONS
): ActiveNav | null {
  if (pathname === "/setup") {
    return {
      parent: "Empresa",
      parentTo: "/company",
      child: "Configuración inicial",
      childTo: "/setup",
    }
  }

  if (
    sections.some((section) =>
      section.items.some((item) => item.to === "/company")
    )
  ) {
    const settingsSection = findSettingsSection(pathname)
    const destination = settingsSection?.items.find(
      (item) => item.to === pathname.replace(/\/+$/, "")
    )
    if (destination)
      return {
        parent: "Configuración",
        parentTo: "/company",
        child: destination.label,
        childTo: destination.to,
      }
  }

  for (const section of sections) {
    for (const item of section.items) {
      if (pathname === item.to) {
        if (section.flat) return { child: item.label, childTo: item.to }
        return {
          parent: section.label,
          parentTo: item.to,
          child: item.label,
          childTo: item.to,
        }
      }
    }
  }

  const override = CHILD_OVERRIDES[pathname]
  if (override) {
    return {
      parent: "Inicio",
      parentTo: "/dashboard",
      child: override,
      childTo: pathname,
    }
  }

  for (const section of sections) {
    if (section.flat) continue
    const item = section.items.find((i) => pathname.startsWith(i.to))
    if (item) {
      return {
        parent: section.label,
        parentTo: item.to,
        child: item.label,
        childTo: item.to,
      }
    }
  }

  return null
}
