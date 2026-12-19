# PostgreSQL role separation and deployment

## Runtime and migration identities

HART uses separate runtime, analytics and migration database identities:

- `hart_runtime`: the API connection. It must be `NOSUPERUSER`, `NOBYPASSRLS`, and must not own protected tables. Migration 006 grants only the operations currently required by the API.
- hart_analytics: a separate non-superuser workload login. It can read approved tenant-scoped case aggregates and refresh only the aggregate metrics table. It must not own protected tables or have BYPASSRLS.
- Migration owner: a separate deployment identity that owns the schemas/tables and applies versioned migrations. It must not be exposed to the API process.

The local Compose bootstrap uses `hart_migrator` as the PostgreSQL initialization user for convenience. This local bootstrap user is privileged and is **not** a production role template. In production, provision a dedicated non-superuser migration owner with schema ownership and the minimum DDL privileges required by the migration set.

## Local development

`compose.yaml` creates a local-only `hart_runtime` login through `infra/db/init/01-runtime-role.sh`. The API uses the runtime URL; the migration command uses the migration URL.

```bash
cp .env.example .env
docker compose up --build
```

The local credentials in the example file are development-only and must be replaced outside a disposable local environment.

## Production deployment sequence

1. Provision the database, schema owner, runtime login, and grants through the managed database control plane.
2. Ensure the runtime login has neither `SUPERUSER`, `BYPASSRLS`, nor ownership of protected tables.
3. Inject `MIGRATIONS_DATABASE_URL` only into the one-shot migration job.
4. Run the migration binary from the same immutable image as a one-shot deployment step: `docker run --rm --entrypoint /hart-migrate --env MIGRATIONS_DATABASE_URL "$HART_MIGRATIONS_IMAGE"`. Inject the migration URL only into this job.
5. Start API replicas with `APP_ENV=production` and only `DATABASE_URL` for `hart_runtime`; the API process does not apply schema migrations in production.
6. Verify schema version, RLS tests, health/readiness, backups and restore before opening traffic.

Do not store migration credentials in the API deployment. Rotate runtime and migration credentials independently. Use a managed secret store, TLS database connections, network allowlists and audited break-glass access.

## Scope of current grants

Migration 006 grants the runtime role access to the identity mapping and role catalogue, the current support-case API tables, the append-only audit insert path, required RLS helper functions and the audit sequence. It does not grant blanket DML access to every domain schema. Add grants only alongside a reviewed module implementation and its RLS policies.

## Analytics workload identity

- The API uses hart_runtime and has SELECT-only access to analytics.tenant_aggregate_metrics.
- The scheduled aggregation process uses a separate hart_analytics database login. It can read tenant-scoped support cases under the analytics_service RLS policy, refresh only aggregate metrics and append its own audit event. It is not a table owner, superuser or BYPASSRLS role.
- Provision a separate active authz identity for the analytics workload subject in each tenant and assign the analytics_service application role. The analytics command handles one tenant identity per invocation. The partner_verifier application role is not a database login; it is a tenant-scoped role that may create unverified partner records and update only registry fields including verification state. It is not assigned to ordinary administrators. The opportunity_publisher application role similarly controls creation and publication of employment opportunities; it cannot change tenant ownership and has no public onboarding API.
- Inject the hart_analytics database URL and HART_ANALYTICS_SUBJECT only into the analytics CronJob. Never expose these values to the API Deployment.
- Migration 017 expects hart_analytics to be provisioned before migrations run. Local Compose provisions it through the init script; CI creates an ephemeral non-superuser role; production provisioning must create it through the managed database control plane.
