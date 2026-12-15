# Guía de contribución

Gracias por querer mejorar Supay. Antes de empezar, lea la [licencia](./LICENSE.md): las contribuciones se publican bajo sus mismos términos.

## Estructura

| Carpeta | Contenido |
|---|---|
| `backend/` | API en Go (arquitectura hexagonal; ver `backend/docs/architecture.md`) |
| `packages/dashboard/` | Panel React (`@supay/dashboard`) |
| `frontend/` | Host del panel (Vite + nginx) |
| `docs/` | Despliegue self-hosted |

## Entorno local

Requisitos: Go (versión de `backend/go.mod`), Node 22, pnpm 11, Docker y PostgreSQL 16.

```bash
# Todo en contenedores
cp backend/.env.example backend/.env      # complete los secretos
docker compose --profile selfhosted up --build

# Desarrollo manual
cd backend && go run ./cmd/server         # o `air`
pnpm install && pnpm dev                  # panel
```

En Docker, `STORAGE_PATH` se fija a `/app/storage` (bind mount `./storage`). Fuera de Docker, apunte `STORAGE_PATH` a una carpeta de su máquina.

## Antes de abrir un PR

Backend:

```bash
cd backend
go vet ./...
go test -race ./...
golangci-lint run        # valida la dirección de dependencias entre capas
```

Frontend (desde la raíz):

```bash
pnpm typecheck && pnpm lint && pnpm test && pnpm build
```

El CI (`.github/workflows/ci.yml`) ejecuta lo mismo y construye las imágenes de Docker.

## Reglas del proyecto

- **El dominio no importa `go-siat` ni adaptadores.** La única frontera con el SIAT es el puerto `FiscalService`; `golangci-lint` lo comprueba.
- **Toda consulta filtra por empresa.** Nunca mezcle datos entre tenants.
- **Errores accionables.** Un error de configuración debe devolver una causa y una acción claras, no un `500 INTERNAL` genérico (ver `backend/docs/error-contract.md`).
- **Sin secretos en el repo.** No suba `.env`, certificados, XML reales ni identificadores fiscales de clientes.
- Agregue tests junto con el cambio; para el SIAT use el `sandbox` determinístico en vez de credenciales reales.
- Use mensajes de commit al estilo Conventional Commits (`feat(backend): ...`, `fix(dashboard): ...`).

## Reportar errores

Para rechazos del SIAT use la plantilla de issue **siat-rejection**. Para vulnerabilidades siga [SECURITY.md](./SECURITY.md); no las publique como issue.
