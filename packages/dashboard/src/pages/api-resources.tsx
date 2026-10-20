import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "react-router-dom"
import { useDashboardHost } from "../host-context"
import { APIIdentity } from "../components/api-monitor"
import { CopyId } from "../components/copy-id"
import { QueryErrorState } from "../components/shared/page-parts"
import { Input } from "../components/ui/input"
import { Button } from "../components/ui/button"
import { saveBlob } from "../lib/download"

export function APIResources({ companyId }: { companyId: string }) {
  const host = useDashboardHost()
  const [selected, setSelected] = useState("")
  const [search, setSearch] = useState("")
  const points = useQuery({
    queryKey: ["point-of-sales", companyId],
    queryFn: () => host.listPointsOfSale(companyId),
  })
  const branches = useQuery({
    queryKey: ["branches", companyId],
    queryFn: () => host.listBranches(companyId),
  })
  const items = points.data?.items ?? []
  const pos =
    items.find((p) => p.id === selected) ??
    items.find((p) => p.is_active) ??
    items[0]
  const branch = branches.data?.items.find((b) => b.id === pos?.branch_id)
  const base = host.getAPIBaseUrl?.()
  const config = {
    ...(base ? { baseUrl: base } : {}),
    companyId,
    ...(pos ? { posId: pos.id, branchId: pos.branch_id ?? null } : {}),
  }
  const match = (values: (string | number | undefined | null)[]) =>
    values.some((v) =>
      String(v ?? "")
        .toLowerCase()
        .includes(search.toLowerCase())
    )
  return (
    <div className="grid gap-6">
      <section className="rounded-lg border p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-sm font-medium">Datos para tu integración</h2>
            <p className="mt-1 max-w-xl text-xs leading-relaxed text-muted-foreground">
              Usá los IDs de Supay en tu SDK. Los códigos numéricos de sucursal
              y punto de venta corresponden al SIAT y son datos diferentes.
            </p>
          </div>
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              saveBlob(
                new Blob([JSON.stringify(config, null, 2)], {
                  type: "application/json",
                }),
                "supay-integration.json"
              )
            }
          >
            Descargar configuración
          </Button>
        </div>
        <div className="mt-5 grid gap-4 sm:grid-cols-2">
          <APIIdentity label="companyId" value={companyId} />
          {base && <APIIdentity label="URL de la API" value={base} />}
        </div>
        <div className="my-5 border-t" />
        <label className="grid gap-2 text-xs text-muted-foreground">
          Punto de venta para configurar
          <select
            className="h-9 max-w-md rounded-md border bg-background px-3 text-sm text-foreground"
            value={pos?.id ?? ""}
            onChange={(e) => setSelected(e.target.value)}
          >
            <option value="" disabled>
              Seleccioná un POS
            </option>
            {items.map((p) => (
              <option key={p.id} value={p.id}>
                {p.description} · Sucursal {p.codigo_sucursal} / POS{" "}
                {p.codigo_punto_venta}
              </option>
            ))}
          </select>
        </label>
        {pos ? (
          <div className="mt-5 grid gap-5 sm:grid-cols-2">
            <APIIdentity label="posId" value={pos.id} />
            <APIIdentity label="branchId" value={pos.branch_id} />
            <div className="text-xs text-muted-foreground">
              Sucursal SIAT{" "}
              <strong className="ml-2 font-mono text-foreground">
                {pos.codigo_sucursal}
              </strong>
              {branch && ` · ${branch.name}`}
            </div>
            <div className="text-xs text-muted-foreground">
              Punto de venta SIAT{" "}
              <strong className="ml-2 font-mono text-foreground">
                {pos.codigo_punto_venta}
              </strong>
            </div>
          </div>
        ) : (
          !points.isPending && (
            <p className="mt-4 text-xs text-muted-foreground">
              Creá un punto de venta en Configuración para obtener su posId.
            </p>
          )
        )}
        <pre
          className="mt-5 overflow-x-auto rounded-md border bg-muted/20 p-4 font-mono text-xs leading-6"
          aria-label="Configuración para SDK"
        >
          {JSON.stringify(config, null, 2)}
        </pre>
        <p className="mt-3 text-xs text-muted-foreground">
          Agregá tu API key desde las variables de entorno de tu aplicación.
          Este archivo contiene solo identificadores y la URL.
        </p>
      </section>
      {points.isError && (
        <QueryErrorState
          error={points.error}
          onRetry={() => points.refetch()}
        />
      )}
      {branches.isError && (
        <QueryErrorState
          error={branches.error}
          onRetry={() => branches.refetch()}
        />
      )}
      <Input
        aria-label="Buscar recurso por nombre, ID o código"
        placeholder="Buscar POS o sucursal por nombre, ID o código…"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      <div className="grid gap-6 lg:grid-cols-2">
        <section className="min-w-0 rounded-lg border">
          <div className="border-b p-4">
            <h2 className="text-sm font-medium">Puntos de venta</h2>
          </div>
          <div className="divide-y">
            {items
              .filter((p) =>
                match([
                  p.id,
                  p.description,
                  p.codigo_punto_venta,
                  p.codigo_sucursal,
                ])
              )
              .map((p) => (
                <div key={p.id} className="grid gap-2 p-4">
                  <p className="text-sm font-medium">
                    {p.description}{" "}
                    <span className="ml-1 text-xs font-normal text-muted-foreground">
                      {p.is_active ? "Activo" : "Inactivo"}
                    </span>
                  </p>
                  <p className="text-xs text-muted-foreground">
                    Sucursal SIAT {p.codigo_sucursal} · POS SIAT{" "}
                    {p.codigo_punto_venta}
                  </p>
                  <div>
                    <CopyId label={`posId de ${p.description}`} value={p.id} />
                  </div>
                </div>
              ))}
            {points.isPending && (
              <p className="p-4 text-xs text-muted-foreground">
                Cargando puntos de venta…
              </p>
            )}
          </div>
        </section>
        <section className="min-w-0 rounded-lg border">
          <div className="border-b p-4">
            <h2 className="text-sm font-medium">Sucursales</h2>
          </div>
          <div className="divide-y">
            {branches.data?.items
              .filter((b) => match([b.id, b.name, b.codigo_sucursal]))
              .map((b) => (
                <div key={b.id} className="grid gap-2 p-4">
                  <p className="text-sm font-medium">{b.name}</p>
                  <p className="text-xs text-muted-foreground">
                    Código SIAT {b.codigo_sucursal} · {b.address}
                  </p>
                  <div>
                    <CopyId label={`branchId de ${b.name}`} value={b.id} />
                  </div>
                </div>
              ))}
            {branches.isPending && (
              <p className="p-4 text-xs text-muted-foreground">
                Cargando sucursales…
              </p>
            )}
          </div>
        </section>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border p-5">
        <div>
          <h2 className="text-sm font-medium">Identificadores de facturas</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Abrí una factura y copiá su invoiceId, posId y branchId desde el
            detalle.
          </p>
        </div>
        <Link to="/invoices" className="text-sm underline underline-offset-4">
          Explorar facturas →
        </Link>
      </div>
    </div>
  )
}
