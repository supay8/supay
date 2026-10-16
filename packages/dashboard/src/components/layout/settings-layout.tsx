import { Link, Outlet, useLocation } from "react-router-dom"
import { SETTINGS_SECTIONS, findSettingsSection } from "../../lib/nav-config"

export function SettingsLayout() {
  const { pathname } = useLocation()
  const section = findSettingsSection(pathname) ?? SETTINGS_SECTIONS[0]
  const normalized = pathname.replace(/\/+$/, "")

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col gap-3">
        <p className="text-xs font-medium text-muted-foreground">
          Configuración
        </p>
        <nav
          aria-label="Áreas de configuración"
          className="flex gap-1 overflow-x-auto border-b"
        >
          {SETTINGS_SECTIONS.map((area) => (
            <Link
              key={area.label}
              to={area.items[0].to}
              aria-current={area === section ? "true" : undefined}
              className={`shrink-0 border-b-2 px-3 py-3 text-sm transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset ${area === section ? "border-foreground font-medium" : "border-transparent text-muted-foreground hover:text-foreground"}`}
            >
              {area.label}
            </Link>
          ))}
        </nav>
        <nav
          aria-label={`Secciones de ${section.label}`}
          className="flex flex-wrap gap-1"
        >
          {section.items.map((item) => (
            <Link
              key={item.to}
              to={item.to}
              aria-current={normalized === item.to ? "page" : undefined}
              className={`rounded-md px-3 py-2 text-xs transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring ${normalized === item.to ? "bg-muted font-medium text-foreground" : "text-muted-foreground hover:bg-muted/60 hover:text-foreground"}`}
            >
              {item.label}
            </Link>
          ))}
        </nav>
      </div>
      <Outlet />
    </div>
  )
}
