import { useState } from "react"
import { Link } from "react-router-dom"
import { CopyId } from "../components/copy-id"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import {
  AlertTriangle,
  Check,
  Copy,
  KeyRound,
  Plus,
  Trash2,
  TerminalSquare,
} from "lucide-react"
import { toast } from "sonner"

import { HostError, type CreateApiKeyResponse } from "../host"
import { formatDateTime } from "../lib/format"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../components/ui/alert-dialog"
import { Badge } from "../components/ui/badge"
import { Button } from "../components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import { Skeleton } from "../components/ui/skeleton"
import { cn } from "../lib/utils"

export function ApiKeysPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const queryClient = useQueryClient()

  const [createOpen, setCreateOpen] = useState(false)
  const [keyName, setKeyName] = useState("")
  const [created, setCreated] = useState<CreateApiKeyResponse | null>(null)
  const [revokingId, setRevokingId] = useState<string | null>(null)
  const [isCopied, setIsCopied] = useState(false)

  const keysQuery = useQuery({
    queryKey: ["api-keys", companyId],
    queryFn: () => host.listApiKeys(companyId),
    retry: false,
    enabled: companyId !== "",
  })

  function invalidate() {
    queryClient.invalidateQueries({ queryKey: ["api-keys", companyId] })
  }

  const createMutation = useMutation({
    mutationFn: () => host.createApiKey(companyId, keyName.trim()),
    onSuccess: (res) => {
      setCreated(res)
      setKeyName("")
      invalidate()
    },
    onError: (error) =>
      toast.error(
        error instanceof HostError ? error.message : "No se pudo crear la key"
      ),
  })

  const revokeMutation = useMutation({
    mutationFn: (keyId: string) => host.revokeApiKey(companyId, keyId),
    onSuccess: () => {
      setRevokingId(null)
      invalidate()
      toast.success("API Key revocada exitosamente")
    },
    onError: (error) => {
      setRevokingId(null)
      toast.error(
        error instanceof HostError ? error.message : "No se pudo revocar la key"
      )
    },
  })

  const keys = Array.isArray(keysQuery.data) ? keysQuery.data : []

  async function copySecret() {
    if (!created) return
    try {
      await navigator.clipboard.writeText(created.api_key)
      setIsCopied(true)
      toast.success("Clave copiada al portapapeles")
      setTimeout(() => setIsCopied(false), 2000)
    } catch {
      toast.error("No se pudo copiar al portapapeles")
    }
  }

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-8 pb-10">
      <PageHeader
        title="API Keys"
        description={`Claves de ${activeCompany?.company.sandbox ? "prueba (sup_test_)" : "operación real (sup_live_)"} para ${activeCompany?.company.business_name ?? "tu empresa"}. Cada clave funciona solo en este espacio.`}
        actions={
          <Button
            onClick={() => {
              setCreated(null)
              setKeyName("")
              setCreateOpen(true)
            }}
          >
            <Plus className="mr-2 h-4 w-4" />
            Nueva Key
          </Button>
        }
      />

      <Link
        to="/dashboard"
        className="flex items-center justify-between gap-3 rounded-md border p-4 text-sm transition-colors hover:bg-muted/20"
      >
        <span>
          <span className="font-medium">Consumo y monitoreo</span>
          <span className="mt-1 block text-xs text-muted-foreground">
            Solicitudes, errores y latencia de tus integraciones.
          </span>
        </span>
        <span aria-hidden="true">→</span>
      </Link>

      <div className="flex flex-col gap-4">
        {keysQuery.isPending && (
          <div className="flex flex-col rounded-md border border-border divide-y divide-border/50">
            {[...Array(3)].map((_, i) => (
              <Skeleton key={i} className="h-16 w-full rounded-none" />
            ))}
          </div>
        )}

        {keysQuery.isError && (
          <QueryErrorState
            error={keysQuery.error}
            onRetry={() => keysQuery.refetch()}
          />
        )}

        {/* Empty State Minimalista */}
        {!keysQuery.isPending && !keysQuery.isError && keys.length === 0 && (
          <div className="flex flex-col items-center justify-center rounded-md border border-dashed border-border bg-muted/5 py-14 px-6 text-center">
            <TerminalSquare className="mb-3 h-6 w-6 text-muted-foreground" />
            <h3 className="mb-1 text-sm font-medium">No hay API Keys</h3>
            <p className="mb-6 max-w-sm text-sm text-muted-foreground">
              Crea tu primera llave de acceso para conectar tu sistema ERP o
              Punto de Venta (POS) con nuestra API.
            </p>
            <Button variant="secondary" onClick={() => setCreateOpen(true)}>
              <Plus className="mr-2 h-4 w-4" />
              Crear API Key
            </Button>
          </div>
        )}

        {/* Lista de Keys Minimalista (Tipo Tabla Vercel) */}
        {!keysQuery.isPending && keys.length > 0 && (
          <div className="rounded-md border border-border bg-background overflow-hidden">
            <ul className="flex flex-col divide-y divide-border">
              {keys.map((key) => (
                <li
                  key={key.id}
                  className={cn(
                    "flex items-center justify-between p-4 transition-colors hover:bg-muted/30",
                    !key.is_active && "opacity-60 bg-muted/10 grayscale-[0.5]"
                  )}
                >
                  <div className="flex min-w-0 items-center gap-4">
                    <KeyRound className="h-4 w-4 text-muted-foreground shrink-0" />
                    <div className="flex min-w-0 flex-col gap-0.5">
                      <div className="flex items-center gap-2">
                        <span className="truncate text-sm font-medium text-foreground">
                          {key.name}
                        </span>
                        {!key.is_active && (
                          <Badge
                            variant="secondary"
                            className="h-5 px-1.5 text-[10px] uppercase tracking-wider font-medium"
                          >
                            Revocada
                          </Badge>
                        )}
                      </div>
                      <div className="flex items-center gap-2 text-xs text-muted-foreground">
                        <code className="font-mono text-foreground">
                          {key.key_prefix}••••••••
                        </code>
                        <span>·</span>
                        <span>
                          {key.last_used_at
                            ? `Último uso: ${formatDateTime(key.last_used_at)}`
                            : "Nunca usada"}
                        </span>
                      </div>
                      <div className="mt-2 flex flex-wrap items-center gap-3">
                        <CopyId
                          value={key.id}
                          label={`ID de API key ${key.name}`}
                          compact
                        />
                        <Link
                          className="text-xs text-muted-foreground underline underline-offset-4"
                          to={`/dashboard?key=${encodeURIComponent(key.id)}`}
                        >
                          Ver consumo
                        </Link>
                      </div>
                    </div>
                  </div>

                  {key.is_active && (
                    <div className="flex shrink-0 items-center opacity-0 transition-opacity focus-within:opacity-100 hover:opacity-100 sm:opacity-100">
                      <Button
                        variant="ghost"
                        size="sm"
                        className="h-8 px-2 text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
                        aria-label={`Revocar ${key.name}`}
                        onClick={() => setRevokingId(key.id)}
                      >
                        <Trash2 className="mr-1.5 h-3.5 w-3.5 hidden sm:block" />
                        <Trash2 className="h-4 w-4 sm:hidden" />
                        <span className="hidden sm:block text-xs">Revocar</span>
                      </Button>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>

      {/* Modal de Creación / Mostrar Token */}
      <Dialog open={createOpen} onOpenChange={setCreateOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>
              {created ? "Guarda tu API Key" : "Nueva API key"}
            </DialogTitle>
            <DialogDescription>
              {created
                ? "Esta es la única vez que te mostraremos esta clave."
                : "Identifica esta llave para saber qué sistema la está utilizando."}
            </DialogDescription>
          </DialogHeader>

          {created ? (
            <div className="flex flex-col gap-4 animate-in fade-in zoom-in-95 duration-200">
              {/* Alerta Minimalista */}
              <div className="flex items-start gap-3 rounded-md border border-amber-500/20 bg-amber-500/10 p-3 text-amber-700 dark:text-amber-400">
                <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
                <p className="text-sm font-medium leading-tight">
                  Copia esta clave de inmediato y guárdala en un lugar seguro.
                  Por motivos de seguridad, no podremos mostrarla de nuevo.
                </p>
              </div>

              <div className="relative">
                <Input
                  readOnly
                  value={created.api_key}
                  className="pr-12 font-mono text-sm bg-muted/50"
                />
                <Button
                  size="sm"
                  variant="ghost"
                  className="absolute right-1 top-1 h-7 w-9 px-0 hover:bg-background"
                  onClick={copySecret}
                >
                  {isCopied ? (
                    <Check className="h-4 w-4 text-foreground" />
                  ) : (
                    <Copy className="h-4 w-4 text-muted-foreground" />
                  )}
                </Button>
              </div>

              <DialogFooter className="mt-2 sm:justify-between">
                <Button variant="ghost" onClick={() => setCreateOpen(false)}>
                  Cerrar
                </Button>
                <Button
                  onClick={copySecret}
                  variant={isCopied ? "secondary" : "default"}
                >
                  {isCopied ? "¡Copiada!" : "Copiar clave"}
                </Button>
              </DialogFooter>
            </div>
          ) : (
            <>
              <div className="flex flex-col gap-2 py-2">
                <Label
                  htmlFor="key-name"
                  className="text-xs uppercase tracking-wider text-muted-foreground"
                >
                  Nombre de la integración
                </Label>
                <Input
                  id="key-name"
                  value={keyName}
                  onChange={(e) => setKeyName(e.target.value)}
                  placeholder="Ej: POS Sucursal Centro..."
                  autoFocus
                />
              </div>
              <DialogFooter>
                <Button variant="ghost" onClick={() => setCreateOpen(false)}>
                  Cancelar
                </Button>
                <Button
                  disabled={keyName.trim() === "" || createMutation.isPending}
                  onClick={() => createMutation.mutate()}
                >
                  Generar Key
                </Button>
              </DialogFooter>
            </>
          )}
        </DialogContent>
      </Dialog>

      {/* Modal de Revocación */}
      <AlertDialog
        open={revokingId !== null}
        onOpenChange={() => setRevokingId(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>¿Revocar API Key?</AlertDialogTitle>
            <AlertDialogDescription>
              El sistema que esté utilizando esta llave perderá acceso a la API
              inmediatamente.
              <strong className="text-foreground font-medium">
                {" "}
                Esta acción no se puede deshacer.
              </strong>
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel onClick={() => setRevokingId(null)}>
              Cancelar
            </AlertDialogCancel>
            <Button
              variant="destructive"
              disabled={revokeMutation.isPending}
              onClick={() => revokingId && revokeMutation.mutate(revokingId)}
            >
              Sí, revocar key
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
