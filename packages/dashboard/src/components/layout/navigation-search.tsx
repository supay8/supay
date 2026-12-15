import { useEffect, useState } from "react"
import { useNavigate } from "react-router-dom"
import { ArrowRight, FileWarning, Search, WandSparkles } from "lucide-react"
import { useAuth } from "../../auth-context"
import { useDashboardExtensions } from "../../dashboard-context"
import { settingsSectionsFor } from "../../lib/nav-config"
import { Button } from "../ui/button"
import {
  Command,
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandSeparator,
  CommandShortcut,
} from "../ui/command"

function Kbd({ children }: { children: React.ReactNode }) {
  return (
    <kbd className="inline-flex h-5 min-w-5 items-center justify-center rounded border border-border bg-muted/50 px-1.5 font-sans text-[10px] font-medium text-muted-foreground">
      {children}
    </kbd>
  )
}

export function NavigationSearch() {
  const [open, setOpen] = useState(false)
  const [isMac] = useState(
    () => typeof navigator !== "undefined" && /Mac|iPhone|iPad/i.test(navigator.platform)
  )
  const navigate = useNavigate()
  const { navSections, settingsNavSections } = useDashboardExtensions()
  const { activeCompany } = useAuth()
  const sandbox = Boolean(activeCompany?.company.sandbox)
  const hasSettings = navSections.some((section) =>
    section.items.some((item) => item.to === "/company")
  )
  const visibleRoutes = new Set(
    navSections.flatMap((section) => section.items.map((item) => item.to))
  )
  const searchSections = hasSettings
    ? [
        ...navSections,
        ...settingsSectionsFor(sandbox, settingsNavSections).map((section) => ({
          ...section,
          label: `Configuración · ${section.label}`,
          items: section.items.filter((item) => !visibleRoutes.has(item.to)),
        })).filter((section) => section.items.length > 0),
      ]
    : navSections

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
        event.preventDefault()
        setOpen((current) => !current)
      }
    }
    document.addEventListener("keydown", onKeyDown)
    return () => document.removeEventListener("keydown", onKeyDown)
  }, [])

  function go(to: string) {
    setOpen(false)
    navigate(to)
  }

  return (
    <>
      <Button
        variant="outline"
        className="h-8 gap-2 rounded-full border-border/70 bg-background px-2.5 text-muted-foreground shadow-none hover:bg-muted/50 hover:text-foreground xl:w-60 xl:justify-start"
        aria-label="Buscar secciones y acciones"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-keyshortcuts="Control+k Meta+k"
        onClick={() => setOpen(true)}
      >
        <Search className="size-4" />
        <span className="hidden text-[13px] xl:inline">Buscar en Supay</span>
        <span className="ml-auto hidden items-center gap-1 xl:flex">
          <Kbd>{isMac ? "⌘" : "Ctrl"}</Kbd>
          <Kbd>K</Kbd>
        </span>
      </Button>

      <CommandDialog
        open={open}
        onOpenChange={setOpen}
        title="Buscar en Supay"
        description="Busca una sección o una acción. Usa las flechas para elegir y Enter para abrir."
        // `!` fuerza el centrado: el CommandDialog de shadcn trae `top-1/3 translate-y-0` por defecto.
        className="top-1/2! -translate-y-1/2! overflow-hidden rounded-xl p-0 shadow-2xl sm:max-w-xl"
      >
        <Command>
          <CommandInput
            placeholder="Buscar secciones y acciones…"
            aria-label="Buscar secciones y acciones"
          />
          {/* Altura fija: el diálogo no "salta" al filtrar resultados */}
          <CommandList className="h-[min(55vh,360px)] max-h-none">
            <CommandEmpty>
              No encontramos esa sección. Prueba con facturas, SIAT o empresa.
            </CommandEmpty>
            <CommandGroup heading="Accesos rápidos">
              <CommandItem
                value="Revisar facturas rechazadas errores"
                onSelect={() => go("/invoices?status=REJECTED")}
              >
                <FileWarning /> Revisar facturas rechazadas
                <CommandShortcut>
                  <ArrowRight className="size-3.5" />
                </CommandShortcut>
              </CommandItem>
              <CommandItem
                value="Configuración guiada pasos integrar empresa certificado token"
                onSelect={() => go("/setup")}
              >
                <WandSparkles /> Configuración guiada
                <CommandShortcut>
                  <ArrowRight className="size-3.5" />
                </CommandShortcut>
              </CommandItem>
            </CommandGroup>
            <CommandSeparator />
            {searchSections.map((section) => (
              <CommandGroup key={section.label} heading={section.label}>
                {section.items.map((item) => (
                  <CommandItem
                    key={item.to}
                    value={`${section.label} ${item.label} ${item.to}`}
                    onSelect={() => go(item.to)}
                  >
                    <item.icon /> {item.label}
                  </CommandItem>
                ))}
              </CommandGroup>
            ))}
          </CommandList>
          <div className="flex items-center justify-between border-t border-border/60 bg-muted/30 px-3 py-2 text-[11px] text-muted-foreground">
            <span className="flex items-center gap-1.5">
              <Kbd>↑</Kbd>
              <Kbd>↓</Kbd>
              navegar
              <Kbd>↵</Kbd>
              abrir
            </span>
            <span className="flex items-center gap-1.5">
              <Kbd>Esc</Kbd>
              cerrar
            </span>
          </div>
        </Command>
      </CommandDialog>
    </>
  )
}