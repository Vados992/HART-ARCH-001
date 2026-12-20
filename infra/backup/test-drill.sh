#!/usr/bin/env bash
# CI only. Supply a migrated synthetic source and a fresh disposable target.
set -euo pipefail
umask 077
: "${DATABASE_URL:?Missing synthetic source}"
: "${RESTORE_DATABASE_URL:?Missing empty drill target}"
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
export BACKUP_DIR="$work/archives"
mkdir "$BACKUP_DIR"
age-keygen -o "$work/key" 2>/dev/null
age-keygen -o "$work/other" 2>/dev/null
export BACKUP_AGE_RECIPIENT
BACKUP_AGE_RECIPIENT="$(age-keygen -y "$work/key")"

reject() {
  local scenario="$1"
  shift
  if "$@" >"$work/log" 2>&1; then
    echo "Expected refusal: $scenario" >&2
    exit 1
  fi
  echo "Refused: $scenario"
}

reject "missing public recipient" env -u BACKUP_AGE_RECIPIENT bash "$here/backup.sh"
reject "invalid recipient" env BACKUP_AGE_RECIPIENT=age1invalid bash "$here/backup.sh"
# Simulate a source failure after output has started.
mkdir "$work/bin"
cat >"$work/bin/pg_dump" <<'STUB'
#!/usr/bin/env bash
if [[ "$1" == --version ]]; then exec "$DUMP_BIN" --version; fi
printf 'incomplete'
exit 1
STUB
chmod +x "$work/bin/pg_dump"
reject "partial dump" env DUMP_BIN="$(command -v pg_dump)" PATH="$work/bin:$PATH" bash "$here/backup.sh"
test -z "$(ls -A "$BACKUP_DIR")"

export BACKUP_FILE
BACKUP_FILE="$(bash "$here/backup.sh")"
test "$(head -n1 "$BACKUP_FILE")" = age-encryption.org/v1
test "$(stat -c %a "$BACKUP_FILE")" = 600
test "$(ls -A "$BACKUP_DIR" | wc -l)" = 2
restore=(bash "$here/restore-verify.sh")
reject "missing identity" env -u RESTORE_AGE_IDENTITY "${restore[@]}"
reject "wrong identity" env RESTORE_AGE_IDENTITY="$work/other" "${restore[@]}"
export RESTORE_AGE_IDENTITY="$work/key"
bad="$work/hart-bad.dump.age"
cp "$BACKUP_FILE" "$bad"
reject "missing checksum" env BACKUP_FILE="$bad" "${restore[@]}"
cp "$BACKUP_FILE.sha256" "$bad.sha256"
reject "checksum for a different file" env BACKUP_FILE="$bad" "${restore[@]}"
truncate -s -1 "$bad"
(cd "$work" && sha256sum hart-bad.dump.age >hart-bad.dump.age.sha256)
reject "truncated archive with recomputed checksum" env BACKUP_FILE="$bad" "${restore[@]}"
test "$(psql "$RESTORE_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c "SELECT to_regclass('public.backup_probe') IS NULL")" = t
"${restore[@]}"
reject "nonempty target" "${restore[@]}"
grep -q 'target is not empty' "$work/log"
test "$(psql "$RESTORE_DATABASE_URL" -XAt -v ON_ERROR_STOP=1 -c 'SELECT payload FROM public.backup_probe WHERE id=1')" = restore-verification
echo 'Encrypted backup drill passed'
