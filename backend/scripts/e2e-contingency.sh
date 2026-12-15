#!/usr/bin/env bash
# Ejecuta TestContingencyAutomaticEndToEnd (contingencia automática con el SIN
# simulado lento/caído) sobre una base PostgreSQL desechable.
#
# Uso: scripts/e2e-contingency.sh [SIAT_EMISSION_TIMEOUT]   (por defecto 6s)
# Requiere DATABASE_URL (o backend/.env) apuntando a un PostgreSQL donde se
# pueda crear y borrar una base supay_contingency_e2e_*.
set -euo pipefail
cd "$(dirname "$0")/.."
DBURL=${DATABASE_URL:-$(grep '^DATABASE_URL=' .env | cut -d= -f2-)}
BASE=${DBURL%%\?*}
BASE=${BASE%/*}
DB="supay_contingency_e2e_$(date +%s)"
psql -q "$DBURL" -c "CREATE DATABASE $DB"
trap 'psql -q "$DBURL" -c "DROP DATABASE IF EXISTS $DB WITH (FORCE)"' EXIT
CONTINGENCY_E2E_EMISSION_TIMEOUT="${1:-6s}" CONTINGENCY_E2E_DATABASE_URL="$BASE/$DB?sslmode=disable" \
  go test ./internal/app/ -run TestContingencyAutomaticEndToEnd -count=1 -v -timeout 5m
