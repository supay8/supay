import { useLocation } from "react-router-dom"
import { useDashboardExtensions } from "../dashboard-context"
import {
  ACCOUNT_NAV_SECTIONS,
  SETTINGS_SECTIONS,
  findSettingsSection,
} from "../lib/nav-config"

export type NavigationScope = "account" | "company"

/** Derive navigation from the router; do not duplicate route state in effects. */
export function useSidebarNavigation(scope: NavigationScope) {
  const { pathname } = useLocation()
  const { navSections } = useDashboardExtensions()
  const hasSettings = navSections.some((section) =>
    section.items.some((item) => item.to === "/company")
  )
  const context =
    scope === "account"
      ? "account"
      : hasSettings && findSettingsSection(pathname)
        ? "settings"
        : "company"
  const models = {
    account: {
      sections: ACCOUNT_NAV_SECTIONS,
      label: "Navegación de cuenta",
      back: null,
      exact: true,
    },
    company: {
      sections: navSections,
      label: "Navegación de empresa",
      back: { to: "/companies", label: "Mi cuenta" },
      exact: false,
    },
    settings: {
      sections: SETTINGS_SECTIONS,
      label: "Configuración de empresa",
      back: { to: "/dashboard", label: "Panel de empresa" },
      exact: true,
    },
  }
  return { context, ...models[context] }
}
