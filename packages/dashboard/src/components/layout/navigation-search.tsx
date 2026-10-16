import { useEffect, useState } from "react"
import { useNavigate } from "react-router-dom"
import { ArrowRight, FileWarning, Search, WandSparkles } from "lucide-react"
import { useDashboardExtensions } from "../../dashboard-context"
import { SETTINGS_SECTIONS } from "../../lib/nav-config"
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

export function NavigationSearch() {
  const [open, setOpen] = useState(false)
  const navigate = useNavigate()
  const { navSections } = useDashboardExtensions()
  const hasSettings = navSections.some((section) =>
    section.items.some((item) => item.to === "/company")
  )
  const visibleRoutes = new Set(
    navSections.flatMap((section) => section.items.map((item) => item.to))
  )
  const searchSections = hasSettings
    ? [
        ...navSections,
        ...SETTINGS_SECTIONS.map((section) => ({
          ...section,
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
        className="h-9 gap-2 border-border/70 bg-background px-2.5 text-muted-foreground shadow-none 2xl:w-52 2xl:justify-start"
        aria-label="Buscar secciones y acciones"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-keyshortcuts="Control+k Meta+k"
        onClick={() => setOpen(true)}
      >
        <Search className="size-4" />
        <span className="hidden text-xs 2xl:inline">Buscar en Supay</span>
        <kbd className="ml-auto hidden rounded border px-1.5 py-0.5 font-sans text-[10px] 2xl:inline">
          ⌘ / Ctrl K
        </kbd>
      </Button>
      <CommandDialog
        open={open}
        onOpenChange={setOpen}
        title="Buscar en Supay"
        description="Busca una sección o una acción. Usa las flechas para elegir y Enter para abrir."
        className="sm:max-w-lg"
      >
        <Command>
          <CommandInput
            placeholder="Buscar secciones y acciones…"
            aria-label="Buscar secciones y acciones"
          />
          <CommandList className="max-h-[min(60vh,400px)]">
            <CommandEmpty>
              No encontramos esa sección. Prueba con facturas, SIAT o empresa.
            </CommandEmpty>
            <CommandGroup heading="Accesos rápidos">
              <CommandItem
                value="Revisar facturas rechazadas errores"
                onSelect={() => go("/invoices?status=REJECTED")}
              >
                <FileWarning /> Revisar facturas rechazadas{" "}
                <CommandShortcut>
                  <ArrowRight className="size-3.5" />
                </CommandShortcut>
              </CommandItem>
              <CommandItem
                value="Configuración inicial pasos integrar empresa"
                onSelect={() => go("/setup")}
              >
                <WandSparkles /> Configuración inicial{" "}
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
          <div className="flex items-center justify-between border-t px-3 py-2 text-[11px] text-muted-foreground">
            <span>↑ ↓ para navegar · Enter para abrir</span>
            <span>Esc para cerrar</span>
          </div>
        </Command>
      </CommandDialog>
    </>
  )
}
