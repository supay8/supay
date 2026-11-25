import { SandboxPage } from "./sandbox-page"
import { useMemo, useState } from "react"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { useMutation, useQuery } from "@tanstack/react-query"
import { useNavigate } from "react-router-dom"
import { Check, FileKey2, LoaderCircle } from "lucide-react"
import { toast } from "sonner"

import { ApiError } from "../host"
import { NIT_ERROR, isValidNit } from "../lib/validation"
import type { Company, SectorInfo } from "../lib/types"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "../components/ui/tooltip"
import { Badge } from "../components/ui/badge"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import { Spinner } from "../components/ui/spinner"
import { cn } from "../lib/utils"

const STEPS = [
  { short: "Empresa", title: "Datos de la empresa" },
  { short: "Punto de venta", title: "Sucursal y punto de venta" },
  { short: "Actividad", title: "Actividad económica" },
  { short: "Conexión", title: "Certificado y conexión SIAT" },
] as const

const CHECKLIST = [
  { label: "Registro de tu empresa en Supay", hint: null },
  { label: "Código de inicio de vigencia", hint: "CUIS" },
  { label: "Catálogos oficiales sincronizados", hint: null },
  { label: "Código de facturación diaria", hint: "CUFD" },
] as const

function TechHint({ term }: { term: string }) {
  const explanations: Record<string, string> = {
    CUIS: "Código Único de Inicio de Vigencia que entrega el SIAT a cada punto de venta. Se renueva periódicamente.",
    CUFD: "Código Único de Facturación Diaria que autoriza la emisión durante su período de vigencia.",
  }
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <span className="underline decoration-dotted underline-offset-2" />
        }
      >
        ({term})
      </TooltipTrigger>
      <TooltipContent className="max-w-64">{explanations[term]}</TooltipContent>
    </Tooltip>
  )
}

function Stepper({
  step,
  onStepClick,
  completed,
}: {
  step: number
  completed: number[]
  onStepClick: (index: number) => void
}) {
  return (
    <ol
      aria-label="Progreso de configuración"
      className="grid grid-cols-2 gap-2 sm:grid-cols-4"
    >
      {STEPS.map((s, i) => {
        const done = completed.includes(i)
        const current = i === step
        return (
          <li key={s.short} className="flex items-center gap-2">
            <button
              type="button"
              disabled={i > step && !done}
              aria-current={current ? "step" : undefined}
              aria-label={`Paso ${i + 1} de ${STEPS.length}: ${s.title}${done ? " (completado)" : ""}`}
              onClick={() => onStepClick(i)}
              className={cn(
                "flex min-h-11 w-full items-center gap-2 rounded-lg border px-3 py-2 text-xs font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring",
                current && "border-foreground/30 bg-surface",
                i < step && "cursor-pointer"
              )}
            >
              <span
                className={cn(
                  "flex size-5 shrink-0 items-center justify-center rounded-full text-[10px]",
                  done && !current && "bg-muted text-foreground",
                  current && "bg-primary text-primary-foreground",
                  !done && !current && "border text-muted-foreground"
                )}
              >
                {done ? <Check className="size-3" /> : i + 1}
              </span>
              <span
                className={cn(!current && !done && "text-muted-foreground")}
              >
                {s.short}
              </span>
            </button>
          </li>
        )
      })}
    </ol>
  )
}

export function SetupPage() {
 const { activeCompany: workspace } = useAuth()
 if (workspace?.company.sandbox) return <SandboxPage />
 return <RealSetupPage />
}

function RealSetupPage() {
  const host = useDashboardHost()
  const { activeCompany, createCompany } = useAuth()
  const navigate = useNavigate()
  const [step, setStep] = useState(0)
  const [completed, setCompleted] = useState<number[]>([])
  function markCompleted(index: number) {
    setCompleted((current) =>
      current.includes(index) ? current : [...current, index]
    )
  }

  const [businessName, setBusinessName] = useState(
    activeCompany?.company.business_name ?? ""
  )
  const [nit, setNit] = useState(activeCompany?.company.nit ?? "")
  const [municipio, setMunicipio] = useState(
    activeCompany?.company.municipio ?? ""
  )
  const [direccion, setDireccion] = useState(
    activeCompany?.company.direccion ?? ""
  )
  const [telefono, setTelefono] = useState(
    activeCompany?.company.telefono ?? ""
  )

  const [branchName, setBranchName] = useState("Casa Matriz")
  const [posDescription, setPosDescription] = useState("Caja 1")
  const [companyId, setCompanyId] = useState<string | null>(
    activeCompany?.company.id ?? null
  )
  const [posId, setPosId] = useState<string | null>(null)
  const [branchId, setBranchId] = useState<string | null>(null)

  const [sectorCodigo, setSectorCodigo] = useState<number | null>(null)
  const [certFile, setCertFile] = useState<File | null>(null)
  const [certPassword, setCertPassword] = useState("")
  const [connectPhase, setConnectPhase] = useState<
    "idle" | "connecting" | "success" | "error"
  >("idle")

  const sectoresQuery = useQuery({
    queryKey: ["sectores", companyId],
    queryFn: () => host.listSectores(companyId ?? undefined),
    staleTime: 5 * 60_000,
  })

  const sectores = useMemo(
    () => (sectoresQuery.data ?? []).filter((s) => s.habilitado),
    [sectoresQuery]
  )
  const selectedSector: SectorInfo | undefined = sectores.find(
    (s) => s.codigo === sectorCodigo
  )

  const companyMutation = useMutation({
    mutationFn: async (): Promise<Company> => {
      // Con CompanyGate siempre hay empresa activa: se actualiza ese registro.
      // Sin activa (deep-link), se crea vía sesión JWT.
      if (companyId) {
        return host.updateCompany(companyId, {
          business_name: businessName.trim(),
          nit: nit.trim(),
          municipio: municipio.trim() || undefined,
          direccion: direccion.trim() || undefined,
          telefono: telefono.trim() || undefined,
        })
      }
      const created = await createCompany({
        nit: nit.trim(),
        business_name: businessName.trim(),
        municipio: municipio.trim() || undefined,
        direccion: direccion.trim() || undefined,
        telefono: telefono.trim() || undefined,
      })
      return created.company
    },
    onSuccess: (company) => {
      setCompanyId(company.id)
      markCompleted(0)
      setStep(1)
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo guardar la empresa"
      ),
  })

  const existingCertQuery = useQuery({
    queryKey: ["certificate-active", companyId],
    queryFn: () => host.getActiveCertificate(companyId!),
    enabled: companyId !== null,
    retry: false,
    staleTime: 60_000,
  })
  const hasActiveCert = existingCertQuery.data != null

  const persistSectorMutation = useMutation({
    mutationFn: async (codigo: number) => {
      if (!companyId) throw new Error("Falta la empresa")
      return host.updateCompany(companyId, { codigo_actividad: String(codigo) })
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo guardar la actividad"
      ),
  })

  const locationMutation = useMutation({
    mutationFn: async () => {
      const branchPayload = {
        company_id: companyId!,
        name: branchName.trim(),
        address: direccion.trim() || branchName.trim(),
        active: true,
      }
      const branch = branchId
        ? await host.updateBranch(branchId, branchPayload)
        : await host.createBranch(branchPayload)
      // Keep the created branch if creating the point of sale fails and is retried.
      setBranchId(branch.id)
      const posPayload = {
        branch_id: branch.id,
        name: posDescription.trim(),
        description: posDescription.trim(),
        is_active: true,
      }
      const pos = posId
        ? await host.updatePointOfSale(posId, posPayload)
        : await host.createPointOfSale(posPayload)
      return pos
    },
    onSuccess: (pos) => {
      setPosId(pos.id)
      markCompleted(1)
      setStep(2)
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError
          ? error.message
          : "No se pudo crear el punto de venta"
      ),
  })

  const connectMutation = useMutation({
    mutationFn: async () => {
      if (!companyId) throw new Error("Falta la empresa: volvé al paso 1")
      if (!posId) throw new Error("Falta el punto de venta: volvé al paso 2")
      if (certFile) {
        await host.uploadCertificate(companyId, {
          file: certFile,
          password: certPassword,
        })
      }
      return host.setupPointOfSale(posId)
    },
    onSuccess: () => {
      markCompleted(3)
      setConnectPhase("success")
    },
    onError: (error) => {
      setConnectPhase("error")
      toast.error(
        error instanceof ApiError ? error.message : "La conexión falló"
      )
    },
  })

  const nitValid = isValidNit(nit)
  const nitError = nit.trim() !== "" && !nitValid ? NIT_ERROR : null
  const step1Valid = businessName.trim() !== "" && nitValid
  const step2Valid =
    companyId !== null &&
    branchName.trim() !== "" &&
    posDescription.trim() !== ""
  const step3Valid = sectorCodigo !== null
  const certFileError = (() => {
    if (!certFile) return hasActiveCert ? null : "Seleccioná el .p12"
    const lower = certFile.name.toLowerCase()
    if (!lower.endsWith(".p12") && !lower.endsWith(".pfx"))
      return "El archivo debe ser .p12 o .pfx"
    if (certFile.size > 5 << 20) return "El archivo excede 5MB"
    if (certFile.size === 0) return "El archivo está vacío"
    return null
  })()
  const step4Valid =
    (certFile !== null &&
      certPassword.trim() !== "" &&
      certFileError === null) ||
    (hasActiveCert && certFile === null)
  const certName = certFile?.name ?? ""

  function handleConnect() {
    setConnectPhase("connecting")
    connectMutation.mutate()
  }

  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-8 pb-16">
      <PageHeader
        title="Configura tu empresa"
        description="Sigue estos pasos para preparar la integración de tu sistema con el SIAT."
      />
      <div className="flex flex-col gap-4">
        <div className="flex items-center justify-between gap-3 text-xs text-muted-foreground">
          <span>
            Paso {step + 1} de {STEPS.length}
          </span>
          <span>
            {completed.length} de {STEPS.length} pasos guardados
          </span>
        </div>
        <div
          role="progressbar"
          aria-label="Pasos guardados"
          aria-valuemin={0}
          aria-valuemax={STEPS.length}
          aria-valuenow={completed.length}
          className="h-1 overflow-hidden rounded-full bg-muted"
        >
          <div
            className="h-full bg-foreground transition-[width] duration-150"
            style={{ width: `${(completed.length / STEPS.length) * 100}%` }}
          />
        </div>
        <Stepper step={step} completed={completed} onStepClick={setStep} />
        <h2 className="pt-2 text-base font-semibold">{STEPS[step].title}</h2>
      </div>

      {step === 0 && (
        <section className="flex flex-col gap-4 rounded-xl border bg-card p-5 sm:p-6">
          {companyId !== null && (
            <p className="rounded-md border border-primary/20 bg-primary/5 p-3 text-xs">
              Esta empresa ya existe: acá solo revisás sus datos antes de seguir
              con sucursal y punto de venta.
            </p>
          )}
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="setup-business">Razón social *</Label>
            <Input
              id="setup-business"
              data-field="business_name"
              value={businessName}
              onChange={(e) => setBusinessName(e.target.value)}
              placeholder="Comercial Andina SRL"
              autoFocus
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="setup-nit">NIT *</Label>
              <Input
                id="setup-nit"
                data-field="nit"
                value={nit}
                aria-invalid={nitError !== null}
                onChange={(e) => setNit(e.target.value)}
                placeholder="1020304015"
              />
              {nitError && (
                <p role="alert" className="text-xs text-destructive">
                  {nitError}
                </p>
              )}
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="setup-municipio">Municipio</Label>
              <Input
                id="setup-municipio"
                value={municipio}
                onChange={(e) => setMunicipio(e.target.value)}
                placeholder="La Paz"
              />
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="setup-direccion">Dirección</Label>
              <Input
                id="setup-direccion"
                value={direccion}
                onChange={(e) => setDireccion(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="setup-telefono">Teléfono</Label>
              <Input
                id="setup-telefono"
                value={telefono}
                onChange={(e) => setTelefono(e.target.value)}
              />
            </div>
          </div>
          <div className="flex justify-end pt-1">
            <Button
              disabled={!step1Valid || companyMutation.isPending}
              onClick={() => companyMutation.mutate()}
            >
              {companyMutation.isPending && (
                <Spinner data-icon="inline-start" />
              )}
              Continuar
            </Button>
          </div>
        </section>
      )}

      {step === 1 && (
        <section className="flex flex-col gap-4 rounded-xl border bg-card p-5 sm:p-6">
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="setup-branch">Sucursal *</Label>
              <Input
                id="setup-branch"
                value={branchName}
                onChange={(e) => setBranchName(e.target.value)}
              />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="setup-pos">Punto de venta *</Label>
              <Input
                id="setup-pos"
                value={posDescription}
                onChange={(e) => setPosDescription(e.target.value)}
                placeholder="Caja 1"
              />
            </div>
          </div>
          <p className="text-xs text-muted-foreground">
            Una sucursal es la ubicación de tu negocio; un punto de venta es la
            caja o sistema que emite desde ella. Sus códigos se asignan
            automáticamente.
          </p>
          <div className="flex items-center justify-between pt-1">
            <Button variant="ghost" size="sm" onClick={() => setStep(0)}>
              Atrás
            </Button>
            <Button
              disabled={!step2Valid || locationMutation.isPending}
              onClick={() => locationMutation.mutate()}
            >
              {locationMutation.isPending && (
                <Spinner data-icon="inline-start" />
              )}
              Continuar
            </Button>
          </div>
        </section>
      )}

      {step === 2 && (
        <section className="flex flex-col gap-4 rounded-xl border bg-card p-5 sm:p-6">
          <p className="text-xs text-muted-foreground">
            Elegí el rubro que corresponde a tu actividad. Define qué campos te
            pedirá el sistema al facturar.
          </p>
          {sectoresQuery.isPending && (
            <div className="flex items-center gap-2 py-8 text-sm text-muted-foreground">
              <Spinner className="size-4" />
              Cargando actividades del SIAT…
            </div>
          )}
          {sectoresQuery.isError && (
            <QueryErrorState
              error={sectoresQuery.error}
              onRetry={() => sectoresQuery.refetch()}
            />
          )}
          {!sectoresQuery.isPending &&
            !sectoresQuery.isError &&
            sectores.length === 0 && (
              <div className="rounded-md border border-dashed p-6 text-center">
                <p className="text-sm font-medium">
                  Sin actividades habilitadas
                </p>
                <p className="mt-1 text-xs text-muted-foreground">
                  Sincronizá catálogos en Conexión SIAT y volvé a este paso.
                </p>
                <Button
                  variant="outline"
                  size="sm"
                  className="mt-3"
                  onClick={() => navigate("/company/siat")}
                >
                  Ir a Conexión SIAT
                </Button>
              </div>
            )}
          <div className="grid max-h-80 gap-2 overflow-y-auto pr-1 sm:grid-cols-2">
            {sectores.map((sector) => {
              const selected = sectorCodigo === sector.codigo
              return (
                <button
                  key={sector.codigo}
                  type="button"
                  onClick={() => setSectorCodigo(sector.codigo)}
                  className={cn(
                    "rounded-md border p-3 text-left text-sm transition-colors",
                    selected
                      ? "border-ring ring-1 ring-ring"
                      : "hover:bg-muted/50"
                  )}
                >
                  <span className="font-medium">{sector.label}{sector.experimental ? " · Experimental" : ""}</span>
                  {sector.campos && sector.campos.length > 0 && (
                    <span className="mt-1 block text-xs text-muted-foreground">
                      Te pedirá:{" "}
                      {sector.campos
                        .filter((c) => c.requerido)
                        .map((c) => c.label)
                        .join(", ") || "nada extra"}
                    </span>
                  )}
                </button>
              )
            })}
          </div>
          <div className="flex items-center justify-between pt-1">
            <Button variant="ghost" size="sm" onClick={() => setStep(1)}>
              Atrás
            </Button>
            <Button
              disabled={!step3Valid || persistSectorMutation.isPending}
              onClick={async () => {
                if (sectorCodigo !== null) {
                  try {
                    await persistSectorMutation.mutateAsync(sectorCodigo)
                  } catch {
                    return
                  }
                }
                markCompleted(2)
                setStep(3)
              }}
            >
              Continuar
            </Button>
          </div>
        </section>
      )}

      {step === 3 && (
        <section className="flex flex-col gap-4 rounded-xl border bg-card p-5 sm:p-6">
          <label
            className={cn(
              "flex cursor-pointer flex-col items-center gap-2 rounded-lg border border-dashed p-8 text-center transition-colors focus-within:ring-2 focus-within:ring-ring hover:bg-muted/50",
              certName && "border-solid"
            )}
          >
            <FileKey2 className="size-6 text-muted-foreground" />
            <input
              type="file"
              accept=".p12,.pfx"
              className="sr-only"
              aria-label="Seleccionar certificado digital"
              onChange={(e) => setCertFile(e.target.files?.[0] ?? null)}
            />
            {certName ? (
              <span className="font-mono text-xs">{certName}</span>
            ) : (
              <>
                <span className="text-sm font-medium">
                  Cargá tu certificado digital (.p12 / .pfx)
                </span>
                <span className="text-xs text-muted-foreground">
                  Selecciona el archivo de firma digital de tu empresa. Máximo 5
                  MB.
                </span>
              </>
            )}
          </label>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="setup-cert-pass">Contraseña del .p12 *</Label>
            <Input
              id="setup-cert-pass"
              type="password"
              value={certPassword}
              onChange={(e) => setCertPassword(e.target.value)}
              autoComplete="off"
              placeholder="Contraseña del certificado"
            />
          </div>
          {certFile && certFileError && (
            <p role="alert" className="text-xs text-destructive">
              {certFileError}
            </p>
          )}
          {hasActiveCert && !certFile && (
            <p className="border-success/20 bg-success/5 text-success rounded-md border p-3 text-xs">
              Ya tenés un certificado activo. Podés conectar directamente o
              subir uno nuevo para reemplazarlo.
            </p>
          )}
          <p className="text-xs text-muted-foreground">
            Usaremos el certificado para firmar las facturas de tu empresa.
            Puedes gestionarlo después en Empresa → Certificado digital.
          </p>

          <ul className="flex flex-col gap-2 border-t pt-4 text-sm">
            <li className="flex justify-between gap-2">
              <span className="text-muted-foreground">Empresa</span>
              <span className="font-medium">{businessName}</span>
            </li>
            <li className="flex justify-between gap-2">
              <span className="text-muted-foreground">Punto de venta</span>
              <span className="font-medium">{posDescription}</span>
            </li>
            <li className="flex justify-between gap-2">
              <span className="text-muted-foreground">Actividad</span>
              <span className="font-medium">
                {selectedSector?.label ?? "—"}
              </span>
            </li>
          </ul>

          {(connectPhase === "connecting" ||
            connectPhase === "success" ||
            connectPhase === "error") && (
            <ul className="flex flex-col gap-2 rounded-lg bg-surface p-4 text-sm">
              {CHECKLIST.map((item) => {
                return (
                  <li key={item.label} className="flex items-center gap-2">
                    {connectPhase === "success" ? (
                      <Check className="text-success size-4" />
                    ) : connectPhase === "connecting" ? (
                      <LoaderCircle className="size-4 animate-spin text-muted-foreground" />
                    ) : connectPhase === "error" ? (
                      <span className="size-1.5 rounded-full bg-destructive" />
                    ) : (
                      <span className="size-1.5 rounded-full bg-border" />
                    )}
                    <span
                      className={cn(
                        connectPhase !== "success" && "text-muted-foreground"
                      )}
                    >
                      {item.label} {item.hint && <TechHint term={item.hint} />}
                    </span>
                  </li>
                )
              })}
            </ul>
          )}

          {connectPhase === "error" && (
            <p role="alert" className="text-xs text-destructive">
              {connectMutation.error instanceof Error
                ? connectMutation.error.message
                : "No se pudo completar la conexión. Revisa tus datos y vuelve a intentarlo."}
            </p>
          )}

          <div className="flex items-center justify-between pt-1">
            <Button
              variant="ghost"
              size="sm"
              disabled={connectPhase === "connecting"}
              onClick={() => setStep(2)}
            >
              Atrás
            </Button>
            {connectPhase === "success" ? (
              <div className="flex flex-wrap items-center gap-2">
                <Badge className="bg-success h-7 gap-1.5 px-3 text-xs text-white">
                  <Check className="size-3.5" />
                  Lista para facturar
                </Badge>
                <Button size="sm" onClick={() => navigate("/company/api-keys")}>
                  Configurar integración
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => navigate("/dashboard")}
                >
                  Ir al resumen
                </Button>
              </div>
            ) : (
              <Button
                disabled={!step4Valid || connectMutation.isPending}
                onClick={handleConnect}
              >
                {connectMutation.isPending && (
                  <Spinner data-icon="inline-start" />
                )}
                Conectar con SIAT
              </Button>
            )}
          </div>
        </section>
      )}

      {step === 0 && companyId !== null && (
        <p className="text-center text-xs text-muted-foreground">
          Empresa guardada. Los cambios se actualizan sobre el mismo registro.
        </p>
      )}
    </div>
  )
}
