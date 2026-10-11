/* eslint-disable react-refresh/only-export-components */
import * as React from "react"
import { toast } from "sonner"

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../ui/dialog"
import { Button } from "../ui/button"
import { Textarea } from "../ui/textarea"
import { cn } from "../../lib/utils"

type FeedbackKind = "bug" | "idea" | "other"

const KIND_OPTIONS: { value: FeedbackKind; label: string; hint: string }[] = [
  { value: "bug", label: "Problema", hint: "Algo no funciona bien" },
  { value: "idea", label: "Sugerencia", hint: "Una mejora para Supay" },
  { value: "other", label: "Otro", hint: "Cualquier comentario" },
]

const STORAGE_KEY = "supay_feedback_queue"

interface FeedbackContextValue {
  isOpen: boolean
  openFeedback: () => void
  closeFeedback: () => void
}

const FeedbackContext = React.createContext<FeedbackContextValue | null>(null)

export function useFeedback(): FeedbackContextValue {
  const ctx = React.useContext(FeedbackContext)
  if (!ctx) throw new Error("useFeedback must be used within FeedbackProvider")
  return ctx
}

function persistLocal(entry: Record<string, unknown>) {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    const list = raw ? (JSON.parse(raw) as unknown[]) : []
    list.push(entry)
    localStorage.setItem(STORAGE_KEY, JSON.stringify(list.slice(-50)))
  } catch {
    /* storage deshabilitado */
  }
}

function FeedbackDialogContent({ onClose }: { onClose: () => void }) {
  const [kind, setKind] = React.useState<FeedbackKind>("idea")
  const [message, setMessage] = React.useState("")
  const [sending, setSending] = React.useState(false)
  const remaining = 1000 - message.length

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    const trimmed = message.trim()
    if (trimmed.length < 10) {
      toast.error("Escribe un poco más (mínimo 10 caracteres).")
      return
    }
    setSending(true)
    persistLocal({
      kind,
      message: trimmed,
      path: typeof window !== "undefined" ? window.location.pathname : "",
      createdAt: new Date().toISOString(),
    })
    setSending(false)
    setMessage("")
    onClose()
    toast.success("¡Gracias! Hemos guardado tu comentario.")
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-6">
      <DialogHeader className="space-y-1">
        <DialogTitle className="text-sm font-semibold tracking-tight">
          Enviar feedback
        </DialogTitle>
        <DialogDescription className="text-xs text-muted-foreground">
          Ayúdanos a mejorar. Tu mensaje se procesará localmente para el equipo.
        </DialogDescription>
      </DialogHeader>

      {/* Selector de Tipo (Estilo Tabs / Botones Planos) */}
      <div className="flex flex-col gap-2">
        <label className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
          Tipo de mensaje
        </label>
        <div className="grid grid-cols-3 gap-2" role="radiogroup" aria-label="Tipo de feedback">
          {KIND_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              role="radio"
              aria-checked={kind === opt.value}
              onClick={() => setKind(opt.value)}
              className={cn(
                "flex flex-col rounded-md border p-2.5 text-left transition-colors outline-none",
                kind === opt.value
                  ? "border-foreground bg-muted/50 text-foreground shadow-none"
                  : "border-border text-muted-foreground hover:border-foreground/40 hover:bg-muted/20 hover:text-foreground",
              )}
            >
              <span className="text-xs font-medium text-foreground">{opt.label}</span>
              <span className="mt-0.5 text-[10px] text-muted-foreground leading-tight truncate">
                {opt.hint}
              </span>
            </button>
          ))}
        </div>
      </div>

      {/* Textarea con Contador Discreto */}
      <div className="flex flex-col gap-2">
        <div className="flex items-center justify-between">
          <label 
            htmlFor="feedback-message" 
            className="text-[11px] font-medium uppercase tracking-wider text-muted-foreground"
          >
            Mensaje
          </label>
          <span className="font-mono text-[11px] text-muted-foreground" aria-live="polite">
            {remaining}
          </span>
        </div>
        <Textarea
          id="feedback-message"
          value={message}
          onChange={(e) => setMessage(e.target.value.slice(0, 1000))}
          placeholder="¿Qué podemos mejorar o qué problema encontraste...?"
          rows={4}
          required
          minLength={10}
          maxLength={1000}
          autoFocus
          className="resize-none font-sans text-sm bg-background border-border focus-visible:ring-1 focus-visible:ring-ring"
        />
      </div>

      <DialogFooter className="gap-2 sm:gap-0 pt-2 border-t border-border/60">
        <Button type="button" variant="ghost" size="sm" onClick={onClose} className="text-xs">
          Cancelar
        </Button>
        <Button 
          type="submit" 
          size="sm" 
          disabled={sending || message.trim().length < 10}
          className="text-xs shadow-none"
        >
          {sending ? "Enviando..." : "Enviar feedback"}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function FeedbackProvider({ children }: { children: React.ReactNode }) {
  const [isOpen, setIsOpen] = React.useState(false)
  const openFeedback = React.useCallback(() => setIsOpen(true), [])
  const closeFeedback = React.useCallback(() => setIsOpen(false), [])

  React.useEffect(() => {
    function onOpen() {
      setIsOpen(true)
    }
    window.addEventListener("supay:open-feedback", onOpen)
    return () => window.removeEventListener("supay:open-feedback", onOpen)
  }, [])

  const value = React.useMemo(
    () => ({ isOpen, openFeedback, closeFeedback }),
    [isOpen, openFeedback, closeFeedback],
  )

  return (
    <FeedbackContext.Provider value={value}>
      {children}
      <Dialog open={isOpen} onOpenChange={(open) => setIsOpen(open)}>
        <DialogContent className="sm:max-w-md border-border bg-background p-6">
          <FeedbackDialogContent onClose={closeFeedback} />
        </DialogContent>
      </Dialog>
    </FeedbackContext.Provider>
  )
}

export function openFeedbackDialog() {
  window.dispatchEvent(new CustomEvent("supay:open-feedback"))
}