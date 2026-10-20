import { useState } from "react"
import { Check, Copy } from "lucide-react"
import { toast } from "sonner"
import { Button } from "./ui/button"

export function CopyId({
  value,
  label = "ID",
  compact = false,
}: {
  value?: string | null
  label?: string
  compact?: boolean
}) {
  const [copied, setCopied] = useState(false)
  if (!value)
    return <span className="text-xs text-muted-foreground">No disponible</span>
  return (
    <span className="inline-flex min-w-0 max-w-full items-center gap-1 rounded-md border bg-muted/20 px-2 py-0.5">
      <code
        title={value}
        className={`min-w-0 select-all font-mono text-[11px] ${compact ? "max-w-36 truncate" : "break-all"}`}
      >
        {value}
      </code>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className="size-6 shrink-0 text-muted-foreground"
        aria-label={`Copiar ${label}`}
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value)
            setCopied(true)
            setTimeout(() => setCopied(false), 1800)
          } catch {
            toast.error(
              "No se pudo copiar. Seleccioná el ID y copialo manualmente."
            )
          }
        }}
      >
        {copied ? <Check className="size-3" /> : <Copy className="size-3" />}
      </Button>
    </span>
  )
}
