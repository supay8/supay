import { useState } from "react"
import { useMutation, useQuery } from "@tanstack/react-query"
import { useNavigate } from "react-router-dom"
import { Check, FileKey2, LoaderCircle } from "lucide-react"
import { toast } from "sonner"

import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { ApiError } from "../host"
import { NIT_ERROR, isValidNit } from "../lib/validation"
import type { Company } from "../lib/types"
import { Tooltip, TooltipContent, TooltipTrigger } from "./ui/tooltip"
import { Badge } from "./ui/badge"
import { PageHeader, QueryErrorState } from "./shared/page-parts"
import { Button } from "./ui/button"
import { Input } from "./ui/input"
import { Label } from "./ui/label"
import { Spinner } from "./ui/spinner"
import { cn } from "../lib/utils"

const STEPS = [
  { short: "Empresa", title: "Datos de la empresa" },
  { short: "Credenciales", title: "Credenciales del SIAT" },
  { short: "Punto de venta", title: "Sucursal y punto de venta" },
  { short: "Conexión", title: "Conectar con el SIAT" },
] as const

const CHECKLIST = [
  { label: "Credenciales y certificado guardados", hint: null },
  { label: "Código de inicio de vigencia", hint: "CUIS" },
  { label: "Catálogos oficiales sincronizados", hint: null },
  { label: "Código de facturación diaria", hint: "CUFD" },
] as const

const MODALIDADES = [
  {
    value: 1,
    label: "Electrónica en línea",
    hint: "Las facturas se firman con tu certificado digital.",
  },
  {
    value: 2,
    label: "Computarizada en línea",
    hint: "Sin firma digital. No requiere certificado.",
  },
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

function errorMessage(error: unknown, fallback: string) {
  return error instanceof ApiError || error instanceof Error
    ? error.message || fallback
    : fallback
}

/**
 * Alta y configuración fiscal de una empresa en un solo flujo: datos,
 * credenciales (token delegado + certificado), punto de venta y conexión con
 * el SIAT (CUIS, catálogos, CUFD). Con `startNew` crea una empresa nueva; sin
 * él retoma la configuración de la empresa activa.
 */
export function CompanyOnboarding({ startNew = false }: { startNew?: boolean }) {
  const host = useDashboardHost()
  const { activeCompany, createCompany, refreshCompanies } = useAuth()
  const navigate = useNavigate()
  const initial: Company | null = startNew ? null : (activeCompany?.company ?? null)

  const [step, setStep] = useState(0)
  const [completed, setCompleted] = useState<number[]>([])
  function markCompleted(index: number) {
    setCompleted((current) =>
      current.includes(index) ? current : [...current, index]
    )
  }

  const [companyId, setCompanyId] = useState<string | null>(initial?.id ?? null)
  const [businessName, setBusinessName] = useState(initial?.business_name ?? "")
  const [nit, setNit] = useState(initial?.nit ?? "")
  const [municipio, setMunicipio] = useState(initial?.municipio ?? "")
  const [direccion, setDireccion] = useState(initial?.direccion ?? "")
  const [telefono, setTelefono] = useState(initial?.telefono ?? "")
  const [modalidad, setModalidad] = useState<number>(initial?.modalidad || 1)

  const [token, setToken] = useState("")
  const [tokenSaved, setTokenSaved] = useState(false)
  const [certFile, setCertFile] = useState<File | null>(null)
  const [certPassword, setCertPassword] = useState("")

  const [branchName, setBranchName] = useState("Casa Matriz")
  const [posDescription, setPosDescription] = useState("Caja 1")
  const [branchId, setBranchId] = useState<string | null>(null)
  const [posId, setPosId] = useState<string | null>(null)

  const [connectPhase, setConnectPhase] = useState<
    "idle" | "connecting" | "success" | "error"
  >("idle")
  const [actividad, setActividad] = useState<string | null>(null)

  const electronica = modalidad === 1

  // Al retomar una empresa, se reutiliza su primer punto de venta.
  const existingPos = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId!),
    enabled: companyId !== null && !startNew,
    staleTime: 60_000,
  })
  const firstPos = existingPos.data?.items?.[0]
  const effectivePosId = posId ?? firstPos?.id ?? null
  const effectiveBranchId = branchId ?? firstPos?.branch_id ?? null

  const existingCertQuery = useQuery({
    queryKey: ["certificate-active", companyId],
    queryFn: () => host.getActiveCertificate(companyId!),
    enabled: companyId !== null,
    retry: false,
    staleTime: 60_000,
  })
  const hasActiveCert = existingCertQuery.data != null

  const activities = useQuery({
    queryKey: ["economic-activities", companyId],
    queryFn: () => host.listEconomicActivities!(companyId!),
    enabled:
      connectPhase === "success" &&
      companyId !== null &&
      Boolean(host.listEconomicActivities),
  })
  const principal =
    activities.data?.find((a) => a.tipo_actividad?.toUpperCase() === "P")
      ?.codigo_caeb ?? activities.data?.[0]?.codigo_caeb
  const selectedActividad =
    actividad ?? activeCompany?.company.codigo_actividad ?? principal ?? null

  const companyMutation = useMutation({
    mutationFn: async (): Promise<Company> => {
      const data = {
        business_name: businessName.trim(),
        nit: nit.trim(),
        municipio: municipio.trim() || undefined,
        direccion: direccion.trim() || undefined,
        telefono: telefono.trim() || undefined,
      }
      if (companyId) {
        return host.updateCompany(companyId, { ...data, modalidad })
      }
      const created = await createCompany(data)
      return host.updateCompany(created.company.id, { modalidad })
    },
    onSuccess: (company) => {
      setCompanyId(company.id)
      markCompleted(0)
      setStep(1)
    },
    onError: (error) =>
      toast.error(errorMessage(error, "No se pudo guardar la empresa")),
  })

  const credentialsMutation = useMutation({
    mutationFn: async () => {
      if (!companyId) throw new Error("Falta la empresa: volvé al paso 1")
      if (token.trim()) {
        await host.updateCompany(companyId, { token_delegado: token.trim() })
        setTokenSaved(true)
        setToken("")
      }
      if (electronica && certFile) {
        await host.uploadCertificate(companyId, {
          file: certFile,
          password: certPassword,
        })
        setCertFile(null)
        setCertPassword("")
        await existingCertQuery.refetch()
      }
    },
    onSuccess: () => {
      markCompleted(1)
      setStep(2)
    },
    onError: (error) =>
      toast.error(errorMessage(error, "No se pudieron guardar las credenciales")),
  })

  const locationMutation = useMutation({
    mutationFn: async () => {
      const branchPayload = {
        company_id: companyId!,
        name: branchName.trim(),
        address: direccion.trim() || branchName.trim(),
        active: true,
      }
      const branch = effectiveBranchId
        ? await host.updateBranch(effectiveBranchId, branchPayload)
        : await host.createBranch(branchPayload)
      // Conserva la sucursal si falla el punto de venta y se reintenta.
      setBranchId(branch.id)
      const posPayload = {
        branch_id: branch.id,
        name: posDescription.trim(),
        description: posDescription.trim(),
        is_active: true,
      }
      return effectivePosId
        ? host.updatePointOfSale(effectivePosId, posPayload)
        : host.createPointOfSale(posPayload)
    },
    onSuccess: (pos) => {
      setPosId(pos.id)
      markCompleted(2)
      setStep(3)
    },
    onError: (error) =>
      toast.error(errorMessage(error, "No se pudo crear el punto de venta")),
  })

  const connectMutation = useMutation({
    mutationFn: async () => {
      if (!effectivePosId)
        throw new Error("Falta el punto de venta: volvé al paso 3")
      const result = await host.setupPointOfSale(effectivePosId)
      await refreshCompanies()
      return result
    },
    onSuccess: () => {
      markCompleted(3)
      setConnectPhase("success")
    },
    onError: () => setConnectPhase("error"),
  })

  const actividadMutation = useMutation({
    mutationFn: async (codigo: string) => {
      await host.updateCompany(companyId!, { codigo_actividad: codigo })
      await refreshCompanies()
    },
    onError: (error) =>
      toast.error(errorMessage(error, "No se pudo guardar la actividad")),
  })

  const nitValid = isValidNit(nit)
  const nitError = nit.trim() !== "" && !nitValid ? NIT_ERROR : null
  // El SIAT exige el municipio en la cabecera de cada factura.
  const step1Valid =
    businessName.trim() !== "" && nitValid && municipio.trim() !== ""
  const certFileError = (() => {
    if (!certFile) return null
    const lower = certFile.name.toLowerCase()
    if (!lower.endsWith(".p12") && !lower.endsWith(".pfx"))
      return "El archivo debe ser .p12 o .pfx"
    if (certFile.size > 5 << 20) return "El archivo excede 5MB"
    if (certFile.size === 0) return "El archivo está vacío"
    return null
  })()
  // Una empresa nueva necesita token; al retomar, vacío conserva el guardado.
  const tokenReady = token.trim() !== "" || tokenSaved || !startNew
  const certReady =
    !electronica ||
    (certFile !== null && certPassword.trim() !== "" && certFileError === null) ||
    (hasActiveCert && certFile === null)
  const step2Valid = companyId !== null && tokenReady && certReady
  const step3Valid =
    companyId !== null &&
    branchName.trim() !== "" &&
    posDescription.trim() !== ""

  function handleConnect() {
    setConnectPhase("connecting")
    connectMutation.mutate()
  }

  return (
    <div className="mx-auto flex max-w-2xl flex-col gap-8 pb-16">
      <PageHeader
        title={startNew ? "Nueva empresa" : "Configura tu empresa"}
        description="Completa estos pasos y tu empresa quedará conectada al SIAT, lista para facturar."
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
              <Label htmlFor="setup-municipio">Municipio *</Label>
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
          <div className="flex flex-col gap-1.5">
            <span className="text-sm font-medium">Modalidad de facturación *</span>
            <div className="grid gap-2 sm:grid-cols-2">
              {MODALIDADES.map((m) => (
                <button
                  key={m.value}
                  type="button"
                  aria-pressed={modalidad === m.value}
                  onClick={() => setModalidad(m.value)}
                  className={cn(
                    "rounded-md border p-3 text-left text-sm transition-colors",
                    modalidad === m.value
                      ? "border-ring ring-1 ring-ring"
                      : "hover:bg-muted/50"
                  )}
                >
                  <span className="font-medium">{m.label}</span>
                  <span className="mt-1 block text-xs text-muted-foreground">
                    {m.hint}
                  </span>
                </button>
              ))}
            </div>
            <p className="text-xs text-muted-foreground">
              Debe coincidir con la modalidad autorizada para tu sistema en el
              SIN. La empresa empieza en ambiente piloto.
            </p>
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
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="setup-token">
              Token delegado del SIAT {startNew && !tokenSaved ? "*" : ""}
            </Label>
            <Input
              id="setup-token"
              type="password"
              value={token}
              onChange={(e) => setToken(e.target.value)}
              autoComplete="off"
              placeholder={
                tokenSaved || !startNew
                  ? "Déjalo vacío para conservar el token guardado"
                  : "Pega el token generado en el portal del SIN"
              }
            />
            <p className="text-xs text-muted-foreground">
              Se genera en el portal del SIN para tu sistema y NIT. Se guarda
              cifrado y no vuelve a mostrarse.
            </p>
          </div>

          {electronica ? (
            <>
              <label
                className={cn(
                  "flex cursor-pointer flex-col items-center gap-2 rounded-lg border border-dashed p-8 text-center transition-colors focus-within:ring-2 focus-within:ring-ring hover:bg-muted/50",
                  certFile && "border-solid"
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
                {certFile ? (
                  <span className="font-mono text-xs">{certFile.name}</span>
                ) : (
                  <>
                    <span className="text-sm font-medium">
                      Cargá tu certificado digital (.p12 / .pfx)
                    </span>
                    <span className="text-xs text-muted-foreground">
                      Firma las facturas electrónicas de tu empresa. Máximo 5
                      MB.
                    </span>
                  </>
                )}
              </label>
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="setup-cert-pass">
                  Contraseña del certificado {certFile ? "*" : ""}
                </Label>
                <Input
                  id="setup-cert-pass"
                  type="password"
                  value={certPassword}
                  onChange={(e) => setCertPassword(e.target.value)}
                  autoComplete="off"
                  placeholder="Contraseña del .p12"
                />
              </div>
              {certFileError && (
                <p role="alert" className="text-xs text-destructive">
                  {certFileError}
                </p>
              )}
              {hasActiveCert && !certFile && (
                <p className="border-success/20 bg-success/5 text-success rounded-md border p-3 text-xs">
                  Ya tenés un certificado activo. Podés continuar o subir uno
                  nuevo para reemplazarlo.
                </p>
              )}
            </>
          ) : (
            <p className="rounded-md border p-3 text-xs text-muted-foreground">
              La modalidad computarizada no firma las facturas: no necesitás
              certificado digital.
            </p>
          )}

          <div className="flex items-center justify-between pt-1">
            <Button variant="ghost" size="sm" onClick={() => setStep(0)}>
              Atrás
            </Button>
            <Button
              disabled={!step2Valid || credentialsMutation.isPending}
              onClick={() => credentialsMutation.mutate()}
            >
              {credentialsMutation.isPending && (
                <Spinner data-icon="inline-start" />
              )}
              Continuar
            </Button>
          </div>
        </section>
      )}

      {step === 2 && (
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
            <Button variant="ghost" size="sm" onClick={() => setStep(1)}>
              Atrás
            </Button>
            <Button
              disabled={!step3Valid || locationMutation.isPending}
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

      {step === 3 && (
        <section className="flex flex-col gap-4 rounded-xl border bg-card p-5 sm:p-6">
          <ul className="flex flex-col gap-2 text-sm">
            <li className="flex justify-between gap-2">
              <span className="text-muted-foreground">Empresa</span>
              <span className="font-medium">{businessName}</span>
            </li>
            <li className="flex justify-between gap-2">
              <span className="text-muted-foreground">Modalidad</span>
              <span className="font-medium">
                {MODALIDADES.find((m) => m.value === modalidad)?.label}
              </span>
            </li>
            <li className="flex justify-between gap-2">
              <span className="text-muted-foreground">Punto de venta</span>
              <span className="font-medium">
                {branchName} · {posDescription}
              </span>
            </li>
          </ul>

          {connectPhase !== "idle" && (
            <ul className="flex flex-col gap-2 rounded-lg bg-surface p-4 text-sm">
              {CHECKLIST.map((item) => (
                <li key={item.label} className="flex items-center gap-2">
                  {connectPhase === "success" ? (
                    <Check className="text-success size-4" />
                  ) : connectPhase === "connecting" ? (
                    <LoaderCircle className="size-4 animate-spin text-muted-foreground" />
                  ) : (
                    <span className="size-1.5 rounded-full bg-destructive" />
                  )}
                  <span
                    className={cn(
                      connectPhase !== "success" && "text-muted-foreground"
                    )}
                  >
                    {item.label} {item.hint && <TechHint term={item.hint} />}
                  </span>
                </li>
              ))}
            </ul>
          )}

          {connectPhase === "error" && (
            <div className="flex flex-col gap-2">
              <p role="alert" className="text-xs text-destructive">
                {errorMessage(
                  connectMutation.error,
                  "No se pudo completar la conexión. Revisa tus datos y vuelve a intentarlo."
                )}
              </p>
              <Button
                variant="outline"
                size="sm"
                className="self-start"
                onClick={() => setStep(1)}
              >
                Revisar credenciales
              </Button>
            </div>
          )}

          {connectPhase === "success" && (
            <div className="flex flex-col gap-2 border-t pt-4">
              <Label htmlFor="setup-actividad">Actividad económica principal</Label>
              {activities.isPending ? (
                <div className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Spinner className="size-4" />
                  Cargando actividades del SIAT…
                </div>
              ) : activities.isError ? (
                <QueryErrorState
                  error={activities.error}
                  onRetry={() => activities.refetch()}
                />
              ) : (
                <select
                  id="setup-actividad"
                  className="h-10 rounded-md border bg-background px-3 text-sm"
                  value={selectedActividad ?? ""}
                  disabled={actividadMutation.isPending}
                  onChange={(e) => {
                    setActividad(e.target.value)
                    actividadMutation.mutate(e.target.value)
                  }}
                >
                  {(activities.data ?? []).map((a) => (
                    <option key={a.codigo_caeb} value={a.codigo_caeb}>
                      {a.codigo_caeb} · {a.descripcion}
                    </option>
                  ))}
                </select>
              )}
              <p className="text-xs text-muted-foreground">
                Tomada del padrón del SIN. Se usa por defecto al facturar;
                cada ítem puede indicar otra actividad habilitada.
              </p>
            </div>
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
                  Crear API key
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => navigate("/dashboard")}
                >
                  Ir al panel
                </Button>
              </div>
            ) : (
              <Button
                disabled={connectMutation.isPending || !effectivePosId}
                onClick={handleConnect}
              >
                {connectMutation.isPending && (
                  <Spinner data-icon="inline-start" />
                )}
                Finalizar y conectar
              </Button>
            )}
          </div>
        </section>
      )}
    </div>
  )
}
