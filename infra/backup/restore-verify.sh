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

pg_restore --exit-on-error --no-owner --no-acl --dbname="$RESTORE_DATABASE_URL" "$BACKUP_FILE"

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
printf 'Restore verification passed: %s migrations restored into the isolated target.\n' "$migration_count"
