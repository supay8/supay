import { useState } from "react";
import { useLocation, useNavigate } from "react-router-dom";
import { toast } from "sonner";
import { useAuth } from "../../auth-context";
import { useDashboardHost } from "../../host-context";
import { Button } from "../ui/button";
import { Input } from "../ui/input";
import { Label } from "../ui/label";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "../ui/dialog";

export function WorkspaceSwitcher() {
  const { activeCompany, companies, switchCompany, openWorkspace } = useAuth();
  const host = useDashboardHost();
  const navigate = useNavigate();
  const location = useLocation();
  const [pending, setPending] = useState(false);
  const [liveOpen, setLiveOpen] = useState(false);
  const [nit, setNit] = useState("");
  const company = activeCompany?.company;
  if (!company) return null;
  const account = company.workspace_account_id ?? company.id;

  async function select(sandbox: boolean, liveNit?: string) {
    if (!company || pending || Boolean(company.sandbox) === sandbox) return;
    const existing = companies.find(
      ({ company: c }) =>
        (c.workspace_account_id ?? c.id) === account &&
        Boolean(c.sandbox) === sandbox,
    );
    if (existing) {
      switchCompany(existing.company.id);
      if (location.pathname === "/sandbox" && !sandbox) navigate("/dashboard");
      return;
    }
    if (!sandbox && !liveNit) {
      setLiveOpen(true);
      return;
    }
    if (!host.createWorkspace) {
      toast.error(
        "La gestión de espacios no está disponible en esta conexión.",
      );
      return;
    }
    setPending(true);
    try {
      await openWorkspace(sandbox, liveNit);
      setLiveOpen(false);
      if (location.pathname === "/sandbox" && !sandbox) navigate("/setup");
    } catch (error) {
      toast.error(
        error instanceof Error ? error.message : "No se pudo abrir el espacio",
      );
    } finally {
      setPending(false);
    }
  }

  return (
    <>
      <div
        role="group"
        aria-label="Espacio de trabajo"
        className="flex shrink-0 rounded-lg border bg-surface p-0.5 text-xs"
      >
        <Button
          size="sm"
          className="h-7 px-2 text-xs"
          variant={company.sandbox ? "secondary" : "ghost"}
          aria-pressed={Boolean(company.sandbox)}
          disabled={pending}
          onClick={() => void select(true)}
        >
          Sandbox
        </Button>
        <Button
          size="sm"
          className="h-7 px-2 text-xs"
          variant={!company.sandbox ? "secondary" : "ghost"}
          aria-pressed={!company.sandbox}
          disabled={pending}
          onClick={() => void select(false)}
        >
          Real
        </Button>
      </div>
      <Dialog open={liveOpen} onOpenChange={setLiveOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Preparar operación real</DialogTitle>
            <DialogDescription>
              Crearemos un espacio separado para conectar tu empresa con SIAT.
              Tus facturas, claves y credenciales de prueba seguirán en sandbox.
            </DialogDescription>
          </DialogHeader>
          <Label htmlFor="live-workspace-nit">NIT de tu empresa</Label>
          <Input
            id="live-workspace-nit"
            value={nit}
            onChange={(e) => setNit(e.target.value)}
            inputMode="numeric"
          />
          <p className="text-sm text-muted-foreground">
            Después podrás configurar el token delegado y certificado en la
            conexión SIAT.
          </p>
          <DialogFooter>
            <Button
              disabled={pending || !/^\d+$/.test(nit.trim())}
              onClick={() => void select(false, nit.trim())}
            >
              {pending ? "Preparando…" : "Crear espacio real"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
