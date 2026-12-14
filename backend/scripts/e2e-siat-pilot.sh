#!/usr/bin/env bash
# Ejecuta TestSiatPilotEndToEnd contra el SIAT piloto sobre una base desechable.
#
# Uso: scripts/e2e-siat-pilot.sh /ruta/a/pilot.env
#   pilot.env: SIAT_NIT, SIAT_TOKEN, SIAT_CODIGO_SISTEMA, SIAT_P12_PATH,
#              SIAT_P12_PASSWORD (opcional SIAT_BASE_URL, SIAT_MODALIDAD)
# Requiere DATABASE_URL (o backend/.env) apuntando a un PostgreSQL donde se
# pueda crear y borrar una base supay_e2e_*.
set -euo pipefail
ENV_FILE=${1:?uso: $0 /ruta/a/pilot.env}
ENV_FILE=$(realpath "$ENV_FILE")
cd "$(dirname "$0")/.."
DBURL=${DATABASE_URL:-$(grep '^DATABASE_URL=' .env | cut -d= -f2-)}
BASE=${DBURL%%\?*}
BASE=${BASE%/*}
DB="supay_e2e_$(date +%s)"
psql -q "$DBURL" -c "CREATE DATABASE $DB"
trap 'psql -q "$DBURL" -c "DROP DATABASE IF EXISTS $DB WITH (FORCE)"' EXIT
SIAT_PILOT_E2E_ENV="$ENV_FILE" SIAT_PILOT_E2E_DATABASE_URL="$BASE/$DB?sslmode=disable" \
  go test ./internal/app/ -run TestSiatPilotEndToEnd -count=1 -v -timeout 10m
