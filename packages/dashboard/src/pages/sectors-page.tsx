import { useState } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { useDashboardHost } from "../host-context"
import { useAuth } from "../auth-context"
import {
  PageHeader,
  QueryErrorState,
  FormSection
} from "../components/shared/page-parts"
import { Button } from "../components/ui/button"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import { Skeleton } from "../components/ui/skeleton"
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger
} from "../components/ui/accordion"

export function SectorsPage() {
  const host = useDashboardHost()
  const { activeCompany, refreshCompanies } = useAuth()
  const company = activeCompany!.company
  const queryClient = useQueryClient()
  const [search, setSearch] = useState("")
  const activities = useQuery({
    queryKey: ["activities", company.id],
    queryFn: () =>
      host.listEconomicActivities?.(company.id) ?? Promise.resolve([])
  })
  const sectors = useQuery({
    queryKey: ["sectores", company.id],
    queryFn: () => host.listSectores(company.id)
  })
  const save = useMutation({
    mutationFn: (code: string) =>
      host.updateCompany(company.id, { codigo_actividad: code }),
    onSuccess: async () => {
      await refreshCompanies()
      await queryClient.invalidateQueries({
        queryKey: ["catalog-readiness", company.id]
      })
      toast.success("Actividad principal actualizada")
    },
    onError: (error) => toast.error(error.message)
  })
  const filtered = (activities.data ?? []).filter((a) =>
    `${a.codigo_caeb} ${a.descripcion}`
      .toLocaleLowerCase()
      .includes(search.toLocaleLowerCase())
  )
  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-6">
      <PageHeader
        title="Actividades y sectores"
        description="Elegí la actividad CAEB de tu empresa y consultá los documentos fiscales disponibles."
      />
      <FormSection
        title="Actividad económica principal"
        description={`Código actual: ${company.codigo_actividad ?? "sin configurar"}. Los sectores fiscales tienen códigos diferentes a las actividades económicas.`}
      >
        <Label htmlFor="activity-search">
          Buscar actividad por código o descripción
        </Label>
        <Input
          id="activity-search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          className="my-3"
          placeholder="Ej.: 620100 o servicios…"
        />
        {activities.isPending && <Skeleton className="h-24" />}
        {activities.isError && (
          <QueryErrorState
            error={activities.error}
            onRetry={() => activities.refetch()}
          />
        )}
        {activities.isSuccess && filtered.length === 0 && (
          <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
            No hay actividades que coincidan. Si el catálogo está vacío,
            sincronizá el punto de venta desde Conexión SIAT.
          </p>
        )}
        <div className="grid max-h-80 gap-2 overflow-y-auto sm:grid-cols-2">
          {filtered.map((a) => (
            <button
              key={a.codigo_caeb}
              type="button"
              disabled={save.isPending}
              aria-pressed={company.codigo_actividad === a.codigo_caeb}
              onClick={() => save.mutate(a.codigo_caeb)}
              className={`rounded-lg border p-3 text-left text-sm transition-colors hover:bg-muted disabled:opacity-50 ${company.codigo_actividad === a.codigo_caeb ? "border-primary bg-primary/5" : ""}`}
            >
              <span className="block font-mono text-xs text-muted-foreground">
                {a.codigo_caeb}
              </span>
              <span className="font-medium">{a.descripcion}</span>
            </button>
          ))}
        </div>
      </FormSection>
      <FormSection
        title="Documentos sectoriales"
        description="La disponibilidad proviene del catálogo sincronizado de la empresa. El MVP prioriza nueve documentos fiscales. Los demás se identifican como experimentales."
      >
        {sectors.isPending && <Skeleton className="h-32" />}
        {sectors.isError && (
          <QueryErrorState
            error={sectors.error}
            onRetry={() => sectors.refetch()}
          />
        )}
        <Accordion>
          {(sectors.data ?? []).map((s) => (
            <AccordionItem
              key={`${s.codigo}-${s.layout ?? ""}`}
              value={`${s.codigo}-${s.layout ?? ""}`}
            >
              <AccordionTrigger>
                <span className="text-left">
                  {s.codigo} · {s.label}
                  {s.layout ? ` · ${s.layout}` : ""}
                  <span className="ml-2 text-xs text-muted-foreground">
                    {s.habilitado ? "Habilitado" : "No habilitado"} ·{" "}
                    {s.experimental ? "experimental" : (s.estado ?? (s.soportado ? "soportado" : "experimental"))}
                  </span>
                </span>
              </AccordionTrigger>
              <AccordionContent>
                <p className="mb-3 text-sm text-muted-foreground">
                  Emisión individual: {s.emision_individual ? "sí" : "no"} ·
                  Emisión masiva: {s.emision_masiva ? "sí" : "no"}
                </p>
                {(s.campos ?? []).map((f) => (
                  <p key={f.clave} className="text-sm">
                    {f.label || f.clave} · {f.tipo}
                    {f.requerido ? " · obligatorio" : ""}
                  </p>
                ))}
                {(s.campos?.length ?? 0) === 0 && (
                  <p className="text-sm text-muted-foreground">
                    Sin campos adicionales de cabecera.
                  </p>
                )}
              </AccordionContent>
            </AccordionItem>
          ))}
        </Accordion>
      </FormSection>
      <Button
        variant="outline"
        className="self-start"
        onClick={() => {
          void activities.refetch()
          void sectors.refetch()
        }}
      >
        Actualizar información
      </Button>
    </div>
  )
}
