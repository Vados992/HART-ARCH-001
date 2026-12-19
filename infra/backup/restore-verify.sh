#!/usr/bin/env bash
set -euo pipefail

: "${BACKUP_FILE:?BACKUP_FILE must point to a custom-format pg_dump archive}"
: "${RESTORE_DATABASE_URL:?RESTORE_DATABASE_URL must point to a NEW, EMPTY verification database}"

command -v pg_restore >/dev/null 2>&1 || { echo "pg_restore is required" >&2; exit 127; }
command -v psql >/dev/null 2>&1 || { echo "psql is required" >&2; exit 127; }
[[ -f "$BACKUP_FILE" ]] || { echo "Backup file not found: $BACKUP_FILE" >&2; exit 1; }

if [[ -f "$BACKUP_FILE.sha256" ]]; then
  (cd "$(dirname "$BACKUP_FILE")" && sha256sum --check "$(basename "$BACKUP_FILE").sha256")
else
  echo "Checksum sidecar is missing; refusing restore verification" >&2
  exit 1
fi

pg_restore --list "$BACKUP_FILE" >/dev/null

existing_objects="$(psql "$RESTORE_DATABASE_URL" -X -A -t -v ON_ERROR_STOP=1 -c "
SELECT count(*)
FROM pg_class c
JOIN pg_namespace n ON n.oid=c.relnamespace
WHERE n.nspname NOT IN ('pg_catalog','information_schema')
  AND n.nspname NOT LIKE 'pg_toast%'
  AND c.relkind IN ('r','p','v','m','S','f');
")"
if [[ "$existing_objects" != "0" ]]; then
  echo "Restore target is not empty ($existing_objects user objects found); refusing to overwrite it" >&2
  exit 1
fi

major="$(psql "$RESTORE_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c "SELECT current_setting('server_version_num')::int / 10000")"
[[ "$(pg_restore --version | awk '{print $3}' | cut -d. -f1)" == "$major" ]] || { echo "Use pg_restore matching target major version" >&2; exit 1; }
pg_restore --exit-on-error --single-transaction --dbname="$RESTORE_DATABASE_URL" "$BACKUP_FILE"

required_tables=("public.hart_schema_migrations" "public.audit_events" "authz.identities" "public.support_cases")
for table in "${required_tables[@]}"; do
  found="$(psql "$RESTORE_DATABASE_URL" -X -A -t -v ON_ERROR_STOP=1 -c "SELECT to_regclass('$table') IS NOT NULL;")"
  [[ "$found" == "t" ]] || { echo "Restore verification failed: missing $table" >&2; exit 1; }
done

migration_count="$(psql "$RESTORE_DATABASE_URL" -X -A -t -v ON_ERROR_STOP=1 -c 'SELECT count(*) FROM public.hart_schema_migrations;')"
[[ "$migration_count" =~ ^[0-9]+$ && "$migration_count" -gt 0 ]] || {
  echo "Restore verification failed: migration ledger is empty" >&2
  exit 1
}
psql "$RESTORE_DATABASE_URL" -X -v ON_ERROR_STOP=1 <<'SQL'
DO $$
BEGIN
 IF NOT (has_table_privilege('hart_runtime','public.support_cases','SELECT')
   AND has_column_privilege('hart_runtime','public.support_cases','status','UPDATE')
   AND has_table_privilege('hart_runtime','public.audit_events','INSERT')
   AND has_table_privilege('hart_analytics','analytics.tenant_aggregate_metrics','INSERT')
   AND has_table_privilege('hart_runtime','public.case_events','SELECT')
   AND has_table_privilege('hart_runtime','public.case_documents','SELECT'))
   OR has_table_privilege('hart_runtime','public.audit_events','DELETE,UPDATE,SELECT')
   OR EXISTS(SELECT FROM pg_roles WHERE rolname IN ('hart_runtime','hart_analytics') AND (rolsuper OR rolbypassrls))
   OR (SELECT count(*) FROM pg_class WHERE oid IN ('public.case_documents'::regclass,'public.case_events'::regclass,'public.support_cases'::regclass,'public.audit_events'::regclass) AND relrowsecurity AND relforcerowsecurity) <> 4
 THEN RAISE EXCEPTION 'Invalid runtime permissions or RLS after restore'; END IF;
END $$;
BEGIN;
SET LOCAL ROLE hart_runtime;
SELECT id FROM public.support_cases LIMIT 0;
SELECT user_id FROM authz.identities LIMIT 0;
ROLLBACK;
SQL
printf 'Restore verification passed: %s migrations restored into the isolated target.\n' "$migration_count"
