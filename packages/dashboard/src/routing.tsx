import * as React from "react"
import { Navigate, Route, Routes, Outlet, useLocation } from "react-router-dom"
import { SettingsLayout } from "./components/layout/settings-layout"
import { AccountShell } from "./components/layout/account-shell"
import {
  AccountActivityPage,
  AccountNotificationsPage,
} from "./pages/account-overview-pages"
import { AppShell } from "./components/layout/app-shell"
import { PlaceholderPage } from "./pages/placeholder-page"
import { Button } from "./components/ui/button"
import { Spinner } from "./components/ui/spinner"
import { useAuth } from "./auth-context"
import { useDashboardExtensions } from "./dashboard-context"
import { groupRoutesByScope, type DashboardRouteScope } from "./lib/route-scopes"

export interface DashboardRoute {
  path: string
  element: React.ReactNode
  /** Dónde se monta; "company" (con AppShell y empresa activa) por defecto. */
  scope?: DashboardRouteScope
  hidden?: boolean
}

export type { DashboardRouteScope }

// Lazy loading centralizado (se mantiene igual, es la mejor forma para bundlers)
const InvoicesPage = React.lazy(() =>
  import("./pages/invoices-page").then((m) => ({ default: m.InvoicesPage }))
)
const SandboxPage = React.lazy(() =>
  import("./pages/sandbox-page").then((m) => ({ default: m.SandboxPage }))
)
const SetupPage = React.lazy(() =>
  import("./pages/setup-page").then((m) => ({ default: m.SetupPage }))
)
const NewCompanyPage = React.lazy(() =>
  import("./pages/setup-page").then((m) => ({ default: m.NewCompanyPage }))
)
const CompanyPage = React.lazy(() =>
  import("./pages/company-page").then((m) => ({ default: m.CompanyPage }))
)
const CompanyPreferencesPage = React.lazy(() =>
  import("./pages/company-preferences-page").then((m) => ({
    default: m.CompanyPreferencesPage,
  }))
)
const BranchesPage = React.lazy(() =>
  import("./pages/branches-page").then((m) => ({ default: m.BranchesPage }))
)
const PointsOfSalePage = React.lazy(() =>
  import("./pages/points-of-sale-page").then((m) => ({
    default: m.PointsOfSalePage,
  }))
)
const SectorsPage = React.lazy(() =>
  import("./pages/sectors-page").then((m) => ({ default: m.SectorsPage }))
)
const SiatConnectionPage = React.lazy(() =>
  import("./pages/siat-page").then((m) => ({ default: m.SiatConnectionPage }))
)
const CustomersPage = React.lazy(() =>
  import("./pages/customers-page").then((m) => ({ default: m.CustomersPage }))
)
const CatalogsPage = React.lazy(() =>
  import("./pages/catalogs-page").then((m) => ({ default: m.CatalogsPage }))
)
const ProductsPage = React.lazy(() =>
  import("./pages/products-page").then((m) => ({ default: m.ProductsPage }))
)
const ContingenciaPage = React.lazy(() =>
  import("./pages/contingencia-page").then((m) => ({
    default: m.ContingenciaPage,
  }))
)
const LotesPage = React.lazy(() =>
  import("./pages/operation-pages").then((m) => ({ default: m.LotesPage }))
)
const SignupPage = React.lazy(() =>
  import("./pages/signup-page").then((m) => ({ default: m.SignupPage }))
)
const LoginPage = React.lazy(() =>
  import("./pages/login-page").then((m) => ({ default: m.default }))
)
const CompaniesPage = React.lazy(() =>
  import("./pages/companies-page").then((m) => ({ default: m.CompaniesPage }))
)
const ApiKeysPage = React.lazy(() =>
  import("./pages/api-keys-page").then((m) => ({ default: m.ApiKeysPage }))
)
const APIPage = React.lazy(() =>
  import("./pages/api-page").then((m) => ({ default: m.APIPage }))
)
const CertificatePage = React.lazy(() =>
  import("./pages/certificate-page").then((m) => ({
    default: m.CertificatePage,
  }))
)
const AccountPage = React.lazy(() =>
  import("./pages/account-page").then((m) => ({ default: m.AccountPage }))
)

/** Preserve bookmarks, request filters and SDK-resource links after the merge. */
function LegacyActivityRedirect() {
  const { search, hash } = useLocation()
  return <Navigate to={`/dashboard${search}${hash}`} replace />
}

function RouteLoader() {
  return (
    <div className="flex min-h-[50vh] items-center justify-center">
      <Spinner className="size-5" />
    </div>
  )
}

// NUEVO: Componente Layout para manejar Suspense de forma global
function SuspenseLayout() {
  return (
    <React.Suspense fallback={<RouteLoader />}>
      <Outlet />
    </React.Suspense>
  )
}

function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const { isAuthenticated, isLoading } = useAuth()
  if (isLoading) return <RouteLoader />
  if (!isAuthenticated) return <Navigate to="/login" replace />
  return <>{children}</>
}

function PublicOnlyRoute({ children }: { children: React.ReactNode }) {
  const { isAuthenticated, isLoading } = useAuth()
  if (isLoading) return <RouteLoader />
  if (isAuthenticated) return <Navigate to="/" replace />
  return <>{children}</>
}

function CompanyGate({ children }: { children: React.ReactNode }) {
  const { hasCompany, companiesLoading, isLoading } = useAuth()
  // Ya no hace falta evaluar isLoading si ProtectedRoute ya lo hizo, pero es más seguro dejarlo.
  if (isLoading || companiesLoading) return <RouteLoader />
  if (!hasCompany) return <Navigate to="/companies" replace />
  return <>{children}</>
}

/** En el sandbox, las pantallas de credenciales reales del SIN llevan a /sandbox. */
function RealCompanyOnly({ children }: { children: React.ReactNode }) {
  const { activeCompany } = useAuth()
  if (activeCompany?.company.sandbox) return <Navigate to="/sandbox" replace />
  return <>{children}</>
}

function SandboxGate({ children }: { children: React.ReactNode }) {
  const { activeCompany, companiesLoading, isLoading } = useAuth()
  if (isLoading || companiesLoading) return <RouteLoader />
  if (!activeCompany?.company.sandbox) {
    return <Navigate to="/companies" replace />
  }
  return <>{children}</>
}

export function DashboardRoutes({
  extraRoutes = [],
}: {
  extraRoutes?: DashboardRoute[]
}) {
  const { sessionError, logout } = useAuth()
  const { pages } = useDashboardExtensions()
  const LoginComponent = pages?.login ?? LoginPage
  const SignupComponent = pages?.signup ?? SignupPage
  const scoped = groupRoutesByScope(extraRoutes)
  const renderRoutes = (routes: DashboardRoute[]) =>
    routes.map((r) => <Route key={r.path} path={r.path} element={r.element} />)
  if (sessionError)
    return (
      <main className="mx-auto flex min-h-screen max-w-lg flex-col justify-center gap-4 p-6">
        <h1 className="text-xl font-semibold">No se pudo conectar con Supay</h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {sessionError}
        </p>
        <div className="flex gap-3">
          <Button onClick={() => window.location.reload()}>
            Reintentar conexión
          </Button>
          <Button variant="outline" onClick={logout}>
            Volver al acceso
          </Button>
        </div>
      </main>
    )
  return (
    <Routes>
      {/* Rutas Públicas (Envueltas en un único Suspense) */}
      <Route element={<SuspenseLayout />}>
        <Route
          path="/login"
          element={
            <PublicOnlyRoute>
              <LoginComponent />
            </PublicOnlyRoute>
          }
        />
        <Route
          path="/signup"
          element={
            <PublicOnlyRoute>
              <SignupComponent />
            </PublicOnlyRoute>
          }
        />
        {renderRoutes(scoped.public)}
      </Route>

      <Route
        element={
          <ProtectedRoute>
            <AccountShell />
          </ProtectedRoute>
        }
      >
        <Route element={<SuspenseLayout />}>
          <Route path="/" element={<Navigate to="/companies" replace />} />
          <Route path="/companies" element={<CompaniesPage />} />
          <Route path="/companies/new" element={<NewCompanyPage />} />
          <Route
            path="/account"
            element={<Navigate to="/account/profile" replace />}
          />
          <Route
            path="/account/profile"
            element={<AccountPage section="profile" />}
          />
          <Route
            path="/account/settings"
            element={<AccountPage section="settings" />}
          />
          <Route
            path="/account/security"
            element={<AccountPage section="security" />}
          />
          <Route path="/account/activity" element={<AccountActivityPage />} />
          <Route
            path="/account/notifications"
            element={<AccountNotificationsPage />}
          />
          {renderRoutes(scoped.account)}
        </Route>
      </Route>

      <Route
        element={
          <ProtectedRoute>
            <AppShell />
          </ProtectedRoute>
        }
      >
        <Route element={<SuspenseLayout />}>
          <Route
            path="/sandbox"
            element={
              <SandboxGate>
                <SandboxPage />
              </SandboxGate>
            }
          />
        </Route>
      </Route>

      {/* Rutas del Dashboard Principal (Protegidas, con AppShell y CompanyGate) */}
      <Route
        element={
          <ProtectedRoute>
            <CompanyGate>
              <AppShell />
            </CompanyGate>
          </ProtectedRoute>
        }
      >
        {/* Usamos un SuspenseLayout anidado dentro de AppShell. 
            Esto hace que la barra lateral (AppShell) cargue de inmediato 
            y solo muestre el spinner en el contenido principal. */}
        <Route element={<SuspenseLayout />}>
          <Route path="/dashboard" element={<APIPage />} />
          <Route path="/api" element={<LegacyActivityRedirect />} />
          <Route path="/setup" element={<SetupPage />} />
          <Route path="/invoices" element={<InvoicesPage />} />
          <Route
            path="/invoices/new"
            element={<Navigate to="/invoices" replace />}
          />
          <Route path="/customers" element={<CustomersPage />} />
          <Route element={<SettingsLayout />}>
            <Route path="/company" element={<CompanyPage />} />
            <Route
              path="/company/fiscal"
              element={<RealCompanyOnly><CompanyPreferencesPage section="siat" /></RealCompanyOnly>}
            />
            <Route
              path="/company/integration"
              element={<RealCompanyOnly><CompanyPreferencesPage section="integration" /></RealCompanyOnly>}
            />
            <Route path="/company/api-keys" element={<ApiKeysPage />} />
            <Route path="/company/certificates" element={<RealCompanyOnly><CertificatePage /></RealCompanyOnly>} />
            <Route path="/company/branches" element={<BranchesPage />} />
            <Route
              path="/company/points-of-sale"
              element={<PointsOfSalePage />}
            />
            <Route path="/company/sectors" element={<SectorsPage />} />
            <Route path="/company/siat" element={<RealCompanyOnly><SiatConnectionPage /></RealCompanyOnly>} />
            <Route path="/products" element={<ProductsPage />} />
            <Route path="/catalogs" element={<CatalogsPage />} />
            {renderRoutes(scoped.settings)}
          </Route>
          <Route
            path="/operation/contingencia"
            element={<ContingenciaPage />}
          />
          <Route path="/operation/lotes" element={<LotesPage />} />

          {/* Extra routes injected by host (Cloud) */}
          {renderRoutes(scoped.company)}

          <Route
            path="*"
            element={
              <PlaceholderPage
                title="Página no encontrada"
                description="La ruta solicitada no existe."
              />
            }
          />
        </Route>
      </Route>
    </Routes>
  )
}
