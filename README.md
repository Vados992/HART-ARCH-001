# HART — National Veterans Support, Recovery & Reintegration Platform

Architecture: HART-ARCH-001 · Version 1.0.1 · Author: Vadym Tsinderhoz, Independent System Architect.

Civilian support and case-management platform. HART is not a military command system, medical decision system, or replacement for government registries.

## Current implementation
Runnable Go API foundation, PostgreSQL schema/migrations, OAuth 2.0 RFC 7662 token introspection, role-aware case access, audit events, connector configuration readiness, Docker Compose, tests and CI.

## Run locally
```bash
cp .env.example .env
docker compose up --build
```
For native Go development, run `go mod tidy` once, then `go test ./...` and `go run ./cmd/hart-api`. The API applies migrations automatically only in development. Production migrations run as a separate deployment step with `MIGRATIONS_DATABASE_URL` using the `/hart-migrate` binary. Tenant analytics refresh runs as a separate workload using `/hart-analytics` and a pre-provisioned `analytics_service` identity.

Check `GET http://localhost:8080/healthz` and `GET /readyz`.

Protected endpoints require an access token validated by the configured RFC 7662 introspection service. If identity integration is not configured, protected routes fail closed with HTTP 503.

## API
- GET /healthz
- GET /readyz
- GET /v1/me
- GET /v1/profile
- PUT /v1/profile
- GET /v1/cases
- POST /v1/cases
- POST /v1/cases/{id}/assign
- PATCH /v1/cases/{id}/status
- GET /v1/recovery/plans
- POST /v1/recovery/plans
- PATCH /v1/recovery/plans/{id}
- GET /v1/social/applications
- POST /v1/social/applications
- PATCH /v1/social/applications/{id}
- GET /v1/analytics/summary
- GET /v1/ai/navigation
- GET /v1/employment/opportunities
- GET /v1/legal/matters
- POST /v1/legal/matters
- GET /v1/legal/assigned
- POST /v1/legal/matters/{id}/assign
- PATCH /v1/legal/matters/{id}
- GET /v1/connectors/status
- GET /v1/analytics/summary
- GET /v1/ai/navigation (admin/auditor only)

## Government integrations
Diia, ЄДРВВ, ЕСОЗ and НСЗУ are NOT connected by default. This repository does not invent provider endpoints or claim authorization. Production integration requires official API documentation, agreements, legal grounds, scopes, sandbox credentials and security approval. Connector status only checks whether configuration values are present.

## Production gate
Not approved for production or clinical use. Before real data: legal review/DPIA, provider-specific adapters, full ABAC/RLS, MFA, managed KMS/secrets, independent penetration test, immutable external audit, retention policy, incident response, backup/restore drills and operational validation. Use synthetic data only in development.
