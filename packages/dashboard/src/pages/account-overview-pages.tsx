import { Activity, Bell } from "lucide-react"
import { useAuth } from "../auth-context"
import { PageHeader } from "../components/shared/page-parts"
import { formatDateTime } from "../lib/format"

export function AccountActivityPage() {
  const { user } = useAuth()
  const dates = [
    { label: "Cuenta creada", date: user?.created_at },
    { label: "Perfil actualizado", date: user?.updated_at },
  ].filter((item) => item.date)
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Actividad de cuenta"
        description="Información de tu cuenta personal. La actividad de cada empresa se consulta dentro de su propio panel."
      />
      <section className="max-w-3xl rounded-lg border bg-card p-5">
        <h2 className="mb-4 flex items-center gap-2 text-sm font-semibold">
          <Activity className="size-4 text-muted-foreground" /> Datos de la
          cuenta
        </h2>
        <dl className="divide-y text-sm">
          {dates.map((item) => (
            <div
              key={item.label}
              className="flex flex-wrap justify-between gap-2 py-3"
            >
              <dt className="text-muted-foreground">{item.label}</dt>
              <dd>{formatDateTime(item.date!)}</dd>
            </div>
          ))}
        </dl>
        <p className="mt-3 text-xs text-muted-foreground">
          El historial de accesos y cambios de cuenta aún no está disponible.
        </p>
      </section>
    </div>
  )
}

export function AccountNotificationsPage() {
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Notificaciones de cuenta"
        description="Avisos personales de tu cuenta de Supay."
      />
      <section className="max-w-3xl rounded-lg border bg-card p-6">
        <Bell
          aria-hidden="true"
          className="mb-3 size-5 text-muted-foreground"
        />
        <h2 className="text-sm font-medium">
          Notificaciones personales aún no disponibles
        </h2>
        <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
          Las alertas de facturas, contingencias e integración pertenecen a cada
          empresa. Entra a su panel para consultarlas.
        </p>
      </section>
    </div>
  )
}
