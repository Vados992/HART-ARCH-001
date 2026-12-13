#!/usr/bin/env bash
set -euo pipefail
: "${HART_RUNTIME_PASSWORD:?HART_RUNTIME_PASSWORD is required}"
psql --set=ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" --set=runtime_password="$HART_RUNTIME_PASSWORD" <<'SQL'
CREATE ROLE hart_runtime
  LOGIN
  PASSWORD :'runtime_password'
  NOSUPERUSER
  NOCREATEDB
  NOCREATEROLE
  NOINHERIT
  NOBYPASSRLS;
GRANT CONNECT ON DATABASE hart TO hart_runtime;
SQL
