import { useState } from "react"
import { Link } from "react-router-dom"
import { useDashboardHost } from "../host-context"
import { useDebouncedValue } from "../hooks/use-debounced-value"
import { useQuery } from "@tanstack/react-query"

import { useAuth } from "../auth-context"
import { PageHeader, QueryErrorState } from "../components/shared/page-parts"
import { Alert, AlertDescription, AlertTitle } from "../components/ui/alert"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "../components/ui/empty"
import { Input } from "../components/ui/input"
import { Button } from "../components/ui/button"
import { Label } from "../components/ui/label"
import { Skeleton } from "../components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "../components/ui/table"

/**
 * Catálogo SIN sincronizado (solo lectura).
 * El backend no expone CRUD local de productos: la fuente de verdad es
 * GET /v1/companies/{id}/catalogs/productos-sin (sincronizado desde SIAT).
 * Patrón Adapter: listSinProducts devuelve el contrato real; la tabla lo muestra.
 */
export function ProductsPage() {
  const host = useDashboardHost()
  const { activeCompany } = useAuth()
  const companyId = activeCompany?.company.id ?? ""
  const [offset, setOffset] = useState(0)
  const [search, setSearch] = useState("")
  const debounced = useDebouncedValue(search.trim(), 350)

  const productsQuery = useQuery({
    queryKey: ["sin-products", companyId, debounced, offset],
    queryFn: () =>
      host.listSinProducts
        ? host.listSinProducts(companyId, debounced || undefined, 50, offset)
        : Promise.resolve({ items: [], total: 0, limit: 50, offset: 0 }),
    retry: false,
    enabled: companyId !== "",
    staleTime: 60_000,
  })

  const products = productsQuery.data?.items ?? []

  return (
    <div className="flex flex-col gap-4">
      <PageHeader
        title="Catálogo SIN"
        description="Catálogo oficial sincronizado desde el SIAT. Solo lectura."
      />

      <Alert>
        <AlertTitle>Fuente SIAT, no inventario</AlertTitle>
        <AlertDescription>
          Los códigos, actividades y unidades vienen de la sincronización
          (<span className="font-mono">POST /v1/siat/sync</span>). Tu ERP/POS los usa al emitir; este panel no vende.
        </AlertDescription>
      </Alert>

      <div className="flex max-w-md flex-col gap-1.5">
        <Label htmlFor="sin-search">Buscar en catálogo</Label>
        <Input
          id="sin-search"
          placeholder="Descripción o código…"
          value={search}
          onChange={(e) => { setSearch(e.target.value); setOffset(0) }}
        />
      </div>

      {productsQuery.isPending && (
        <div className="flex flex-col gap-2 rounded-lg border p-4">
          {[...Array(5)].map((_, i) => (
            <Skeleton key={i} className="h-8 w-full" />
          ))}
        </div>
      )}

      {productsQuery.isError && (
        <QueryErrorState
          error={productsQuery.error}
          onRetry={() => productsQuery.refetch()}
        />
      )}

      {!productsQuery.isPending &&
        !productsQuery.isError &&
        (products.length === 0 ? (
          <Empty className="rounded-lg border border-dashed">
            <EmptyHeader>
              <EmptyTitle>Sin resultados</EmptyTitle>
              <EmptyDescription>
                Sincronizá catálogos en <Link className="underline" to="/company/siat">Conexión SIAT</Link> y volvé a buscar.
              </EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <div className="overflow-x-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow className="hover:bg-transparent">
                  <TableHead className="text-muted-foreground text-xs font-medium">
                    Descripción
                  </TableHead>
                  <TableHead className="text-muted-foreground text-xs font-medium">
                    Código SIN
                  </TableHead>
                  <TableHead className="text-muted-foreground text-xs font-medium">
                    Actividad
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {products.map((p, i) => (
                  <TableRow key={p.id ?? `${p.codigo_producto_sin ?? p.codigo}-${i}`}>
                    <TableCell className="font-medium">{p.descripcion}</TableCell>
                    <TableCell className="text-muted-foreground font-mono text-xs">
                      {p.codigo_producto_sin ?? p.codigo}
                    </TableCell>
                    <TableCell className="text-muted-foreground text-xs">
                      {p.codigo_actividad ?? "—"}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        ))}
      {productsQuery.isSuccess && <nav aria-label="Paginación del catálogo SIN" className="flex flex-wrap items-center justify-between gap-3">
        <p role="status" className="text-sm text-muted-foreground">{productsQuery.data.total} resultado(s) · Página {Math.floor(offset / 50) + 1}</p>
        <div className="flex gap-2"><Button variant="outline" disabled={offset === 0 || productsQuery.isFetching} onClick={() => setOffset(Math.max(0, offset - 50))}>Anterior</Button><Button variant="outline" disabled={offset + 50 >= productsQuery.data.total || productsQuery.isFetching} onClick={() => setOffset(offset + 50)}>Siguiente</Button></div>
      </nav>}
    </div>
  )
}
