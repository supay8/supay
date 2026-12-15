import * as React from "react"
import { HostError } from "./host"
import type { AuthUser, CreateMyCompanyInput, UserCompany } from "./host"
import { useDashboardHost } from "./host-context"

const ACTIVE_COMPANY_STORAGE_KEY = "supay_company_id"
const LAST_BUSINESS_COMPANY_STORAGE_KEY = "supay_last_business_company_id"

function getStoredActiveCompanyId(): string {
  if (typeof window !== "undefined") {
    try { return localStorage.getItem(ACTIVE_COMPANY_STORAGE_KEY) ?? "" } catch { return "" }
  }
  return ""
}

function setStoredActiveCompanyId(id: string): void {
  if (typeof window !== "undefined") {
    try {
      if (id) localStorage.setItem(ACTIVE_COMPANY_STORAGE_KEY, id)
      else localStorage.removeItem(ACTIVE_COMPANY_STORAGE_KEY)
    } catch { /* Storage may be disabled. */ }
  }
}

function getStoredLastBusinessCompanyId(): string {
  if (typeof window !== "undefined") {
    try { return localStorage.getItem(LAST_BUSINESS_COMPANY_STORAGE_KEY) ?? "" } catch { return "" }
  }
  return ""
}

function setStoredLastBusinessCompanyId(id: string): void {
  if (typeof window !== "undefined") {
    try {
      if (id) localStorage.setItem(LAST_BUSINESS_COMPANY_STORAGE_KEY, id)
      else localStorage.removeItem(LAST_BUSINESS_COMPANY_STORAGE_KEY)
    } catch { /* Storage may be disabled. */ }
  }
}

interface AuthContextValue {
  sessionError: string | null
  user: AuthUser | null
  isLoading: boolean
  isAuthenticated: boolean
  companies: UserCompany[]
  companiesLoading: boolean
  activeCompany: UserCompany | null
  hasCompany: boolean
  signup: (name: string, email: string, password: string) => Promise<void>
  login: (email: string, password: string) => Promise<void>
  logout: () => void
  refreshCompanies: () => Promise<void>
  refreshProfile: () => Promise<void>
  updateProfile: (name: string) => Promise<void>
  changePassword: (currentPassword: string, newPassword: string) => Promise<void>
  createCompany: (payload: CreateMyCompanyInput) => Promise<UserCompany>
  openPersonalSandbox: () => Promise<void>
  exitSandbox: () => void
  switchCompany: (companyId: string) => void
}

const AuthContext = React.createContext<AuthContextValue | null>(null)

export function AuthProvider({
  children,
  loginPath = "/login",
  basename = "",
}: {
  children: React.ReactNode
  /** Ruta de acceso a la que se vuelve al expirar la sesión. */
  loginPath?: string
  /** Prefijo de la app dentro del dominio (router basename). */
  basename?: string
}) {
  const host = useDashboardHost()
  const generation = React.useRef(0)
  const [sessionError, setSessionError] = React.useState<string | null>(null)
  const [user, setUser] = React.useState<AuthUser | null>(null)
  const [isLoading, setIsLoading] = React.useState(true)
  const [companies, setCompanies] = React.useState<UserCompany[]>([])
  const [companiesLoading, setCompaniesLoading] = React.useState(false)
  const [activeCompanyId, setActiveCompanyId] = React.useState<string | null>(null)

  const loadCompanies = React.useCallback(async (): Promise<UserCompany[]> => {
    const epoch = generation.current
    setCompaniesLoading(true)
    try {
      const list = await host.listMyCompanies()
      if (epoch !== generation.current) return list
      setCompanies(list)
      // Auto-selección: respeta la guardada si sigue existiendo, si no la primera
      const stored = getStoredActiveCompanyId()
      const match = stored
        ? list.find((uc) => uc.company.id === stored) ?? null
        : null
      const picked = match ?? list.find((uc) => !uc.company.sandbox) ?? null
      setActiveCompanyId(picked ? picked.company.id : null)
      setStoredActiveCompanyId(picked ? picked.company.id : "")
      if (picked && !picked.company.sandbox) {
        setStoredLastBusinessCompanyId(picked.company.id)
      }
      host.setActiveCompanyId?.(picked?.company.id ?? "")
      return list
    } finally {
      if (epoch === generation.current) setCompaniesLoading(false)
    }
  }, [host])

  const logoutRef = React.useRef<() => void>(() => {})
  // Restaura la sesión si hay un token guardado
  React.useEffect(() => {
    let cancelled = false
    setIsLoading(true)
    host
      .getCurrentUser()
      .then(async (current) => {
        if (cancelled) return
        setUser(current)
        await loadCompanies()
      })
      .catch((error: unknown) => {
        if (cancelled) return
        if (error instanceof HostError && error.status === 401) {
          host.logout()
          setUser(null)
          setCompanies([])
          setActiveCompanyId(null)
        } else {
          setSessionError(error instanceof Error ? error.message : "No se pudo restaurar la sesión.")
        }
      })
      .finally(() => {
        if (!cancelled) setIsLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [host, loadCompanies])

  const signup = React.useCallback(
    async (name: string, email: string, password: string) => {
      const epoch = generation.current
      const result = await host.signup(name, email, password)
      if (epoch !== generation.current) return
      await loadCompanies()
      if (epoch === generation.current) setUser(result.user)
    },
    [host, loadCompanies]
  )

  const login = React.useCallback(
    async (email: string, password: string) => {
      const epoch = generation.current
      const result = await host.login(email, password)
      if (epoch !== generation.current) return
      await loadCompanies()
      if (epoch === generation.current) setUser(result.user)
    },
    [host, loadCompanies]
  )

  const logout = React.useCallback(() => {
    generation.current += 1
    setSessionError(null)
    host.logout()
    setCompaniesLoading(false)
    host.setActiveCompanyId?.("")
    setUser(null)
    setCompanies([])
    setActiveCompanyId(null)
    setStoredActiveCompanyId("")
    setStoredLastBusinessCompanyId("")
    if (typeof window !== "undefined") {
      window.dispatchEvent(new CustomEvent("supay:company-changed", { detail: { companyId: "" } }))
    }
  }, [host])

  const refreshCompanies = React.useCallback(async () => {
    await loadCompanies()
  }, [loadCompanies])

  const refreshProfile = React.useCallback(async () => {
    const current = await host.getCurrentUser()
    setUser(current)
  }, [host])

  const updateProfile = React.useCallback(
    async (name: string) => {
      if (!host.updateProfile) {
        throw new HostError(405, "NOT_SUPPORTED", "La edición del perfil aún no está disponible en el backend (falta PATCH /auth/me).")
      }
      const updated = await host.updateProfile({ name })
      setUser(updated)
    },
    [host]
  )

  const changePassword = React.useCallback(
    async (currentPassword: string, newPassword: string) => {
      if (!host.changePassword) {
        throw new HostError(405, "NOT_SUPPORTED", "El cambio de contraseña aún no está disponible en el backend (falta PUT /auth/password).")
      }
      await host.changePassword({ currentPassword, newPassword })
    },
    [host]
  )

  const createCompany = React.useCallback(
    async (payload: CreateMyCompanyInput): Promise<UserCompany> => {
      const company = await host.createMyCompany(payload)
      const list = await loadCompanies()
      // Fija como activa la recién creada (auto-selección habría elegido otra
      // si el usuario ya tenía empresas)
      const created = list.find((uc) => uc.company.id === company.id) ?? null
      if (!created) {
        throw new Error("La empresa se creó pero no se pudo recuperar.")
      }
      setActiveCompanyId(created.company.id)
      setStoredActiveCompanyId(created.company.id)
      setStoredLastBusinessCompanyId(created.company.id)
      host.setActiveCompanyId?.(created.company.id)
      window.dispatchEvent(new CustomEvent("supay:company-changed", { detail: { companyId: created.company.id } }))
      return created
    },
    [host, loadCompanies]
  )

  const activeCompany =
    companies.find((uc) => uc.company.id === activeCompanyId) ?? null

  // Propaga la empresa activa al host para el header X-Company-ID
  React.useEffect(() => {
    host.setActiveCompanyId?.(activeCompanyId ?? "")
  }, [host, activeCompanyId])

  React.useEffect(() => {
    logoutRef.current = logout
  }, [logout])

  // Sesión expirada en cualquier request autenticado -> limpiar y volver a /login.
  React.useEffect(() => {
    function onUnauthorized() {
      logoutRef.current()
      if (typeof window !== "undefined") {
        const pathname = window.location.pathname
        const prefix = basename.replace(/\/+$/, "")
        const isPublicRoute =
          pathname.startsWith(`${prefix}${loginPath}`) ||
          pathname.startsWith(`${prefix}/signup`)
        if (!isPublicRoute) {
          window.location.assign(`${prefix}${loginPath}?expired=1`)
        }
      }
    }
    window.addEventListener("supay:unauthorized", onUnauthorized)
    return () => window.removeEventListener("supay:unauthorized", onUnauthorized)
  }, [loginPath, basename])

  const switchCompany = React.useCallback(
    (companyId: string) => {
      const selected = companies.find(item => item.company.id === companyId)
      if (
        activeCompany?.company.sandbox ||
        companyId === activeCompanyId ||
        !selected ||
        selected.company.sandbox
      ) return
      setActiveCompanyId(companyId)
      setStoredActiveCompanyId(companyId)
      setStoredLastBusinessCompanyId(companyId)
      host.setActiveCompanyId?.(companyId)
      if (typeof window !== "undefined") {
        window.dispatchEvent(new CustomEvent("supay:company-changed", { detail: { companyId } }))
      }
    },
    [host, companies, activeCompany, activeCompanyId]
  )

  const openPersonalSandbox = React.useCallback(async () => {
    if (activeCompany && !activeCompany.company.sandbox) {
      setStoredLastBusinessCompanyId(activeCompany.company.id)
    }
    const workspace = await host.ensurePersonalSandbox()
    const list = await loadCompanies()
    if (!list.some(item => item.company.id === workspace.id)) throw new Error("No se pudo recuperar el espacio autorizado")
    setActiveCompanyId(workspace.id)
    setStoredActiveCompanyId(workspace.id)
    host.setActiveCompanyId?.(workspace.id)
    window.dispatchEvent(new CustomEvent("supay:company-changed", { detail: { companyId: workspace.id } }))
  }, [activeCompany, host, loadCompanies])

  const exitSandbox = React.useCallback(() => {
    if (!activeCompany?.company.sandbox) return
    const storedBusinessId = getStoredLastBusinessCompanyId()
    const nextCompany =
      companies.find(
        (item) =>
          !item.company.sandbox && item.company.id === storedBusinessId
      ) ?? companies.find((item) => !item.company.sandbox) ?? null
    const nextCompanyId = nextCompany?.company.id ?? ""
    setActiveCompanyId(nextCompany?.company.id ?? null)
    setStoredActiveCompanyId(nextCompanyId)
    setStoredLastBusinessCompanyId(nextCompanyId)
    host.setActiveCompanyId?.(nextCompanyId)
    window.dispatchEvent(
      new CustomEvent("supay:company-changed", {
        detail: { companyId: nextCompanyId },
      })
    )
  }, [activeCompany, companies, host])

  const value = React.useMemo(
    () => ({
      sessionError,
      user,
      isLoading,
      isAuthenticated: user !== null,
      companies,
      companiesLoading,
      activeCompany,
      hasCompany: activeCompany !== null,
      signup,
      login,
      logout,
      refreshCompanies,
      refreshProfile,
      updateProfile,
      changePassword,
      createCompany,
      switchCompany,
      openPersonalSandbox,
      exitSandbox,
    }),
    [
      sessionError,
      user,
      isLoading,
      companies,
      companiesLoading,
      activeCompany,
      signup,
      login,
      logout,
      refreshCompanies,
      refreshProfile,
      updateProfile,
      changePassword,
      createCompany,
      switchCompany,
      openPersonalSandbox,
      exitSandbox,
    ]
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthContextValue {
  const ctx = React.useContext(AuthContext)
  if (!ctx) {
    throw new Error("useAuth must be used within AuthProvider")
  }
  return ctx
}
