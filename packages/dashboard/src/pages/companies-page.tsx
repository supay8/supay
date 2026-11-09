import { useState, type FormEvent } from "react"
import { useNavigate } from "react-router-dom"
import { Building2, ArrowRight, Plus } from "lucide-react"
import { useAuth } from "../auth-context"
import { HostError } from "../host"
import { NIT_ERROR, isValidNit } from "../lib/validation"
import { PageHeader } from "../components/shared/page-parts"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "../components/ui/dialog"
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
    createCompany,
    refreshCompanies,
  } = useAuth()
  const navigate = useNavigate()
  const [createOpen, setCreateOpen] = useState(false)
  const [sandbox, setSandbox] = useState(true)
  const [nit, setNit] = useState("")
  const [businessName, setBusinessName] = useState("")
  const [municipio, setMunicipio] = useState("")
  const [direccion, setDireccion] = useState("")
  const [telefono, setTelefono] = useState("")
  const [isLoading, setIsLoading] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const nitValid = isValidNit(nit)
  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError(null)
    if (!sandbox && !nitValid) {
      setError(NIT_ERROR)
      return
    }
    setIsLoading(true)
    try {
      await createCompany({
        sandbox,
        nit: sandbox ? undefined : nit.trim(),
        business_name: businessName.trim(),
        municipio: municipio.trim() || undefined,
        direccion: direccion.trim() || undefined,
        telefono: telefono.trim() || undefined,
      })
      navigate(sandbox ? "/sandbox" : "/setup", { replace: true })
    } catch (err) {
      if (err instanceof HostError && err.status === 409) {
        setError("Ya existe una empresa registrada con este NIT.")
      } else if (err instanceof Error) {
        setError(
          err.message || "No se pudo crear la empresa. Intenta de nuevo."
        )
      } else {
        setError("No se pudo crear la empresa. Intenta de nuevo.")
      }
    } finally {
      setIsLoading(false)
    }
  }

  function choose(id: string) {
    switchCompany(id)
    navigate("/dashboard", { replace: true })
  }

  // Sandbox and Real are environments of one company, not separate account rows.
  const groups = new Map<string, typeof companies>()
  for (const entry of companies) {
    const id = entry.company.workspace_account_id ?? entry.company.id
    groups.set(id, [...(groups.get(id) ?? []), entry])
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Empresas"
        description="Elige una empresa para entrar a su panel de actividad, facturación e integración."
        actions={
          <Button onClick={() => setCreateOpen(true)}>
            <Plus className="size-4" /> Nueva empresa
          </Button>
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
          <Button className="mt-5" onClick={() => setCreateOpen(true)}>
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
                  Entornos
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
                  ) ??
                  entries.find((entry) => entry.company.sandbox) ??
                  entries[0]
                const live = entries.find((entry) => !entry.company.sandbox)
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
                          <span className="mt-1 block text-xs text-muted-foreground">
                            {live
                              ? `NIT ${live.company.nit}`
                              : "Empresa con entorno de prueba"}
                          </span>
                        </span>
                      </button>
                    </td>
                    <td className="hidden px-4 py-4 text-xs text-muted-foreground sm:table-cell">
                      {entries.some((entry) => entry.company.sandbox) &&
                        "Sandbox"}
                      {live &&
                        `${entries.some((entry) => entry.company.sandbox) ? " · " : ""}Real / ${live.company.ambiente === "PRODUCCION" ? "Producción" : "Piloto"}`}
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
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="max-h-[85dvh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Nueva empresa</DialogTitle>
            <DialogDescription>
              Crea un espacio fiscal independiente. Puedes comenzar en Sandbox.
            </DialogDescription>
          </DialogHeader>
          <form onSubmit={handleSubmit} className="space-y-4">
            {error && (
              <p role="alert" className="text-destructive font-mono text-sm">
                {error}
              </p>
            )}
            <label className="flex items-start gap-3 rounded-lg border p-3 text-sm">
              <input
                type="checkbox"
                checked={sandbox}
                onChange={(e) => setSandbox(e.target.checked)}
                className="mt-1"
              />
              <span>
                <strong className="block">Empezar en sandbox</strong>
                <span className="text-muted-foreground">
                  Prueba la integración sin NIT ni certificado. Los datos reales
                  tendrán su propio espacio.
                </span>
              </span>
            </label>
            {!sandbox && (
              <div className="space-y-1.5">
                <label
                  htmlFor="company-nit"
                  className="text-muted-foreground block font-mono text-xs uppercase tracking-wider"
                >
                  NIT *
                </label>
                <input
                  id="company-nit"
                  type="text"
                  required
                  value={nit}
                  onChange={(event) => setNit(event.target.value)}
                  placeholder="123456789"
                  className="bg-background border-input text-foreground placeholder:text-muted-foreground/50 focus:border-primary focus:ring-primary h-10 w-full rounded-md border px-3 font-mono text-sm transition-all focus:ring-1 focus:outline-none"
                />
              </div>
            )}
            <div className="space-y-1.5">
              <label
                htmlFor="company-name"
                className="text-muted-foreground block font-mono text-xs uppercase tracking-wider"
              >
                Razón social *
              </label>
              <input
                id="company-name"
                type="text"
                required
                value={businessName}
                onChange={(event) => setBusinessName(event.target.value)}
                placeholder="Mi Empresa SRL"
                className="bg-background border-input text-foreground placeholder:text-muted-foreground/50 focus:border-primary focus:ring-primary h-10 w-full rounded-md border px-3 font-mono text-sm transition-all focus:ring-1 focus:outline-none"
              />
            </div>
            <div className="space-y-1.5">
              <label
                htmlFor="company-municipio"
                className="text-muted-foreground block font-mono text-xs uppercase tracking-wider"
              >
                Municipio
              </label>
              <input
                id="company-municipio"
                type="text"
                value={municipio}
                onChange={(event) => setMunicipio(event.target.value)}
                placeholder="La Paz"
                className="bg-background border-input text-foreground placeholder:text-muted-foreground/50 focus:border-primary focus:ring-primary h-10 w-full rounded-md border px-3 font-mono text-sm transition-all focus:ring-1 focus:outline-none"
              />
            </div>
            <div className="space-y-1.5">
              <label
                htmlFor="company-direccion"
                className="text-muted-foreground block font-mono text-xs uppercase tracking-wider"
              >
                Dirección
              </label>
              <input
                id="company-direccion"
                type="text"
                value={direccion}
                onChange={(event) => setDireccion(event.target.value)}
                placeholder="Av. Principal #123"
                className="bg-background border-input text-foreground placeholder:text-muted-foreground/50 focus:border-primary focus:ring-primary h-10 w-full rounded-md border px-3 font-mono text-sm transition-all focus:ring-1 focus:outline-none"
              />
            </div>
            <div className="space-y-1.5">
              <label
                htmlFor="company-telefono"
                className="text-muted-foreground block font-mono text-xs uppercase tracking-wider"
              >
                Teléfono
              </label>
              <input
                id="company-telefono"
                type="text"
                value={telefono}
                onChange={(event) => setTelefono(event.target.value)}
                placeholder="2 123456"
                className="bg-background border-input text-foreground placeholder:text-muted-foreground/50 focus:border-primary focus:ring-primary h-10 w-full rounded-md border px-3 font-mono text-sm transition-all focus:ring-1 focus:outline-none"
              />
            </div>
            <button
              type="submit"
              disabled={isLoading}
              className="bg-primary text-primary-foreground hover:bg-primary-hover mt-2 flex h-10 w-full cursor-pointer items-center justify-center rounded-md text-sm font-medium shadow-sm transition-all active:scale-[0.99] disabled:pointer-events-none disabled:opacity-50"
            >
              {isLoading ? (
                <span className="border-primary-foreground inline-block size-4 animate-spin rounded-full border-2 border-t-transparent" />
              ) : (
                "Crear empresa y continuar"
              )}
            </button>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  )
}
