import { useEffect, useState } from "react"
import { useNavigate } from "react-router-dom"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { Building2 } from "lucide-react"

import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { ApiError } from "../host"
import type { Company } from "../lib/types"

import { PageHeader } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"

export function CompanyPage() {
  const host = useDashboardHost()
  const navigate = useNavigate()
  const { activeCompany, refreshCompanies } = useAuth()
  const queryClient = useQueryClient()

  const [businessName, setBusinessName] = useState("")
  const [nit, setNit] = useState("")
  const [municipio, setMunicipio] = useState("")
  const [direccion, setDireccion] = useState("")
  const [telefono, setTelefono] = useState("")
  const [snapshot, setSnapshot] = useState<Company | null>(null)

  const company = activeCompany?.company ?? null

  useEffect(() => {
    if (company && snapshot?.id !== company.id) {
      setSnapshot(company)
      setBusinessName(company.business_name)
      setNit(company.nit)
      setMunicipio(company.municipio ?? "")
      setDireccion(company.direccion ?? "")
      setTelefono(company.telefono ?? "")
    }
  }, [company, snapshot])

  const saveMutation = useMutation({
    mutationFn: () =>
      host.updateCompany(company!.id, {
        business_name: businessName.trim(),
        nit: nit.trim(),
        municipio: municipio.trim(),
        direccion: direccion.trim(),
        telefono: telefono.trim(),
      }),
    onSuccess: async () => {
      await refreshCompanies()
      queryClient.invalidateQueries({ queryKey: ["company"] })
      toast.success("Datos de la empresa actualizados")
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError ? error.message : "No se pudo guardar"
      ),
  })

  const dirty =
    company !== null &&
    (businessName !== company.business_name ||
      nit !== company.nit ||
      municipio !== (company.municipio ?? "") ||
      direccion !== (company.direccion ?? "") ||
      telefono !== (company.telefono ?? ""))

  if (!company) {
    return (
      <div className="animate-in fade-in-50 mx-auto flex max-w-2xl flex-col gap-6">
        <PageHeader
          title="Configuración de Empresa"
          description="Gestiona los datos y credenciales de tu negocio."
        />
        <div className="flex flex-col items-center justify-center rounded-xl border border-dashed bg-muted/30 p-12 text-center">
          <Building2 className="mb-4 h-10 w-10 text-muted-foreground/50" />
          <h3 className="mb-2 text-lg font-semibold">Sin empresa activa</h3>
          <p className="mb-6 max-w-sm text-sm text-muted-foreground">
            No tienes ninguna empresa seleccionada. Elige una en el menú de
            empresas o crea la primera para comenzar.
          </p>
          <Button onClick={() => navigate("/companies")}>Ir a Empresas</Button>
        </div>
      </div>
    )
  }

  return (
    <div className="flex max-w-3xl flex-col gap-6 pb-10">
      <PageHeader
        title="Datos generales"
        description="Identidad fiscal y datos de contacto de tu empresa."
      />

      <section className="rounded-xl border bg-card p-5 sm:p-6">
        <div className="flex flex-col gap-6">
          <div>
            <h3 className="text-lg font-medium">Identidad Fiscal</h3>
            <p className="text-sm text-muted-foreground">
              Información principal de la empresa registrada ante el SIAT.
            </p>
          </div>
          <div className="h-px bg-border/60" />

          <div className="grid gap-5">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="co-name">Razón social</Label>
              <Input
                id="co-name"
                value={businessName}
                onChange={(e) => setBusinessName(e.target.value)}
              />
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="co-nit">{company.sandbox ? "Identidad numérica de prueba" : "NIT"}</Label>
                <Input
                  id="co-nit"
                  value={nit}
                  onChange={(e) => setNit(e.target.value)}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="co-municipio">Municipio</Label>
                <Input
                  id="co-municipio"
                  value={municipio}
                  onChange={(e) => setMunicipio(e.target.value)}
                />
              </div>
            </div>
            <div className="grid gap-5 sm:grid-cols-2">
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="co-direccion">Dirección</Label>
                <Input
                  id="co-direccion"
                  value={direccion}
                  onChange={(e) => setDireccion(e.target.value)}
                />
              </div>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="co-telefono">Teléfono</Label>
                <Input
                  id="co-telefono"
                  value={telefono}
                  onChange={(e) => setTelefono(e.target.value)}
                />
              </div>
            </div>
          </div>

          <div className="mt-4 flex items-center justify-end border-t border-border/60 pt-6">
            <Button
              disabled={!dirty || saveMutation.isPending}
              onClick={() => saveMutation.mutate()}
            >
              Guardar cambios
            </Button>
          </div>
        </div>
      </section>
    </div>
  )
}
