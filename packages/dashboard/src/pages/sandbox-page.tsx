import { useState } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery } from "@tanstack/react-query";
import { toast } from "sonner";
import { useAuth } from "../auth-context";
import { useDashboardHost } from "../host-context";
import { PageHeader } from "../components/shared/page-parts";
import { Button } from "../components/ui/button";
import { Label } from "../components/ui/label";
import type { Company } from "../lib/types";

export function SandboxPage() {
  const host = useDashboardHost();
  const { activeCompany, refreshCompanies, openWorkspace } = useAuth();
  const company = activeCompany?.company;
  const id = company?.id ?? "";
  const [posId, setPosId] = useState("");
  const [scenario, setScenario] = useState<
    NonNullable<Company["sandbox_scenario"]>
  >(company?.sandbox_scenario || "accepted");
  const [failure, setFailure] = useState("");
  const pos = useQuery({
    queryKey: ["point-of-sales", id],
    queryFn: () => host.listPointsOfSale(id),
    enabled: Boolean(company?.sandbox),
  });
  const selectedPos = posId || pos.data?.items?.[0]?.id || "";
  const prepare = useMutation({
    mutationFn: async () => {
      const branches = await host.listBranches(id);
      let branch = branches.items.find((b) => b.codigo_sucursal === 0);
      if (!branch)
        branch = await host.createBranch({
          company_id: id,
          codigo_sucursal: 0,
          name: "Casa matriz de prueba",
          address: company?.direccion,
        });
      const points = await host.listPointsOfSale(id);
      let point = points.items.find((p) => p.branch_id === branch.id);
      if (!point)
        point = await host.createPointOfSale({
          branch_id: branch.id,
          name: "Caja de prueba",
          description: "Integración sandbox",
          tipo_punto_venta: 2,
        });
      await host.setupPointOfSale(point.id);
      return point.id;
    },
    onSuccess: async (point) => {
      setPosId(point);
      setFailure("");
      await pos.refetch();
      toast.success("Sandbox listo para integrar");
    },
    onError: (error) =>
      setFailure(
        error instanceof Error
          ? error.message
          : "No se pudo preparar el sandbox",
      ),
  });
  const saveScenario = useMutation({
    mutationFn: () => host.updateCompany(id, { sandbox_scenario: scenario }),
    onSuccess: async () => {
      await refreshCompanies();
      toast.success("Escenario actualizado");
    },
    onError: (error) =>
      setFailure(
        error instanceof Error
          ? error.message
          : "No se pudo guardar el escenario",
      ),
  });
  const base = host.getAPIBaseUrl?.() ?? window.location.origin;
  const payload = {
    posId: selectedPos || "TU_POS_ID",
    sector: "1",
    customer: {
      documentType: "ci",
      documentNumber: "1234567",
      name: "Cliente de prueba",
    },
    items: [
      {
        description: "Producto de prueba",
        quantity: 1,
        price: 100,
        sku: "DEMO-001",
        codigoProductoSin: 5113100,
        codigoActividad: "101010",
        unidadMedida: 58,
      },
    ],
    payment: { methodCode: 1, currencyCode: 1, exchangeRate: 1 },
  };
  const example = `curl '${base.replace(/\/$/, "").replace(/\/v1$/, "")}/v1/invoices/emit' \\\n  -H 'X-API-Key: TU_CLAVE_SUP_TEST' \\\n  -H 'Content-Type: application/json' \\\n  -d '${JSON.stringify(payload, null, 2)}'`;

  if (!company?.sandbox)
    return (
      <div className="mx-auto max-w-3xl space-y-6">
        <PageHeader
          title="Tu espacio de pruebas"
          description="Integra y prueba sin afectar la operación real."
        />
        <section className="rounded-xl border p-6">
          <h2 className="text-lg font-medium">
            Prueba antes de conectar con SIAT
          </h2>
          <p className="my-4 text-sm text-muted-foreground">
            El sandbox tiene sus propias claves, facturas, clientes y
            credenciales simuladas. Puedes regresar a tu espacio real cuando
            quieras.
          </p>
          <Button
            onClick={() =>
              void openWorkspace(true).catch((error) =>
                toast.error(String(error)),
              )
            }
          >
            Abrir sandbox
          </Button>
        </section>
      </div>
    );

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 pb-10">
      <PageHeader
        title="Sandbox"
        description="Integra sin NIT, token SIAT ni certificado digital. Todo lo que hagas aquí usa datos de prueba."
      />
      <div
        role="status"
        className="rounded-lg border border-amber-400/40 bg-amber-400/10 p-4 text-sm"
      >
        Estás en un espacio aislado. Las facturas y firmas son simuladas y no
        tienen validez fiscal.
      </div>
      {failure && (
        <p
          role="alert"
          className="whitespace-pre-wrap rounded-lg border border-destructive p-4 text-sm text-destructive"
        >
          {failure}
        </p>
      )}
      <section className="space-y-4 rounded-xl border bg-card p-6">
        <h2 className="text-lg font-medium">1. Prepara tu integración</h2>
        <p className="text-sm text-muted-foreground">
          Creamos una sucursal y un punto de venta de prueba, obtenemos
          CUIS/CUFD simulados y cargamos catálogos de ejemplo. Puedes repetir
          este paso.
        </p>
        <Button
          disabled={prepare.isPending || pos.isPending}
          onClick={() => prepare.mutate()}
        >
          {prepare.isPending ? "Preparando…" : "Preparar datos de prueba"}
        </Button>
        {selectedPos && (
          <p className="break-all text-sm">
            Punto de venta: <code>{selectedPos}</code>
          </p>
        )}
        <Link
          to="/company/api-keys"
          className="block text-sm underline underline-offset-4"
        >
          Crear o administrar claves sup_test_
        </Link>
      </section>
      <section className="space-y-4 rounded-xl border bg-card p-6">
        <h2 className="text-lg font-medium">2. Prueba respuestas y errores</h2>
        <Label htmlFor="sandbox-scenario">
          Respuesta para las próximas emisiones
        </Label>
        <select
          id="sandbox-scenario"
          value={scenario}
          onChange={(e) => setScenario(e.target.value as typeof scenario)}
          className="h-10 w-full rounded-md border bg-background px-3 text-sm"
        >
          <option value="accepted">Aceptada</option>
          <option value="rejected">Rechazada por el servicio fiscal</option>
          <option value="unavailable">Servicio no disponible</option>
        </select>
        <p className="text-sm text-muted-foreground">
          Se guarda solo en este sandbox. Las consultas y anulaciones conservan
          el estado de cada factura.
        </p>
        <Button
          disabled={saveScenario.isPending}
          variant="outline"
          onClick={() => saveScenario.mutate()}
        >
          Guardar escenario
        </Button>
      </section>
      <section className="space-y-4 rounded-xl border bg-card p-6">
        <h2 className="text-lg font-medium">3. Envía tu primera factura</h2>
        <p className="text-sm text-muted-foreground">
          Usa tu clave de prueba en la misma API que utilizarás para operar con
          SIAT.
        </p>
        <pre className="overflow-x-auto rounded-lg bg-muted p-4 text-xs leading-relaxed">
          <code>{example}</code>
        </pre>
        <Button
          variant="outline"
          onClick={() =>
            void navigator.clipboard
              .writeText(example)
              .then(() => toast.success("Ejemplo copiado"))
              .catch(() => toast.error("No se pudo copiar"))
          }
        >
          Copiar ejemplo
        </Button>
        <Link
          to="/invoices"
          className="ml-4 text-sm underline underline-offset-4"
        >
          Ver facturas de prueba
        </Link>
      </section>
      <p className="text-sm text-muted-foreground">
        Para operar con SIAT, selecciona «Real» en el encabezado y completa tus
        datos fiscales. Este sandbox seguirá disponible con su historial y sus
        claves.
      </p>
    </div>
  );
}
