import { useNavigate } from "react-router-dom"
import { Check, ChevronsUpDown, Plus } from "lucide-react"

import { useAuth } from "../../auth-context"
import { Badge } from "../../components/ui/badge"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "../../components/ui/dropdown-menu"

function initials(name: string): string {
  const parts = name.trim().split(/\s+/)
  const first = parts[0]?.[0] ?? "?"
  const last = parts.length > 1 ? (parts[parts.length - 1]?.[0] ?? "") : ""
  return (first + last).toUpperCase()
}

export function OrganizationSwitcher() {
  const navigate = useNavigate()
  const { companies, activeCompany, switchCompany } = useAuth()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            className="flex h-9 min-w-0 items-center gap-2 rounded-md px-1.5 outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring/40"
            aria-label={`Cambiar empresa: ${activeCompany?.company.business_name ?? "Sin empresa"}`}
          />
        }
      >
        <span className="grid size-6 shrink-0 place-items-center rounded bg-muted text-[9px] font-semibold text-foreground">
          {activeCompany ? initials(activeCompany.company.business_name) : "?"}
        </span>
        <span className="max-w-24 truncate text-xs font-medium tracking-tight sm:max-w-40 lg:max-w-52">
          {activeCompany?.company.business_name ?? "Sin empresa"}
        </span>
        <ChevronsUpDown className="size-3 shrink-0 text-muted-foreground opacity-60" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-64">
        <DropdownMenuLabel>Mis empresas</DropdownMenuLabel>
        {companies.map((uc) => {
          const isActive = uc.company.id === activeCompany?.company.id
          return (
            <DropdownMenuItem
              key={uc.company.id}
              className="gap-2.5"
              onClick={() => {
                switchCompany(uc.company.id)
                navigate("/dashboard")
              }}
            >
              <span className="grid size-6 shrink-0 place-items-center rounded bg-primary text-[10px] font-semibold text-primary-foreground">
                {initials(uc.company.business_name)}
              </span>
              <span className="flex min-w-0 flex-col">
                <span className="truncate text-[13px] font-medium">
                  {uc.company.business_name}
                </span>
                <span className="flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
                  {uc.company.sandbox
                    ? "Espacio de prueba"
                    : `NIT ${uc.company.nit}`}
                  <Badge variant="outline" className="h-3.5 px-1 text-[9px]">
                    {uc.company.sandbox
                      ? "Sandbox"
                      : uc.company.ambiente === "PRODUCCION"
                        ? "Producción"
                        : "Piloto"}
                  </Badge>
                </span>
              </span>
              {isActive && <Check className="ml-auto size-4 shrink-0" />}
            </DropdownMenuItem>
          )
        })}
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          <DropdownMenuItem
            onClick={() => navigate("/companies")}
            className="gap-2.5"
          >
            <Plus className="size-4" />
            Gestionar empresas
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
