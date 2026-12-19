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

Create a custom-format backup:

```bash
DATABASE_URL='postgres://...' BACKUP_DIR='./backups' bash infra/backup/backup.sh
```

Use matching PostgreSQL 16 clients. Preserve ownership and ACLs. Pre-provision source roles on the isolated target and restore as an account authorized to assign those owners. Restore verification requires a NEW, EMPTY, isolated PostgreSQL database. The script refuses a target containing user objects; it does not drop schemas or overwrite an existing database.

```bash
BACKUP_FILE='./backups/hart-YYYYMMDDTHHMMSSZ.dump' \
RESTORE_DATABASE_URL='postgres://.../hart_restore' \
bash infra/backup/restore-verify.sh
```

The verification checks the checksum sidecar, archive readability, actual restore completion, required tables, and a non-empty migration ledger. Never point this procedure at a production database.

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
