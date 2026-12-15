#!/usr/bin/env bash
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is required}"
: "${BACKUP_DIR:?BACKUP_DIR is required}"

command -v pg_dump >/dev/null 2>&1 || { echo "pg_dump is required" >&2; exit 127; }
command -v pg_restore >/dev/null 2>&1 || { echo "pg_restore is required" >&2; exit 127; }
command -v sha256sum >/dev/null 2>&1 || { echo "sha256sum is required" >&2; exit 127; }

umask 077
mkdir -p "$BACKUP_DIR"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
base="$BACKUP_DIR/hart-$stamp"
tmp_dump="$(mktemp "$BACKUP_DIR/.hart-$stamp.XXXXXX.tmp")"
tmp_sum="$(mktemp "$BACKUP_DIR/.hart-$stamp.XXXXXX.sha256.tmp")"
trap 'rm -f "$tmp_dump" "$tmp_sum"' EXIT

pg_dump --format=custom --no-owner --no-acl --file="$tmp_dump" "$DATABASE_URL"
pg_restore --list "$tmp_dump" >/dev/null

mv "$tmp_dump" "$base.dump"
(
  cd "$BACKUP_DIR"
  sha256sum "$(basename "$base.dump")" > "$tmp_sum"
)
mv "$tmp_sum" "$base.dump.sha256"
trap - EXIT

find "$BACKUP_DIR" -type f -name 'hart-*.dump' -mtime +30 -delete
find "$BACKUP_DIR" -type f -name 'hart-*.dump.sha256' -mtime +30 -delete
printf 'Backup created and archive-validated: %s.dump\n' "$base"
