#!/usr/bin/env sh
set -eu
: "${BACKUP_DIR:=/backups}"
: "${DATABASE_URL:?DATABASE_URL is required}"
mkdir -p "$BACKUP_DIR"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
umask 077
pg_dump "$DATABASE_URL" --format=custom --no-owner --no-acl > "$BACKUP_DIR/hart-$stamp.dump.tmp"
pg_restore --list "$BACKUP_DIR/hart-$stamp.dump.tmp" >/dev/null
mv "$BACKUP_DIR/hart-$stamp.dump.tmp" "$BACKUP_DIR/hart-$stamp.dump"
find "$BACKUP_DIR" -type f -name 'hart-*.dump' -mtime +30 -delete
