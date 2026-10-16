import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { toast } from "sonner"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import type { Company } from "../lib/types"
import { FormSection } from "./shared/page-parts"
import { Button } from "./ui/button"
import { Input } from "./ui/input"
import { Label } from "./ui/label"

export function CompanySettings({
  company,
  section = "siat",
}: {
  company: Company
  section?: "siat" | "integration"
}) {
  const isSiat = section === "siat"
  const host = useDashboardHost()
  const { refreshCompanies } = useAuth()
  const [environment, setEnvironment] = useState(company.ambiente)
  const [mode, setMode] = useState(company.modalidad ?? 1)
  const [user, setUser] = useState(company.usuario_siat ?? "SUPAY")
  const [footer, setFooter] = useState(company.pie_pagina ?? "")
  const [webhook, setWebhook] = useState(company.certificate_webhook_url ?? "")
  const [email, setEmail] = useState(company.invoice_email_enabled ?? false)
  const [token, setToken] = useState("")
  const [confirmed, setConfirmed] = useState(false)
  const productionChange =
    environment === "PRODUCCION" && company.ambiente !== environment
  const save = useMutation({
    mutationFn: () =>
      host.updateCompany(
        company.id,
        isSiat
          ? {
              ambiente: environment,
              modalidad: mode,
              usuario_siat: user.trim(),
              pie_pagina: footer.trim(),
              ...(token.trim() ? { token_delegado: token.trim() } : {}),
            }
          : {
              certificate_webhook_url: webhook.trim(),
              invoice_email_enabled: email,
            }
      ),
    onSuccess: async () => {
      setToken("")
      await refreshCompanies()
      toast.success(
        isSiat
          ? "Configuración SIAT guardada"
          : "Preferencias de integración guardadas"
      )
    },
    onError: (error) => toast.error(error.message),
  })
  return (
    <FormSection
      title={
        isSiat ? "Configuración de facturación" : "Entrega y notificaciones"
      }
      description={
        isSiat
          ? "El token delegado se actualiza sin mostrar su valor guardado."
          : "Configura la entrega de facturas por correo y las notificaciones del certificado a tu sistema."
      }
    >
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (!isSiat || !productionChange || confirmed) save.mutate()
        }}
      >
        <fieldset disabled={save.isPending} className="grid gap-4">
          {isSiat && (
            <>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="settings-env">Ambiente</Label>
                  <select
                    id="settings-env"
                    value={environment}
                    onChange={(e) => {
                      setEnvironment(e.target.value as Company["ambiente"])
                      setConfirmed(false)
                    }}
                    className="h-10 rounded-md border bg-background px-3 text-sm"
                  >
                    <option value="PILOTO">Piloto (pruebas)</option>
                    <option value="PRODUCCION">Producción</option>
                  </select>
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="settings-mode">Modalidad</Label>
                  <select
                    id="settings-mode"
                    value={mode}
                    onChange={(e) => setMode(Number(e.target.value))}
                    className="h-10 rounded-md border bg-background px-3 text-sm"
                  >
                    <option value={1}>Electrónica en línea</option>
                    <option value={2}>Computarizada en línea</option>
                  </select>
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="settings-user">Usuario SIAT</Label>
                  <Input
                    id="settings-user"
                    required
                    value={user}
                    onChange={(e) => setUser(e.target.value)}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="settings-footer">
                    Pie de página de factura
                  </Label>
                  <Input
                    id="settings-footer"
                    value={footer}
                    onChange={(e) => setFooter(e.target.value)}
                  />
                </div>
              </div>
              <div className="grid gap-2">
                <Label htmlFor="settings-token">
                  Nuevo token delegado SIAT (opcional)
                </Label>
                <Input
                  id="settings-token"
                  type="password"
                  autoComplete="new-password"
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  placeholder="Dejá vacío para conservar el actual"
                />
              </div>
            </>
          )}
          {!isSiat && (
            <>
              <div className="grid gap-2">
                <Label htmlFor="settings-webhook">
                  URL de notificación del certificado (opcional)
                </Label>
                <Input
                  id="settings-webhook"
                  type="url"
                  value={webhook}
                  onChange={(e) => setWebhook(e.target.value)}
                  placeholder="https://tu-sistema.com/certificados"
                />
              </div>
              <label className="flex items-center gap-3 text-sm">
                <input
                  type="checkbox"
                  checked={email}
                  onChange={(e) => setEmail(e.target.checked)}
                  className="size-4 accent-primary"
                />
                Enviar facturas por correo electrónico
              </label>
            </>
          )}
          {isSiat && productionChange && (
            <label className="border-warning/30 bg-warning/5 flex items-start gap-3 rounded-lg border p-3 text-sm">
              <input
                type="checkbox"
                required
                checked={confirmed}
                onChange={(e) => setConfirmed(e.target.checked)}
                className="mt-1 size-4 accent-primary"
              />
              Confirmo que la empresa está habilitada para emitir en producción.
            </label>
          )}
          <Button
            type="submit"
            disabled={
              save.isPending || (isSiat && productionChange && !confirmed)
            }
            className="justify-self-end"
          >
            {save.isPending
              ? "Guardando…"
              : isSiat
                ? "Guardar configuración SIAT"
                : "Guardar preferencias"}
          </Button>
        </fieldset>
      </form>
      {save.isError && (
        <p role="alert" className="mt-3 text-sm text-destructive">
          {save.error.message}
        </p>
      )}
    </FormSection>
  )
}
