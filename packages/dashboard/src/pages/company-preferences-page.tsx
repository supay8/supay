import { useAuth } from "../auth-context"
import { CompanySettings } from "../components/company-settings"
import { PageHeader } from "../components/shared/page-parts"

export function CompanyPreferencesPage({
  section,
}: {
  section: "siat" | "integration"
}) {
  const { activeCompany } = useAuth()
  const company = activeCompany?.company
  if (!company) return null
  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <PageHeader
        title={
          section === "siat"
            ? "Parámetros SIAT"
            : "Notificaciones e integración"
        }
        description={
          section === "siat"
            ? "Ambiente, modalidad y credenciales de facturación de tu empresa."
            : "Define cómo recibe tu sistema las notificaciones y cómo se entregan las facturas."
        }
      />
      <CompanySettings
        key={`${section}-${company.id}-${company.updated_at}`}
        company={company}
        section={section}
      />
    </div>
  )
}
