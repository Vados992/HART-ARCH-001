#!/usr/bin/env bash
set -euo pipefail
umask 077

: "${BACKUP_FILE:?Set BACKUP_FILE to the encrypted .dump.age archive}"
: "${RESTORE_DATABASE_URL:?RESTORE_DATABASE_URL must point to a NEW, EMPTY verification database}"
: "${RESTORE_AGE_IDENTITY:?Set RESTORE_AGE_IDENTITY to the private recovery key file}"
for tool in age psql pg_restore sha256sum; do
  command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 127; }
done
name="$(basename -- "$BACKUP_FILE")"
[[ "$name" =~ ^hart-[a-zA-Z0-9-]+\.dump\.age$ && -f "$BACKUP_FILE" && -f "$BACKUP_FILE.sha256" ]] ||
  { echo "Expected encrypted archive and checksum" >&2; exit 1; }
[[ -f "$RESTORE_AGE_IDENTITY" && -r "$RESTORE_AGE_IDENTITY" ]] ||
  { echo "Missing recovery identity file" >&2; exit 1; }

# Keep both passes on the same private ciphertext snapshot. Never use a
# filename supplied by the checksum file, or materialize a plaintext dump.
stage="$(mktemp -d)"
trap 'rm -rf -- "$stage"' EXIT
cp -- "$BACKUP_FILE" "$stage/$name"
(cd "$stage" && sha256sum "$name") | cmp -s - "$BACKUP_FILE.sha256" ||
  { echo "Archive checksum mismatch" >&2; exit 1; }
decrypt() { age --decrypt -i "$RESTORE_AGE_IDENTITY" "$stage/$name"; }
# Verify the entire encrypted stream before giving any SQL to PostgreSQL.
decrypt >/dev/null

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
decrypt | pg_restore --format=custom --exit-on-error --single-transaction --dbname="$RESTORE_DATABASE_URL"

required_tables=("public.hart_schema_migrations" "public.audit_events" "authz.identities" "public.support_cases" "authz.release_log" "authz.short_proofs")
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
-- Quarantine restored releases and invalidate all open manual proof codes.
INSERT INTO authz.release_log(tenant,release_id,decision)
 SELECT DISTINCT tenant,release_id,'stop' FROM authz.release_log
 ON CONFLICT(tenant,release_id,decision) DO NOTHING;
DELETE FROM authz.short_proofs;
DO $$
BEGIN
 IF EXISTS(SELECT FROM authz.release_log WHERE authz.live_allowed(tenant,release_id::text))
 OR has_table_privilege('hart_runtime','authz.release_log','INSERT,UPDATE,DELETE,TRUNCATE')
 OR has_any_column_privilege('hart_runtime','authz.security_signoff','INSERT')
 OR has_any_column_privilege('hart_runtime','authz.owner_signoff','INSERT')
 THEN RAISE EXCEPTION 'Release quarantine failed'; END IF;
 IF NOT (has_table_privilege('hart_runtime','public.support_cases','SELECT')
   AND has_column_privilege('hart_runtime','public.support_cases','status','UPDATE')
   AND has_table_privilege('hart_runtime','public.audit_events','INSERT')
   AND has_table_privilege('hart_analytics','analytics.tenant_aggregate_metrics','INSERT')
   AND has_table_privilege('hart_runtime','public.case_events','SELECT')
   AND has_table_privilege('hart_runtime','public.case_documents','SELECT'))
   OR has_table_privilege('hart_runtime','public.audit_events','DELETE,UPDATE,SELECT')
   OR EXISTS(SELECT FROM pg_roles WHERE rolname IN ('hart_runtime','hart_analytics') AND (rolsuper OR rolbypassrls))
   OR has_table_privilege('hart_runtime','clinical.records','SELECT')
   OR has_table_privilege('hart_runtime','psychological.records','SELECT')
   OR has_table_privilege('hart_runtime','authz.care_routes','INSERT,UPDATE,DELETE')
   OR has_table_privilege('hart_analytics','authz.phones','SELECT')
   OR (SELECT count(*) FROM pg_class WHERE oid IN ('clinical.visits'::regclass,'psychological.visits'::regclass,
        'authz.care_routes'::regclass,'authz.phones'::regclass,'authz.push_jobs'::regclass,
        'analytics.tenant_aggregate_metrics'::regclass) AND relrowsecurity AND relforcerowsecurity) <> 6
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
