# HART — National Veterans Support, Recovery & Reintegration Platform

Architecture: HART-ARCH-001 · Version 1.0.1 · Author: Vadym Tsinderhoz, Independent System Architect.

Civilian support and case-management platform. HART is not a military command system, medical decision system, or replacement for government registries.

## Pilot engineering build

[Захист персональних даних, перевірки й умови допуску](docs/PROTECTION_UA.md)

[Тестовий запис, HART AI, аналітика та push на телефони](docs/SUPPORT_UA.md)

[Реєстрація, робота оператора та сповіщення](docs/OPERATOR_UA.md)

[Готовність до державного пілоту за HART-ARCH-001](docs/PILOT_GATES_UA.md)

[Setup, case workflow, deadlines, encrypted attachments and limitations](docs/PILOT_CORE.md) · [Case API](docs/openapi-case.yaml)

Synthetic verification only. Do not deploy on real records until operator acceptance and external approvals.

## Current implementation
Runnable Go API foundation, PostgreSQL schema/migrations, OAuth 2.0 RFC 7662 token introspection, role-aware case access, audit events, connector configuration readiness, Docker Compose, tests and CI.

## Run locally
```bash
cp .env.example .env
# Replace every sample password and configure the test IdP before starting.
docker compose up --build
```
For native Go development, run `go mod download` once, then `go test ./...` and `go run ./cmd/hart-api`. The API applies migrations automatically only in development. Production migrations run as a separate deployment step with `MIGRATIONS_DATABASE_URL` using the `/hart-migrate` binary. Tenant analytics refresh runs as a separate workload using `/hart-analytics` and a pre-provisioned `analytics_service` identity.

Check `GET http://localhost:8080/healthz` and `GET /readyz`.

Protected endpoints require an access token validated by the configured RFC 7662 introspection service. If identity integration is not configured, protected routes fail closed with HTTP 503.

## API
- GET /healthz
- GET /readyz
- GET /v1/me
- GET /v1/profile
- GET /v1/recovery/plans
- GET /v1/recovery/assigned
- PATCH /v1/recovery/assigned/{id}/status
- POST /v1/recovery/plans
- GET /v1/social/applications
- GET /v1/social/assigned
- PATCH /v1/social/assigned/{id}/status
- GET /v1/partners/referral-consent
- GET /v1/partners/organizations
- GET /v1/partners/referrals
- POST /v1/partners/referrals
- PATCH /v1/partners/referrals/{id}
- GET /v1/legal/matters
- POST /v1/legal/matters
- GET /v1/legal/assigned
- GET /v1/legal/assignment-queue
- POST /v1/legal/matters/{id}/assign
- PATCH /v1/legal/matters/{id}
- POST /v1/social/applications
- PATCH /v1/social/applications/{id}
- PATCH /v1/recovery/plans/{id}
- PUT /v1/profile
- GET /v1/cases/{id}
- POST /v1/cases/{id}/documents
- GET /v1/cases/{id}/documents
- GET /v1/documents/{id}
- GET /v1/notifications
- GET /v1/cases
- POST /v1/cases
- POST /v1/cases/{id}/assign
- PATCH /v1/cases/{id}/status
- GET /v1/connectors/status
- GET /v1/analytics/summary
- GET /v1/ai/navigation
- GET /v1/employment/opportunities
- GET /v1/employment/consent
- GET /v1/employment/applications
- POST /v1/employment/applications
- PATCH /v1/employment/applications/{id}

## Government integrations
Diia, ЄДРВВ, ЕСОЗ and НСЗУ are NOT connected by default. This repository does not invent provider endpoints or claim authorization. Production integration requires official API documentation, agreements, legal grounds, scopes, sandbox credentials and security approval. Connector status only checks whether configuration values are present.

## Production gate
Not approved for production or clinical use. Before real data: legal review/DPIA, provider-specific adapters, full ABAC/RLS, MFA, managed KMS/secrets, independent penetration test, immutable external audit, retention policy, incident response, backup/restore drills and operational validation. Use synthetic data only in development.

[Public institution dataset and test results](docs/PUBLIC_DIRECTORY_TEST.md) · [Operational controls](docs/OPERATIONS.md) · [Connector onboarding](docs/CONNECTOR_ONBOARDING.md)
