#!/bin/sh
set -eu
# Run on every deployment, including databases with an existing pgdata volume.
# psql quotes the password as an SQL literal; no SQL string interpolation.
psql --no-psqlrc --set=ON_ERROR_STOP=1 <<'SQL'
\getenv monitor_password DD_POSTGRES_PASSWORD
SELECT 'CREATE ROLE datadog LOGIN' WHERE NOT EXISTS (
  SELECT 1 FROM pg_roles WHERE rolname = 'datadog'
) \gexec
ALTER ROLE datadog WITH LOGIN PASSWORD :'monitor_password';
GRANT pg_monitor TO datadog;
SELECT format('GRANT CONNECT ON DATABASE %I TO datadog', current_database()) \gexec
SQL
