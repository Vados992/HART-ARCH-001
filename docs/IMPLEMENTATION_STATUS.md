# Implementation status — feature/hart-platform-completion

## Verified in CI

The following engineering slices have been committed to this branch. The current CI run must still be checked after the newest recovery workflow commits.

- **Identity middleware:** protected HTTP routes validate opaque OAuth 2.0 access tokens through RFC 7662 introspection, reject inactive/expired tokens, optionally validate issuer/audience, and resolve the IdP subject through a trusted, pre-provisioned authz.identities mapping. Tenant, internal user ID, roles, purpose and step-up are never accepted from client request data.
- **Request-scoped database access:** registered protected routes start a transaction with transaction-local user, tenant, external subject, purpose, request ID and step-up settings. Handlers receive the transaction through request context. Responses are buffered until transaction commit.
- **ABAC:** deny-by-default ABAC checks are invoked by the currently registered protected handlers. Case-list results are checked row by row after database RLS filtering. Clinical and psychological routes are deliberately not exposed.
- **PostgreSQL RLS:** CI provisions PostgreSQL 16 and a non-superuser runtime role without BYPASSRLS or protected-table ownership. Integration tests cover migration idempotency, cross-tenant row isolation, spoofed-tenant inserts, unassigned coordinator denial, transaction-local context reset on a reused connection, tenant-scoped audit writes, OIDC middleware and tenant-scoped recovery workflow behavior.
- **HART-PROFILE:** authenticated self-service profile read/update endpoints with tenant RLS and input validation.
- **HART-CASE:** authenticated support request list/create endpoints with tenant isolation and assignment-aware access checks. Full case assignment, escalation, SLA and closure workflows are not complete.
- **HART-RECOVERY:** authenticated recovery plan list/create/status-transition workflow. Goals are restricted to a controlled non-clinical code set; lifecycle transitions are validated and audited.
- **HART-ANALYTICS:** first tenant-scoped support-case aggregation workload, grouped by category/status and suppressed below a cohort size of five. A protected summary endpoint exposes stored aggregates. The workload requires a provisioned service identity with the analytics_service role.
- **HART-AI navigation foundation:** deterministic retrieval of verified tenant service-directory entries, purpose-bound to social_support. This is not a generative AI model and makes no diagnosis, eligibility, referral or treatment decision.
- **Connector gateway foundation:** generic HTTPS OAuth2 client-credentials gateway with explicit enablement/approval, host-bound relative paths, bounded request/response sizes, token caching and redirects disabled. No government provider adapter is considered connected or authorized.
- **Native mobile foundation:** Expo/React Native client with OIDC Authorization Code + PKCE, secure token storage, profile workspace and basic support-case flow. TypeScript validation runs in CI.
- **Deployment foundation:** separate migration command and runtime/migration credentials, non-root distroless API container, Docker Compose local environment, and CI checks for Go tests/vet, PostgreSQL integration, web build, mobile typecheck, container build/Compose validation and secret scanning.

## Current API surface

- GET /v1/me
- GET /v1/profile
- PUT /v1/profile
- GET /v1/cases
- POST /v1/cases
- GET /v1/recovery/plans
- POST /v1/recovery/plans
- PATCH /v1/recovery/plans/{id}
- GET /v1/analytics/summary
- GET /v1/ai/navigation
- GET /v1/connectors/status

Every route above is registered through the verified middleware and uses the scoped request transaction for protected database operations. /healthz and /readyz are operational health endpoints.

## Still incomplete

- **HART-ID:** production identity-provider configuration, identity proofing, MFA/step-up assurance mapping, lifecycle/revocation synchronization and trusted provisioning automation.
- **HART-MED and HART-PSY:** no clinical or psychological API workflows are exposed. The RLS foundation exists, but encryption/key management, treatment relationship verification, clinician governance, step-up claims, audit review and complete database-level denial tests remain prerequisites.
- **HART-SOCIAL and HART-LEGAL:** underlying tables and policy foundations exist, but application intake, case assignment, evidence/document handling, workflow states, notifications and closure workflows are not complete.
- **HART-WORK:** opportunity schema exists; employer onboarding, candidate matching, consent, applications and outcome workflows are not implemented.
- **HART-PARTNERS:** verified directory read is available; partner onboarding, credential verification, agreements, referrals, status lifecycle and external partner portal are not complete.
- **HART-CASE:** assignment lifecycle, coordinator queues, escalation, SLA timers, notifications, reassignment, closure and appeal workflows remain outstanding.
- **HART-RECOVERY:** initial self-service lifecycle exists; coordinator collaboration, milestones, referrals, outcome evidence and cross-module orchestration remain outstanding.
- **HART-ANALYTICS:** current pipeline is a first slice only. Additional module feeds, dashboards, data-quality monitoring, disclosure review, differential privacy, export controls and retention automation remain outstanding.
- **HART-AI:** no model-backed AI inference service is deployed. Model selection, approved hosting, prompt/data minimization, retrieval citations, evaluation, monitoring, human review and model-risk governance remain outstanding.
- **Integrations:** no Diia, ЄДРВВ, ЕСОЗ, НСЗУ or other official production connector is connected. Each requires current official specifications, legal basis, agreements, sandbox credentials and authority approval. The generic gateway is not a substitute for provider-specific adapters and contract tests.
- **Mobile:** coordinator/admin workflows, offline-safe design, push notifications, localization, accessibility review, biometric step-up, device security tests, app signing and store release are outstanding.
- **Production infrastructure:** no production Kubernetes deployment, ingress/TLS policy, managed secrets, KMS/HSM, immutable external audit sink, tested backup restore/PITR, monitoring/alerting, disaster recovery exercise, load test or independent penetration test has been completed.

## Security and operational boundary

This branch is an incremental engineering build, not a complete or production-approved national platform. CI tests use synthetic records and a local PostgreSQL 16 service; they do not prove readiness against a managed production database. Do not process real veteran, medical or psychological records until legal, security, clinical governance, integration and operational gates have been independently completed.

The identity mapping lookup is a pre-transaction bootstrap lookup against the trusted identity directory; after it resolves the internal subject and tenant, protected domain queries run only inside the request-scoped transaction. Step-up is currently always false because no approved IdP assurance claim has been configured. Sensitive clinical and psychological API routes remain unavailable.
