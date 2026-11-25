import type { ReactNode } from "react"
import { RefreshCw } from "lucide-react"
import { Alert, AlertDescription, AlertTitle } from "../../components/ui/alert"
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
    <div className="page-header">
      <div className="min-w-0 flex-1 basis-64 space-y-1.5">
        <h1 className="text-[22px] font-semibold tracking-tight">{title}</h1>
        {description && (
          <p className="max-w-2xl text-sm leading-relaxed text-muted-foreground">
            {description}
          </p>
        )}
      </div>
      {actions && <div className="page-header-actions ">{actions}</div>}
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
      <AlertDescription className="break-words [overflow-wrap:anywhere]">
        <details className="my-2">
          <summary className="cursor-pointer rounded text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring">
            Ver detalle del error
          </summary>
          <p className="mt-2 max-h-48 overflow-y-auto whitespace-pre-line text-xs leading-relaxed">
            {error instanceof Error
              ? error.message
              : "Ocurrió un error al consultar la API."}
          </p>
        </details>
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
    <section className="rounded-lg border bg-card p-5">
      <div className="mb-4 flex flex-col gap-1.5">
        <h2 className="text-sm font-semibold">{title}</h2>
        {description && (
          <p className="text-xs text-muted-foreground">{description}</p>
        )}
      </div>
      {children}
    </section>
  )
}
