import { useMemo, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useAuth } from "../auth-context"
import { useDashboardHost } from "../host-context"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import { Input } from "../components/ui/input"
import { Label } from "../components/ui/label"
import { Button } from "../components/ui/button"
import { Skeleton } from "../components/ui/skeleton"

const catalogs = [
  ["metodos-pago", "Métodos de pago"],
  ["tipos-moneda", "Monedas"],
  ["unidades-medida", "Unidades de medida"],
  ["tipos-documento-identidad", "Documentos de identidad"],
  ["motivos-anulacion", "Motivos de anulación"],
  ["tipos-emision", "Tipos de emisión"],
  ["tipos-factura", "Tipos de factura"],
  ["tipos-documento-sector", "Documentos sectoriales"],
  ["tipos-punto-venta", "Tipos de punto de venta"],
  ["tipos-habitacion", "Tipos de habitación"],
  ["paises-origen", "Países de origen"],
  ["eventos-significativos", "Eventos significativos"],
  ["mensajes-servicios", "Mensajes de servicios"],
  ["documentos-sector", "Relaciones actividad / sector"],
  ["leyendas-factura", "Leyendas fiscales"]
] as const

export function CatalogsPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany!.company.id
  const [catalog, setCatalog] = useState<string>(catalogs[0][0])
  const [search, setSearch] = useState("")
  const query = useQuery({
    queryKey: ["company-catalog", companyId, catalog],
    queryFn: () =>
      host.getCompanyCatalog?.(companyId, catalog) ??
      Promise.resolve({ items: [] })
  })
  const items = useMemo(() => {
    const result = query.data as
      { items?: Record<string, unknown>[] } | undefined
    return (result?.items ?? []).filter((row) =>
      Object.values(row).some((value) =>
        String(value).toLocaleLowerCase().includes(search.toLocaleLowerCase())
      )
    )
  }, [query.data, search])
  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-5">
      <PageHeader
        title="Catálogos fiscales"
        description="Consultá los valores sincronizados que utilizan las integraciones de tu empresa."
        actions={
          <Button
            variant="outline"
            onClick={() => query.refetch()}
            disabled={query.isFetching}
          >
            Actualizar
          </Button>
        }
      />
      <div className="grid gap-4 rounded-xl border bg-card p-5 sm:grid-cols-2">
        <div className="grid gap-2">
          <Label htmlFor="catalog-type">Catálogo</Label>
          <select
            id="catalog-type"
            className="h-10 rounded-md border bg-background px-3 text-sm"
            value={catalog}
            onChange={(e) => {
              setCatalog(e.target.value)
              setSearch("")
            }}
          >
            {catalogs.map(([slug, name]) => (
              <option key={slug} value={slug}>
                {name}
              </option>
            ))}
          </select>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="catalog-search">Filtrar resultados</Label>
          <Input
            id="catalog-search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Código o descripción…"
          />
        </div>
      </div>
      {query.isPending && <Skeleton className="h-48" />}
      {query.isError && (
        <QueryErrorState error={query.error} onRetry={() => query.refetch()} />
      )}
      {query.isSuccess && (
        <>
          <p role="status" className="text-sm text-muted-foreground">
            {items.length} resultado(s)
          </p>
          {items.length === 0 ? (
            <div className="rounded-xl border border-dashed p-10 text-center text-sm text-muted-foreground">
              Sin resultados. Revisá el filtro o sincronizá el punto de venta en
              Conexión SIAT.
            </div>
          ) : (
            <ul className="divide-y overflow-hidden rounded-xl border bg-card">
              {items.map((row, index) => (
                <li
                  key={index}
                  className="flex flex-wrap items-start gap-x-6 gap-y-2 p-4 text-sm"
                >
                  <span className="min-w-20 font-mono text-muted-foreground">
                    {String(row.codigo ?? row.codigo_actividad ?? "")}
                  </span>
                  <span className="min-w-0 flex-1">
                    {String(
                      row.descripcion ??
                        row.descripcion_leyenda ??
                        row.nombre ??
                        row.tipo_documento_sector ??
                        ""
                    )}
                  </span>
                  {row.codigo_documento_sector != null && (
                    <span className="text-muted-foreground">
                      Sector {String(row.codigo_documento_sector)}
                    </span>
                  )}
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </div>
  )
}
