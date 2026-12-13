# HART Analytics service

The current analytics slice refreshes tenant-scoped support-case counts. It groups by category and status, emits only groups with at least five records, and stores no subject IDs, case titles, descriptions, medical information or psychological information.

## Workload identity

Provision a dedicated identity-provider subject in `authz.identities` and assign only the `analytics_service` role for the intended tenant. The job receives the external subject through `HART_ANALYTICS_SUBJECT`; it resolves the internal user and tenant from the trusted identity mapping. Do not pass user or tenant UUIDs through environment variables.

## Run

After migrations have been applied:

```bash
docker run --rm \
  --env DATABASE_URL \
  --env HART_ANALYTICS_SUBJECT \
  --entrypoint /hart-analytics \
  "$HART_IMAGE"
```

The runtime DB role has no `BYPASSRLS`. RLS permits the analytics service role to read support-case rows only within its mapped tenant and only while the server-side aggregate_support_cases operation action is active. The service query returns only grouped counts. Aggregate writes are tenant-scoped and audited. The worker cannot use this database role for ordinary API operations.

## API

`GET /v1/analytics/summary` is available to tenant administrators and auditors. It returns aggregates from the last 30 days and exposes the minimum cohort threshold in the response.

## Limits

This is the first analytics pipeline, not the complete national analytics platform. It does not yet include ingestion from other modules, data-quality monitoring, differential privacy, statistical disclosure review, dashboards, export governance, retention automation or external research datasets. A Kubernetes CronJob manifest and local Compose role bootstrap are included as deployment foundations; no production CronJob is deployed. A cohort threshold reduces small-cell disclosure risk but is not a substitute for a formal privacy assessment.
