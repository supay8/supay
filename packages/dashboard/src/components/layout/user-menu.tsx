import { useNavigate } from "react-router-dom"
import {
  Book,
  Check,
  ChevronsUpDown,
  ExternalLink,
  LogOut,
  MessageSquarePlus,
  Monitor,
  Moon,
  Sun,
  User,
} from "lucide-react"

import { useTheme } from "../../components/theme-provider"
import { useAuth } from "../../auth-context"
import { useFeedback } from "../../components/feedback/feedback-provider"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../components/ui/dropdown-menu"

const THEME_OPTIONS = [
  { value: "light", label: "Claro", icon: Sun },
  { value: "dark", label: "Oscuro", icon: Moon },
  { value: "system", label: "Sistema", icon: Monitor },
] as const

export function SidebarUserMenu({
  compact = false,
  showName = false,
  align,
}: {
  compact?: boolean
  showName?: boolean
  align?: "start" | "end"
}) {
  const navigate = useNavigate()
  const { theme, setTheme } = useTheme()
  const { user, activeCompany, logout } = useAuth()
  const { openFeedback } = useFeedback()

  function handleLogout() {
    logout()
    navigate("/login", { replace: true })
  }

  const name = user?.name ?? "Mi cuenta"
  const email = user?.email ?? ""
  const roleLabel =
    activeCompany?.role === "owner"
      ? "Propietario"
      : activeCompany?.role === "admin"
        ? "Administrador"
        : "Miembro"

  const avatarInitials =
    name
      .trim()
      .split(/\s+/)
      .slice(0, 2)
      .map((p) => p[0] ?? "")
      .join("")
      .toUpperCase() || "?"

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            className={
              compact
                ? showName
                  ? "flex h-9 min-w-0 shrink-0 items-center gap-2 rounded-md px-1.5 text-left outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
                  : "flex size-8 shrink-0 items-center justify-center rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring"
                : "flex w-full items-center justify-between gap-2 overflow-hidden rounded-md p-2 text-left transition-colors outline-none hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-ring"
            }
            aria-label="Menú de usuario"
          />
        }
      >
        <div className="flex min-w-0 items-center gap-3">
          <div
            className={`flex h-8 w-8 shrink-0 items-center justify-center ${compact ? "rounded-full" : "rounded-md"} bg-primary/10 text-xs font-semibold text-primary`}
          >
            {avatarInitials}
          </div>
          {!compact && (
            <div className="flex min-w-0 flex-col">
              <span className="truncate text-sm leading-tight font-medium text-foreground">
                {name}
              </span>
              <span className="truncate text-xs text-muted-foreground">
                {email || roleLabel}
              </span>
            </div>
          )}
        </div>
        {compact && showName && (
          <span className="hidden max-w-32 truncate text-[13px] font-medium sm:inline">
            {name}
          </span>
        )}
        {(!compact || showName) && (
          <ChevronsUpDown className="h-4 w-4 shrink-0 text-muted-foreground/50" />
        )}
      </DropdownMenuTrigger>

      {/* Se usa el ancho del trigger para que el menú encaje perfecto en el sidebar */}
      <DropdownMenuContent
        side={compact ? "bottom" : "top"}
        align={align ?? (compact ? "end" : "start")}
        className="w-[var(--radix-dropdown-menu-trigger-width)] min-w-56 rounded-lg"
      >
        {/* Encabezado del Dropdown (Patrón Vercel / Linear) */}
        <DropdownMenuLabel className="p-0 font-normal">
          <div className="flex items-center gap-3 px-2 py-2 text-left text-sm">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-primary/10 text-xs font-semibold text-primary">
              {avatarInitials}
            </div>
            <div className="grid flex-1 text-left text-sm leading-tight">
              <span className="truncate font-semibold text-foreground">
                {name}
              </span>
              <span className="truncate text-xs text-muted-foreground">
                {email || roleLabel}
              </span>
            </div>
          </div>
        </DropdownMenuLabel>

        <DropdownMenuSeparator />

        <DropdownMenuGroup>
          <DropdownMenuItem
            onClick={() => navigate("/account/profile")}
            className="cursor-pointer"
          >
            <User className="mr-2 h-4 w-4 text-muted-foreground" />
            Mi cuenta
          </DropdownMenuItem>
          <DropdownMenuItem onClick={openFeedback} className="cursor-pointer">
            <MessageSquarePlus className="mr-2 h-4 w-4 text-muted-foreground" />
            Feedback
          </DropdownMenuItem>
          <DropdownMenuItem className="cursor-pointer">
            <a
              href="https://docs.supay.dev"
              target="_blank"
              rel="noopener noreferrer"
              className="flex w-full items-center justify-between"
            >
              <div className="flex items-center gap-2">
                <Book className="h-4 w-4 text-muted-foreground" />
                <span>Documentación</span>
              </div>
              <ExternalLink className="h-4 w-4 text-muted-foreground" />
            </a>
          </DropdownMenuItem>
        </DropdownMenuGroup>

        <DropdownMenuSeparator />

        <DropdownMenuGroup>
          <DropdownMenuLabel className="text-xs font-medium tracking-wider text-muted-foreground uppercase">
            Apariencia
          </DropdownMenuLabel>
          {THEME_OPTIONS.map((option) => (
            <DropdownMenuItem
              key={option.value}
              onClick={() => setTheme(option.value)}
              className="cursor-pointer justify-between"
            >
              <div className="flex items-center">
                <option.icon className="mr-2 h-4 w-4 text-muted-foreground" />
                {option.label}
              </div>
              {theme === option.value && (
                <Check className="h-4 w-4 text-foreground" />
              )}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>

        <DropdownMenuSeparator />

        {/* Acción Destructiva Clara */}
        <DropdownMenuItem
          onClick={handleLogout}
          className="cursor-pointer text-destructive focus:bg-destructive/10 focus:text-destructive"
        >
          <LogOut className="mr-2 h-4 w-4" />
          Cerrar sesión
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
