import { useLocation } from "react-router-dom"
import { useAuth } from "../auth-context"
import { useDashboardExtensions } from "../dashboard-context"
import {
  findSettingsSection,
  settingsSectionsFor,
} from "../lib/nav-config"

export type NavigationScope = "account" | "company"

/** Derive navigation from the router; do not duplicate route state in effects. */
export function useSidebarNavigation(scope: NavigationScope) {
  const { pathname } = useLocation()
  const { navSections, accountNavSections, settingsNavSections } =
    useDashboardExtensions()
  const { activeCompany } = useAuth()
  const sandbox = Boolean(activeCompany?.company.sandbox)
  const hasSettings = navSections.some((section) =>
    section.items.some((item) => item.to === "/company")
  )
  const context =
    scope === "account"
      ? "account"
      : hasSettings && findSettingsSection(pathname, settingsNavSections)
        ? "settings"
        : "company"
  const models = {
    account: {
      sections: accountNavSections,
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
      sections: settingsSectionsFor(sandbox, settingsNavSections),
      label: "Configuración de empresa",
      back: { to: "/dashboard", label: "Panel de empresa" },
      exact: true,
    },
  }
  return { context, ...models[context] }
}
