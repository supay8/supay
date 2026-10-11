import * as React from "react"
import { useNavigate } from "react-router-dom"
import { toast } from "sonner"
import { Building2, Check, LogOut, Monitor, Moon, Sun, UserRound, RefreshCw, MessageSquarePlus } from "lucide-react"

import { useAuth } from "../auth-context"
import { useTheme } from "../components/theme-provider"
import { useFeedback } from "../components/feedback/feedback-provider"
import { HostError } from "../host"
import { formatDateTime } from "../lib/format"
import { PageHeader } from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import { Badge } from "../components/ui/badge"
import { cn } from "../lib/utils"

const THEME_OPTIONS = [
  { value: "light", label: "Claro", icon: Sun },
  { value: "dark", label: "Oscuro", icon: Moon },
  { value: "system", label: "Sistema", icon: Monitor },
] as const

function roleLabel(role: string): string {
  if (role === "owner") return "Propietario"
  if (role === "admin") return "Administrador"
  return "Miembro"
}

/** 
 * Componente envoltorio (Wrapper) para replicar el estilo de tarjetas de Vercel.
 */
function SettingsCard({ 
  title, 
  description, 
  children, 
  footer, 
  danger 
}: { 
  title: string
  description?: string
  children: React.ReactNode
  footer?: React.ReactNode
  danger?: boolean
}) {
  return (
    <div className={cn(
      "flex flex-col overflow-hidden rounded-md border",
      danger ? "border-destructive/30" : "border-border"
    )}>
      <div className="flex flex-col gap-6 p-5 sm:p-6">
        <div>
          <h3 className="text-base font-semibold tracking-tight text-foreground">{title}</h3>
          {description && <p className="text-sm text-muted-foreground mt-1">{description}</p>}
        </div>
        {children}
      </div>
      {footer && (
        <div className={cn(
          "flex items-center justify-between border-t px-5 py-3 sm:px-6",
          danger ? "border-destructive/30 bg-destructive/5" : "border-border bg-muted/10"
        )}>
          {footer}
        </div>
      )}
    </div>
  )
}

function ProfileSection({ initialName }: { initialName: string }) {
  const { user, refreshProfile, updateProfile } = useAuth()
  const [name, setName] = React.useState(initialName)
  const [saving, setSaving] = React.useState(false)

  const dirty = name.trim() !== (user?.name ?? "") && name.trim().length > 0

  async function handleSave() {
    const trimmed = name.trim()
    if (trimmed.length === 0 || trimmed.length > 150) {
      toast.error("El nombre es obligatorio (máx. 150 caracteres).")
      return
    }
    setSaving(true)
    try {
      await updateProfile(trimmed)
      toast.success("Perfil actualizado")
    } catch (error) {
      toast.error(error instanceof HostError ? error.message : "No se pudo actualizar")
    } finally {
      setSaving(false)
    }
  }

  async function handleRefresh() {
    try {
      await refreshProfile()
      toast.success("Perfil sincronizado")
    } catch {
      toast.error("No se pudo sincronizar el perfil")
    }
  }

  return (
    <SettingsCard
      title="Perfil Personal"
      description="Tu identidad principal en Supay. El correo electrónico está vinculado a tu cuenta."
      footer={
        <>
          <span className="text-xs text-muted-foreground hidden sm:inline-block">
            {user ? `Actualizado por última vez el ${formatDateTime(user.updated_at)}` : "Usa un nombre real"}
          </span>
          <div className="flex flex-1 sm:flex-none justify-end gap-2">
            <Button variant="ghost" size="sm" onClick={handleRefresh} aria-label="Sincronizar">
              <RefreshCw className="h-4 w-4" />
            </Button>
            <Button size="sm" disabled={!dirty || saving} onClick={handleSave} className="shadow-none">
              {saving ? "Guardando..." : "Guardar Cambios"}
            </Button>
          </div>
        </>
      }
    >
      <div className="flex flex-col gap-6">
        <div className="flex items-center gap-4">
          <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-primary/10 text-base font-semibold text-primary">
            {(user?.name ?? "?")
              .trim()
              .split(/\s+/)
              .slice(0, 2)
              .map((p) => p[0] ?? "")
              .join("")
              .toUpperCase() || "?"}
          </div>
          <div className="flex flex-col min-w-0">
            <div className="flex items-center gap-2">
              <span className="truncate text-sm font-semibold text-foreground">{user?.name ?? "—"}</span>
              {user && (
                <Badge variant="secondary" className="h-5 px-1.5 text-[10px] font-medium uppercase tracking-wider">
                  {user.is_active ? "Activo" : "Inactivo"}
                </Badge>
              )}
            </div>
            <span className="truncate text-xs text-muted-foreground">{user?.email ?? "—"}</span>
          </div>
        </div>

        <div className="grid gap-4 max-w-md">
          <div className="flex flex-col gap-2">
            <Label htmlFor="account-name" className="text-xs uppercase tracking-wider text-muted-foreground">
              Nombre a mostrar
            </Label>
            <Input
              id="account-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={150}
              autoComplete="name"
            />
          </div>
          <div className="flex flex-col gap-2">
            <Label htmlFor="account-email" className="text-xs uppercase tracking-wider text-muted-foreground">
              Correo Electrónico
            </Label>
            <Input 
              id="account-email" 
              value={user?.email ?? ""} 
              disabled 
              readOnly 
              className="bg-muted/50" 
            />
          </div>
        </div>
      </div>
    </SettingsCard>
  )
}

function SecuritySection() {
  const { changePassword } = useAuth()
  const [currentPassword, setCurrentPassword] = React.useState("")
  const [newPassword, setNewPassword] = React.useState("")
  const [confirm, setConfirm] = React.useState("")
  const [saving, setSaving] = React.useState(false)

  const isValid = currentPassword && newPassword.length >= 8 && newPassword === confirm

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!isValid) return
    
    setSaving(true)
    try {
      await changePassword(currentPassword, newPassword)
      setCurrentPassword("")
      setNewPassword("")
      setConfirm("")
      toast.success("Contraseña actualizada correctamente")
    } catch (error) {
      toast.error(error instanceof HostError ? error.message : "No se pudo cambiar la contraseña")
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={handleSubmit}>
      <SettingsCard
        title="Seguridad"
        description="Mantén tu cuenta segura actualizando tu contraseña periódicamente."
        footer={
          <>
            <span className="text-xs text-muted-foreground hidden sm:inline-block">
              La contraseña debe tener al menos 8 caracteres.
            </span>
            <Button type="submit" size="sm" disabled={!isValid || saving} className="w-full sm:w-auto shadow-none">
              {saving ? "Actualizando..." : "Cambiar Contraseña"}
            </Button>
          </>
        }
      >
        <div className="grid gap-5 max-w-md">
          <div className="flex flex-col gap-2">
            <Label htmlFor="account-current-password" className="text-xs uppercase tracking-wider text-muted-foreground">
              Contraseña Actual
            </Label>
            <Input
              id="account-current-password"
              type="password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              autoComplete="current-password"
              required
            />
          </div>
          <div className="grid gap-5 sm:grid-cols-2">
            <div className="flex flex-col gap-2">
              <Label htmlFor="account-new-password" className="text-xs uppercase tracking-wider text-muted-foreground">
                Nueva Contraseña
              </Label>
              <Input
                id="account-new-password"
                type="password"
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </div>
            <div className="flex flex-col gap-2">
              <Label htmlFor="account-confirm-password" className="text-xs uppercase tracking-wider text-muted-foreground">
                Confirmar
              </Label>
              <Input
                id="account-confirm-password"
                type="password"
                value={confirm}
                onChange={(e) => setConfirm(e.target.value)}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </div>
          </div>
        </div>
      </SettingsCard>
    </form>
  )
}

function AppearanceSection() {
  const { theme, setTheme } = useTheme()
  return (
    <SettingsCard
      title="Apariencia"
      description="Personaliza el aspecto de Supay para este dispositivo."
    >
      <div className="grid gap-3 sm:grid-cols-3 max-w-2xl">
        {THEME_OPTIONS.map((option) => (
          <button
            key={option.value}
            type="button"
            onClick={() => setTheme(option.value)}
            aria-pressed={theme === option.value}
            className={cn(
              "flex flex-col items-start gap-2 rounded-md border p-4 transition-colors outline-none",
              theme === option.value
                ? "border-foreground bg-muted/30 text-foreground"
                : "border-border text-muted-foreground hover:border-foreground/50 hover:bg-muted/10 hover:text-foreground"
            )}
          >
            <option.icon className="h-5 w-5 mb-1" />
            <div className="flex w-full items-center justify-between">
              <span className="text-sm font-medium">{option.label}</span>
              {theme === option.value && <Check className="h-4 w-4" />}
            </div>
          </button>
        ))}
      </div>
    </SettingsCard>
  )
}

function CompaniesSection() {
  const { companies, activeCompany, switchCompany } = useAuth()
  const navigate = useNavigate()
  
  if (companies.length === 0) return null

  return (
    <SettingsCard
      title="Mis Organizaciones"
      description="Gestiona los espacios de trabajo a los que tienes acceso."
      footer={
        <div className="flex w-full justify-end">
          <Button variant="secondary" size="sm" onClick={() => navigate("/companies")}>
            Administrar Organizaciones
          </Button>
        </div>
      }
    >
      <div className="rounded-md border border-border overflow-hidden">
        <ul className="flex flex-col divide-y divide-border">
          {companies.map((uc) => {
            const active = uc.company.id === activeCompany?.company.id
            return (
              <li
                key={uc.company.id}
                className={cn(
                  "flex items-center justify-between p-4 transition-colors",
                  active ? "bg-muted/20" : "hover:bg-muted/10"
                )}
              >
                <div className="flex items-center gap-4 min-w-0">
                  <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded bg-muted text-muted-foreground">
                    <Building2 className="h-4 w-4" />
                  </div>
                  <div className="flex flex-col min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-sm font-medium text-foreground">
                        {uc.company.business_name}
                      </span>
                      {active && (
                        <Badge variant="secondary" className="h-5 px-1.5 text-[10px] font-medium uppercase tracking-wider">
                          Actual
                        </Badge>
                      )}
                    </div>
                    <span className="truncate text-xs text-muted-foreground">
                      NIT {uc.company.nit} · {roleLabel(uc.role)}
                    </span>
                  </div>
                </div>
                {!active && (
                  <Button variant="ghost" size="sm" onClick={() => switchCompany(uc.company.id)}>
                    Cambiar
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      </div>
    </SettingsCard>
  )
}

export function AccountPage() {
  const navigate = useNavigate()
  const { user, logout } = useAuth()
  const { openFeedback } = useFeedback()

  function handleLogout() {
    logout()
    navigate("/login", { replace: true })
  }

  if (!user) return null

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-8 pb-12">
      <div className="flex flex-col gap-1">
        <h1 className="text-xl font-semibold tracking-tight">Configuración de Cuenta</h1>
        <p className="text-sm text-muted-foreground">
          Administra tu información personal, opciones de seguridad y preferencias.
        </p>
      </div>

      <div className="flex flex-col gap-8">
        <ProfileSection key={user.id} initialName={user.name} />
        <SecuritySection />
        <AppearanceSection />
        <CompaniesSection />
        
        {/* Sección de Peligro / Sesión */}
        <SettingsCard
          title="Ayuda y Sesión"
          description="Cierra sesión en este dispositivo o envía comentarios al equipo."
          danger
          footer={
            <div className="flex w-full sm:w-auto items-center justify-between sm:justify-end gap-3 flex-row-reverse sm:flex-row">
               <span className="text-xs text-muted-foreground sm:hidden">
                 Finaliza tu sesión actual.
               </span>
               <Button
                variant="destructive"
                size="sm"
                onClick={handleLogout}
              >
                <LogOut className="mr-2 h-4 w-4" />
                Cerrar Sesión
              </Button>
            </div>
          }
        >
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
            <div>
              <p className="text-sm font-medium">¿Encontraste un problema?</p>
              <p className="text-sm text-muted-foreground mt-1">
                Ayúdanos a mejorar reportando bugs o sugiriendo nuevas funcionalidades.
              </p>
            </div>
            <Button variant="secondary" size="sm" onClick={openFeedback}>
              <MessageSquarePlus className="mr-2 h-4 w-4" />
              Enviar Feedback
            </Button>
          </div>
        </SettingsCard>
      </div>
    </div>
  )
}