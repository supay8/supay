/**
 * Dónde se monta una ruta extra aportada por el host (p. ej. supay-cloud):
 * - `company`  → AppShell con empresa activa (por defecto): /billing, /usage…
 * - `settings` → igual que `company`, pero la barra lateral cambia al menú de
 *                configuración de empresa.
 * - `account`  → AccountShell (cuenta personal, sin empresa seleccionada).
 * - `public`   → sin autenticación ni shell (checkout, callbacks de auth…).
 */
export type DashboardRouteScope = "company" | "settings" | "account" | "public"

export interface ScopedRoute {
  path: string
  scope?: DashboardRouteScope
}

export function groupRoutesByScope<T extends ScopedRoute>(
  routes: readonly T[] = []
): Record<DashboardRouteScope, T[]> {
  const groups: Record<DashboardRouteScope, T[]> = {
    company: [],
    settings: [],
    account: [],
    public: [],
  }
  for (const route of routes) groups[route.scope ?? "company"].push(route)
  return groups
}
