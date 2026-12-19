#!/usr/bin/env bash
set -euo pipefail
: "${HART_ANALYTICS_PASSWORD:?HART_ANALYTICS_PASSWORD is required}"
psql --set=ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" --set=analytics_password="$HART_ANALYTICS_PASSWORD" <<'SQL'
CREATE ROLE hart_analytics
  LOGIN
  PASSWORD :'analytics_password'
  NOSUPERUSER
  NOCREATEDB
  NOCREATEROLE
  NOINHERIT
  NOBYPASSRLS;
GRANT CONNECT ON DATABASE hart TO hart_analytics;
SQL
