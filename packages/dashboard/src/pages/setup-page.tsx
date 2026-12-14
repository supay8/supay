import { SandboxPage } from "./sandbox-page"
import { useAuth } from "../auth-context"
import { CompanyOnboarding } from "../components/company-onboarding"

/** Retoma la configuración fiscal de la empresa activa (el sandbox se prepara en /sandbox). */
export function SetupPage() {
  const { activeCompany: workspace } = useAuth()
  if (workspace?.company.sandbox) return <SandboxPage />
  return <CompanyOnboarding />
}

/** Alta de una empresa nueva con su configuración fiscal completa. */
export function NewCompanyPage() {
  return <CompanyOnboarding startNew />
}
