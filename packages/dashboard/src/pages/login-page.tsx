import { SupayIcon } from "../components/logo";
import React, { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useAuth } from "../auth-context";
import { HostError } from "../host";
import { Eye, EyeOff } from "lucide-react";
import { useTheme } from "../components/theme-provider";
import { useDashboardExtensions } from "../dashboard-context";

export default function LoginPage() {
  const { login } = useAuth();
  const [searchParams] = useSearchParams();
  const expired = searchParams.get("expired") === "1";
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [showPassword, setShowPassword] = useState(false);
  const { theme } = useTheme();
  const { branding } = useDashboardExtensions().config;
  const currentTheme = theme === "dark" ? "dark" : "light";
  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setIsLoading(true);
    try {
      await login(email.trim().toLowerCase(), password);
    } catch (err) {
      if (err instanceof HostError && err.status === 401) {
        setError("Correo o contraseña incorrectos.");
      } else if (err instanceof Error) {
        setError(err.message || "No se pudo iniciar sesión. Intenta de nuevo.");
      } else {
        setError("No se pudo iniciar sesión. Intenta de nuevo.");
      }
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center bg-background px-4 relative overflow-hidden">
      {/* Fondo de patrón de rejilla sutil opcional (estilo infraestructura) */}
      <div
        className="absolute inset-0 opacity-[0.03] dark:opacity-[0.05] pointer-events-none"
        style={{
          backgroundImage: `radial-gradient(var(--text) 1px, transparent 1px)`,
          backgroundSize: "24px 24px",
        }}
      />

      <div className="w-full max-w-sm relative z-10">
        {/* Encabezado / Logo marca */}
        <div className="flex flex-col items-center mb-8">
          {branding?.logo ?? (
            <SupayIcon
              theme={currentTheme}
              size={50}
              className="shrink-0 text-primary"
            />
          )}
          <h1 className="text-xl font-medium tracking-tight text-foreground">
            Acceder a {branding?.title ?? "Supay"}
          </h1>
          <p className="text-sm text-muted-foreground mt-1">
            {branding?.tagline ?? "Infraestructura fiscal para Bolivia"}
          </p>
        </div>

        {/* Tarjeta de Formulario */}
        <div className="bg-card border border-border rounded-xl p-6 shadow-sm">
          <form onSubmit={handleSubmit} className="space-y-4">
            {expired && !error && (
              <p className="text-sm text-warning">
                Tu sesión expiró. Ingresá de nuevo.
              </p>
            )}
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
            {/* Campo Email */}
            <div className="space-y-1.5">
              <label
                htmlFor="email"
                className="block text-xs font-medium text-muted-foreground"
              >
                Correo electrónico
              </label>
              <input
                id="email"
                type="email"
                autoComplete="username"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="ingeniero@empresa.com"
                className="w-full h-10 px-3 bg-background border border-input rounded-md text-sm text-foreground placeholder:text-muted-foreground/50 focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary transition-colors"
              />
            </div>

            {/* Campo Contraseña */}
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <label
                  htmlFor="password"
                  className="block text-xs font-medium text-muted-foreground"
                >
                  Contraseña
                </label>
              </div>
              <div className="relative">
                <input
                  id="password"
                  autoComplete="current-password"
                  type={showPassword ? "text" : "password"}
                  required
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••••••"
                  className="w-full h-10 px-3 bg-background border border-input rounded-md text-sm text-foreground placeholder:text-muted-foreground/50 focus:outline-none focus:border-primary focus:ring-1 focus:ring-primary transition-colors"
                />
                <button
                  type="button"
                  aria-label={
                    showPassword ? "Ocultar contraseña" : "Mostrar contraseña"
                  }
                  aria-pressed={showPassword}
                  className="cursor-pointer absolute right-3 top-1/2 -translate-y-1/2"
                  onClick={() => setShowPassword(!showPassword)}
                >
                  {showPassword ? (
                    <EyeOff className="w-4 h-4 text-muted-foreground" />
                  ) : (
                    <Eye className="w-4 h-4 text-muted-foreground" />
                  )}
                </button>
              </div>
            </div>

            {/* Botón de acción principal */}
            <button
              type="submit"
              disabled={isLoading}
              className="w-full mt-2 h-10 bg-primary text-primary-foreground font-medium rounded-md hover:bg-primary-hover active:scale-[0.99] transition-all flex items-center justify-center text-sm shadow-sm disabled:opacity-50 disabled:pointer-events-none cursor-pointer"
            >
              {isLoading ? (
                <span className="inline-block w-4 h-4 border-2 border-primary-foreground border-t-transparent rounded-full animate-spin" />
              ) : (
                "Iniciar sesión"
              )}
            </button>
          </form>
        </div>

        {/* Footer discreto */}
        <div className="text-center mt-6">
          <p className="text-xs text-muted-foreground">
            ¿No tienes cuenta?{" "}
            <Link
              to="/signup"
              className="text-foreground hover:underline underline-offset-4"
            >
              Crear cuenta ahora
            </Link>
          </p>
        </div>
      </div>
    </div>
  );
}
