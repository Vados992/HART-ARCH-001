#!/usr/bin/env bash
set -euo pipefail
umask 077

: "${DATABASE_URL:?DATABASE_URL is required}"
: "${BACKUP_DIR:?BACKUP_DIR is required}"
: "${BACKUP_AGE_RECIPIENT:?Set the public age recipient, never the recovery identity}"
[[ "$BACKUP_AGE_RECIPIENT" == age1* ]] || { echo "Expected a native age public recipient" >&2; exit 1; }
for tool in age psql pg_dump sha256sum; do
  command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 127; }
done

server_major="$(psql "$DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c "SELECT current_setting('server_version_num')::int / 10000")"
[[ "$(pg_dump --version | awk '{print $3}' | cut -d. -f1)" == "$server_major" ]] || { echo "Use pg_dump matching server major version $server_major" >&2; exit 1; }
mkdir -p -- "$BACKUP_DIR"
BACKUP_DIR="$(cd -- "$BACKUP_DIR" && pwd)"
stage="$(mktemp -d "$BACKUP_DIR/.hart-XXXXXXXX")"
trap 'rm -rf -- "$stage"' EXIT
name="hart-$(date -u +%Y%m%dT%H%M%SZ)-${stage##*-}.dump.age"

# Only ciphertext reaches storage. pipefail also catches a failed pg_dump
# even when age successfully encrypts its partial output.
pg_dump --format=custom "$DATABASE_URL" | age --encrypt -r "$BACKUP_AGE_RECIPIENT" >"$stage/$name"
(cd "$stage" && sha256sum "$name" >"$name.sha256")
mv -- "$stage/$name" "$BACKUP_DIR/$name"
mv -- "$stage/$name.sha256" "$BACKUP_DIR/$name.sha256"

# Retain historical plaintext archives for a separate, operator-led migration.
find "$BACKUP_DIR" -maxdepth 1 -type f \( -name 'hart-*.dump.age' -o -name 'hart-*.dump.age.sha256' \) -mtime +30 -delete
printf '%s\n' "$BACKUP_DIR/$name"
