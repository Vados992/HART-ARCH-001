#!/usr/bin/env bash
set -euo pipefail
: "\${DATABASE_URL:?DATABASE_URL is required}"
: "\${BACKUP_DIR:?BACKUP_DIR is required}"
mkdir -p "$BACKUP_DIR"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
umask 077
pg_dump --format=custom --no-owner --no-acl "$DATABASE_URL" > "$BACKUP_DIR/hart-$stamp.dump"
sha256sum "$BACKUP_DIR/hart-$stamp.dump" > "$BACKUP_DIR/hart-$stamp.dump.sha256"
find "$BACKUP_DIR" -type f -name 'hart-*.dump' -mtime +30 -delete
find "$BACKUP_DIR" -type f -name 'hart-*.dump.sha256' -mtime +30 -delete
