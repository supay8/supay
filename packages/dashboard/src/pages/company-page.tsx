import { useEffect, useState } from "react"
import { useNavigate } from "react-router-dom"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { Building2, Settings2, ShieldCheck, TerminalSquare } from "lucide-react"

import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { ApiError } from "../host"
import type { Company } from "../lib/types"

import { CompanySettings } from "../components/company-settings"
import { PageHeader } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import { cn } from "../lib/utils" // Asumiendo que tienes esta utilidad típica de shadcn

type Tab = "identity" | "siat" | "developer"

export function CompanyPage() {
  const host = useDashboardHost()
  const navigate = useNavigate()
  const { activeCompany, refreshCompanies } = useAuth()
  const queryClient = useQueryClient()
  
  // Estado para controlar la pestaña activa del sidebar
  const [activeTab, setActiveTab] = useState<Tab>("identity")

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
      <div className="mx-auto flex max-w-2xl flex-col gap-6 animate-in fade-in-50">
        <PageHeader title="Configuración de Empresa" description="Gestiona los datos y credenciales de tu negocio." />
        <div className="flex flex-col items-center justify-center rounded-xl border border-dashed bg-muted/30 p-12 text-center">
          <Building2 className="mb-4 h-10 w-10 text-muted-foreground/50" />
          <h3 className="mb-2 text-lg font-semibold">Sin empresa activa</h3>
          <p className="mb-6 max-w-sm text-sm text-muted-foreground">
            No tienes ninguna empresa seleccionada. Elige una en el menú de empresas o crea la primera para comenzar.
          </p>
          <Button onClick={() => navigate("/companies")}>Ir a Empresas</Button>
        </div>
      </div>
    )
  }

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-8 pb-10">
      <PageHeader
        title="Configuración"
        description={`${company.business_name} · NIT ${company.nit} · ${company.ambiente}`}
      />

      <div className="flex flex-col space-y-8 lg:flex-row lg:space-x-12 lg:space-y-0">
        {/* Sidebar de Navegación Interna */}
        <aside className="lg:w-1/4">
          <nav className="flex space-x-2 overflow-x-auto pb-2 lg:flex-col lg:space-x-0 lg:space-y-1 lg:pb-0 scrollbar-none">
            <SidebarItem 
              active={activeTab === "identity"} 
              onClick={() => setActiveTab("identity")}
              icon={Building2}
              label="Identidad y Datos" 
            />
            <SidebarItem 
              active={activeTab === "siat"} 
              onClick={() => setActiveTab("siat")}
              icon={Settings2}
              label="Parámetros SIAT" 
            />
            <SidebarItem 
              active={activeTab === "developer"} 
              onClick={() => setActiveTab("developer")}
              icon={TerminalSquare}
              label="Desarrollo e Integración" 
            />
          </nav>
        </aside>

        {/* Área de Contenido */}
        <div className="flex-1 lg:max-w-2xl">
          {activeTab === "identity" && (
            <div className="flex flex-col gap-6 animate-in slide-in-from-left-2 fade-in duration-300">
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
                    <Label htmlFor="co-nit">NIT</Label>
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
          )}

          {activeTab === "siat" && (
            <div className="flex flex-col gap-6 animate-in slide-in-from-left-2 fade-in duration-300">
              <div>
                <h3 className="text-lg font-medium">Parámetros SIAT</h3>
                <p className="text-sm text-muted-foreground">
                  Configuración de sucursales, puntos de venta y conexión con Impuestos Nacionales.
                </p>
              </div>
              <div className="h-px bg-border/60" />
                <CompanySettings key={`${company.id}-${company.updated_at}`} company={company} />
            </div>
          )}

          {activeTab === "developer" && (
            <div className="flex flex-col gap-6 animate-in slide-in-from-left-2 fade-in duration-300">
              <div>
                <h3 className="text-lg font-medium">Desarrollo e Integración</h3>
                <p className="text-sm text-muted-foreground">
                  Credenciales, llaves de API y certificados digitales para tu ERP o sistema de ventas.
                </p>
              </div>
              <div className="h-px bg-border/60" />
              
              <div className="grid gap-4">
                {/* Tarjeta de API Keys */}
                <div className="flex flex-col justify-between rounded-xl border bg-card p-6 shadow-sm sm:flex-row sm:items-center">
                  <div className="mb-4 sm:mb-0">
                    <div className="flex items-center gap-2 font-medium">
                      <TerminalSquare className="h-4 w-4 text-primary" />
                      API Keys
                    </div>
                    <p className="mt-1 text-sm text-muted-foreground">
                      Crea y revoca claves de acceso para tus integraciones.
                    </p>
                  </div>
                  <Button variant="outline" onClick={() => navigate("/company/api-keys")}>
                    Gestionar keys
                  </Button>
                </div>

                {/* Tarjeta de Certificado */}
                <div className="flex flex-col justify-between rounded-xl border bg-card p-6 shadow-sm sm:flex-row sm:items-center">
                  <div className="mb-4 sm:mb-0">
                    <div className="flex items-center gap-2 font-medium">
                      <ShieldCheck className="h-4 w-4 text-primary" />
                      Certificado Digital
                    </div>
                    <p className="mt-1 text-sm text-muted-foreground">
                      Firma .p12 para autorización de facturas (Un activo por NIT).
                    </p>
                  </div>
                  <Button variant="outline" onClick={() => navigate("/company/certificates")}>
                    Ver certificado
                  </Button>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

// Componente auxiliar para el Sidebar
function SidebarItem({ 
  active, 
  onClick, 
  icon: Icon, 
  label 
}: { 
  active: boolean
  onClick: () => void
  icon: React.ElementType
  label: string 
}) {
  return (
    <button
      onClick={onClick}
      className={cn(
        "flex shrink-0 items-center gap-3 rounded-md px-3 py-2 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        active
          ? "bg-primary/10 text-primary"
          : "text-muted-foreground hover:bg-muted hover:text-foreground"
      )}
    >
      <Icon className="h-4 w-4" />
      {label}
    </button>
  )
}