import { useState } from "react"
import { Navigate, useNavigate } from "react-router-dom"
import { Building2, ArrowRight, Plus } from "lucide-react"
import { toast } from "sonner"
import { useAuth } from "../auth-context"
import { PageHeader } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"

function roleLabel(role: string): string {
  const r = role.trim().toLowerCase()
  if (r === "owner") return "Propietario"
  if (r === "admin") return "Administrador"
  if (r === "member" || r === "miembro") return "Miembro"
  return role
}

export function CompaniesPage() {
  const {
    companies,
    companiesLoading,
    activeCompany,
    switchCompany,
    refreshCompanies,
    openPersonalSandbox,
  } = useAuth()
  const navigate = useNavigate()
  const [isOpeningSandbox, setIsOpeningSandbox] = useState(false)

  async function handleOpenSandbox() {
    setIsOpeningSandbox(true)
    try {
      await openPersonalSandbox()
      navigate("/dashboard", { replace: true })
    } catch (err) {
      toast.error(
        err instanceof Error ? err.message : "No se pudo abrir el sandbox"
      )
    } finally {
      setIsOpeningSandbox(false)
    }
  }

  if (activeCompany?.company.sandbox) {
    return <Navigate to="/sandbox" replace />
  }

  function choose(id: string) {
    switchCompany(id)
    navigate("/dashboard", { replace: true })
  }

  const groups = new Map<string, typeof companies>()
  for (const entry of companies.filter((item) => !item.company.sandbox)) {
    const id = entry.company.workspace_account_id ?? entry.company.id
    groups.set(id, [...(groups.get(id) ?? []), entry])
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Empresas"
        description="Elige una empresa para entrar a su panel de actividad, facturación e integración."
        actions={
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              className="shrink-0 cursor-pointer"
              disabled={isOpeningSandbox}
              onClick={() => void handleOpenSandbox()}
            >
              {isOpeningSandbox ? "Abriendo…" : "Abrir Sandbox"}
            </Button>
            <Button onClick={() => navigate("/companies/new")}>
              <Plus className="size-4" /> Nueva empresa
            </Button>
          </div>
        }
      />
      {companiesLoading ? (
        <p role="status" className="text-sm text-muted-foreground">
          Cargando empresas…
        </p>
      ) : groups.size === 0 ? (
        <div className="rounded-lg border border-dashed bg-card p-10 text-center">
          <Building2 className="mx-auto mb-3 size-6 text-muted-foreground" />
          <h2 className="text-sm font-semibold">Tu primera empresa en Supay</h2>
          <p className="mt-2 text-sm text-muted-foreground">
            Crea una empresa para comenzar tu integración fiscal.
          </p>
          <Button className="mt-5" onClick={() => navigate("/companies/new")}>
            Crear empresa
          </Button>
        </div>
      ) : (
        <div className="overflow-x-auto rounded-lg border bg-card">
          <table className="w-full text-left text-sm" aria-label="Mis empresas">
            <thead className="border-b text-xs text-muted-foreground">
              <tr>
                <th className="px-4 py-3 font-medium">Empresa</th>
                <th className="hidden px-4 py-3 font-medium sm:table-cell">
                  NIT
                </th>
                <th className="hidden px-4 py-3 font-medium md:table-cell">
                  Rol
                </th>
                <th className="px-4 py-3">
                  <span className="sr-only">Abrir empresa</span>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y">
              {Array.from(groups.entries()).map(([id, entries]) => {
                const selected =
                  entries.find(
                    (entry) => entry.company.id === activeCompany?.company.id
                  ) ?? entries[0]
                return (
                  <tr key={id} className="transition-colors hover:bg-muted/40">
                    <td className="px-4 py-4">
                      <button
                        type="button"
                        onClick={() => choose(selected.company.id)}
                        className="flex items-center gap-3 rounded text-left outline-none hover:text-primary focus-visible:ring-2 focus-visible:ring-ring"
                        aria-label={`Entrar a ${selected.company.business_name}`}
                      >
                        <Building2
                          aria-hidden="true"
                          className="size-4 shrink-0 text-muted-foreground"
                        />
                        <span>
                          <span className="block font-medium">
                            {selected.company.business_name}
                          </span>
                          <span className="mt-1 block text-xs text-muted-foreground sm:hidden">
                            NIT {selected.company.nit}
                          </span>
                        </span>
                      </button>
                    </td>
                    <td className="hidden px-4 py-4 font-mono text-xs text-muted-foreground sm:table-cell">
                      {selected.company.nit}
                    </td>
                    <td className="hidden px-4 py-4 text-xs text-muted-foreground md:table-cell">
                      {roleLabel(selected.role)}
                    </td>
                    <td className="px-4 py-4 text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => choose(selected.company.id)}
                        aria-label={`Abrir empresa ${selected.company.business_name}`}
                      >
                        Abrir <ArrowRight className="size-3.5" />
                      </Button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <Button
        variant="ghost"
        size="sm"
        className="self-start"
        onClick={() => refreshCompanies()}
      >
        Actualizar empresas
      </Button>
    </div>
  )
}
