# HART technical verification and local runbook

## Scope and safety status

This repository is a development foundation, not an approved production or clinical system. Use synthetic data only. Do not connect real veteran, medical, psychological, legal, or identity data until the production gates in the root README have been independently completed.

## Reproducible backend checks

Requirements: Go 1.23, PostgreSQL 16, and the PostgreSQL client tools.

```bash
gofmt -w ./cmd ./internal
go vet ./...
go test -race -count=1 ./...
go build ./cmd/hart-api
go build ./cmd/hart-migrate
go build ./cmd/hart-analytics
go build ./cmd/hart-sla
```

For PostgreSQL integration and RLS tests, configure all three connections to one disposable database.

- `HART_ANALYTICS_DATABASE_URL` for the separate restricted analytics login.
- `HART_TEST_DATABASE_URL`: migration/test connection with schema-owner privileges.
- `HART_RUNTIME_DATABASE_URL`: restricted application role with no superuser, role-creation, database-creation, or RLS-bypass privileges.

The integration tests are skipped when these variables are absent. A plain `go test ./...` without them does not prove PostgreSQL migrations or RLS behavior.

## Local Docker Compose

1. Copy the example environment file: `cp .env.example .env`.
2. Replace the three password placeholders in `.env` with unique random development-only values. Compose reads these values from `.env`; do not edit `compose.yaml` to insert secrets.
3. Start PostgreSQL and API: `docker compose up --build`.
4. Check `curl -fsS http://localhost:8080/healthz` and `curl -fsS http://localhost:8080/readyz`.
5. Protected endpoints remain unavailable until a valid RFC 7662 introspection service and server-side identity mapping are configured.

The Compose file builds and starts the non-root API container and PostgreSQL only. The web client is a separate Vite application and is not included in this Compose stack. Both clients use npm ci with committed dependency locks.

## Backup and restore verification

Use matching PostgreSQL 16 clients, Bash, GNU coreutils, cmp, and age with native public recipients. Use a private staging directory and protected libpq credentials. Avoid passwords in command arguments. Give the backup host only a verified public recipient. Keep the recovery identity outside the repository, archive storage and backup host. Provision it separately on the isolated recovery host with owner-only permissions. Never print it in job logs.

On the backup host, supply DATABASE_URL, BACKUP_DIR and BACKUP_AGE_RECIPIENT. For synthetic drills only, the [test script](../infra/backup/test-drill.sh) creates short-lived test keys. It requires the synthetic backup_probe fixture in the CI workflow.

```bash
bash infra/backup/backup.sh
```

The script returns the encrypted .dump.age path on stdout. Transfer that file and its .sha256 sidecar together without renaming them. pg_dump streams directly into age. The backup job cannot test decryption. Schedule independent recovery and alert on missed backups or missed drills. The local 30-day cleanup covers only new encrypted pairs. Before switching jobs, inventory and separately secure existing plaintext archives under the operator's retention policy. The new restore script rejects legacy plaintext.

On the isolated recovery host, use only a trusted archive with separately verified provenance. Anyone with the public recipient can create a new encrypted file with its own checksum. The checksum detects corruption, not the sender's identity. Pre-provision source roles and use a NEW, EMPTY disposable database with an account authorized to assign owners. This procedure executes SQL from the dump. Never target a live service.

```bash
BACKUP_FILE='/mnt/recovery/hart-YYYYMMDDTHHMMSSZ-RANDOM.dump.age' \
RESTORE_AGE_IDENTITY='/run/secrets/hart-restore.agekey' \
RESTORE_DATABASE_URL='postgresql://restore@localhost/hart_restore' \
bash infra/backup/restore-verify.sh
```

Allow enough temporary space for a private copy of the ciphertext. The script compares the exact checksum record and checks full decryption before contacting PostgreSQL. It rejects a populated target, restores with a single transaction, then checks tables, the migration ledger, grants and selected forced RLS policies. If a post-restore check fails, quarantine the target and retry on a new one. Test the application, document keys and audit trail before acceptance. Logical snapshots alone do not provide point-in-time recovery.

## CI gates

The HART CI workflow runs Go formatting checks, vet, race-enabled unit tests, PostgreSQL integration tests, and builds all four Go binaries. A separate job creates a backup and restores it into an isolated empty database, then checks a known data row.

CI success is evidence for the tested commit and tested environment only. It is not a penetration test, legal/privacy assessment, clinical safety review, external audit, or production-readiness approval.

## Local frontend (development only)

Configure the public VITE_OIDC_* variables in the web client environment. Run npm ci and npm run build in web/, then npm ci and npm run typecheck in mobile/. See [pilot operating notes](PILOT_CORE.md) for additional configuration.

## Remaining production controls

- External independent penetration test and threat-model review.
- End-to-end authorization review of every endpoint, role, purpose, assignment, and RLS policy.
- Verify the MFA assertion with the approved identity provider and implement fresh step-up for sensitive operations.
- External immutable audit sink and tested retention/deletion policy.
- Encrypted off-site backups, access separation, defined RPO/RTO, scheduled restore drills, and alerting.
- Secrets manager/KMS, key rotation, incident response, monitoring, on-call ownership, and operational runbooks.
- Privacy impact assessment and legal basis before any real personal or special-category data is processed.
