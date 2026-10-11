import type { ReactNode } from "react"
import { RefreshCw } from "lucide-react"
import { ApiError } from "../../host"
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "../../components/ui/alert"
import { Button } from "../../components/ui/button"

export function PageHeader({
  title,
  description,
  actions,
}: {
  title: string
  description?: string
  actions?: ReactNode
}) {
  return (
    <div className="animate-slide-up flex flex-wrap items-start justify-between gap-4">
      <div className="flex flex-col gap-0.5">
        <h1 className="text-lg font-semibold tracking-tight">{title}</h1>
        {description && (
          <p className="text-muted-foreground text-sm">{description}</p>
        )}
      </div>
      {actions}
    </div>
  )
}

export function QueryErrorState({
  error,
  onRetry,
}: {
  error: unknown
  onRetry: () => void
}) {
  return (
    <Alert role="alert" variant="destructive" className="animate-scale-in">
      <AlertTitle>No se pudo cargar la información</AlertTitle>
      <AlertDescription>
        {error instanceof Error ? error.message : "Ocurrió un error al consultar la API."}
        {error instanceof ApiError && error.action && <span className="block">{error.action}</span>}
        {error instanceof ApiError && error.field && <span className="block">Campo: {error.field}</span>}
      </AlertDescription>
      <Button variant="outline" size="sm" onClick={onRetry}>
        <RefreshCw data-icon="inline-start" />
        Reintentar
      </Button>
    </Alert>
  )
}

export function FormSection({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: ReactNode
}) {
  return (
    <section className="animate-fade-in rounded-lg border p-5">
      <div className="mb-4 flex flex-col gap-0.5">
        <p className="text-sm font-medium">{title}</p>
        {description && (
          <p className="text-muted-foreground text-xs">{description}</p>
        )}
      </div>
      {children}
    </section>
  )
}

