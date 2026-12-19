# HART implementation status

See [pilot operating notes](PILOT_CORE.md) for the current contract and prerequisites.

- **Identity middleware:** protected HTTP routes validate opaque OAuth 2.0 access tokens through RFC 7662 introspection, reject inactive/expired tokens, optionally validate issuer/audience, and resolve the IdP subject through a trusted, pre-provisioned authz.identities mapping. Tenant, internal user ID, roles, purpose and step-up are never accepted from client request data.
- **Request-scoped database access:** registered protected routes start a transaction with transaction-local user, tenant, external subject, purpose, server-derived operation action, request ID and step-up settings. Handlers receive the transaction through request context. Responses are buffered until transaction commit.
- **ABAC:** deny-by-default ABAC checks are invoked by the currently registered protected handlers. Case-list results are checked row by row after database RLS filtering. Clinical and psychological routes are deliberately not exposed.
- **PostgreSQL RLS:** CI provisions PostgreSQL 16 and a non-superuser runtime role without BYPASSRLS or protected-table ownership. Integration tests cover migration idempotency, cross-tenant row isolation, spoofed-tenant inserts, unassigned coordinator denial, transaction-local context reset on a reused connection, tenant-scoped audit writes, OIDC middleware and tenant-scoped recovery workflow behavior.
- **HART-PROFILE:** authenticated self-service profile read/update endpoints with tenant RLS and input validation.
- **HART-CASE:** authenticated support request list/create, coordinator assignment/reassignment, assigned-staff queue visibility and controlled status transitions. Assignment requires an active same-tenant staff identity with a relationship-specific role; both case and veteran assignment records are updated under RLS. E0–E3 in-app alerts, review, assignment, confirmation and appeal transitions are implemented. External notifications and cross-module closure checks remain outstanding.
- **HART-RECOVERY:** veteran recovery plan list/create/status transitions plus assigned coordinator queue and review transitions. Goals are restricted to a controlled non-clinical code set; RLS separates self_access from case_management, requires an active assignment and database triggers enforce role-specific transitions.
- **HART-SOCIAL:** veteran self-service application list/create/withdraw plus assigned social-worker queue and review transitions. RLS separates self_access from social_support purpose, checks active veteran assignments, and database triggers enforce status transitions. Evidence/document handling, notifications, approval criteria and closure workflows remain incomplete.
- **HART-WORK:** authenticated tenant-scoped opportunity directory plus veteran-owned, consent-versioned internal employment application create/list/withdraw. Applications remain inside HART and are not sent to employers. The consent wording is a technical placeholder pending legal review. A restricted opportunity_publisher role can publish opportunities under RLS; there is no public publisher API. Employer review, candidate matching, notifications and external delivery remain incomplete.
- **HART-LEGAL:** structured legal intake by allowlisted matter code, veteran list/withdrawal, assigned legal-adviser queue and coordinator assignment. Coordinator RLS access is restricted to the server-derived assign_legal_matter operation; tenant administrators do not receive blanket matter access.
- **HART-PARTNERS:** verified tenant-scoped partner directory, consent-versioned internal referral creation, veteran referral history and withdrawal. Referrals are not transmitted to partner organizations. A restricted partner_verifier application role can create unverified registry records and verify them under RLS; there is no public onboarding/verification API. The consent wording still requires legal review before production use.
- **HART-ANALYTICS:** first tenant-scoped support-case aggregation workload, grouped by category/status and suppressed unless at least five distinct veterans contribute to a group. A protected summary endpoint exposes stored aggregates. The workload runs under a separate hart_analytics database login and a provisioned tenant service identity with the analytics_service role; the API runtime is read-only for stored aggregates.
- **HART-AI navigation foundation:** deterministic retrieval of verified tenant service-directory entries, purpose-bound to social_support. This is not a generative AI model and makes no diagnosis, eligibility, referral or treatment decision.
- **Connector gateway foundation:** generic HTTPS OAuth2 client-credentials gateway with explicit enablement/approval, host-bound relative paths, bounded request/response sizes, token caching and redirects disabled. No government provider adapter is considered connected or authorized.
- **Native mobile foundation:** Expo/React Native veteran workspace with OIDC Authorization Code + PKCE, secure token storage, support requests, recovery plans, social applications, structured legal intake, employment opportunity discovery and consent-based internal partner referrals. Typed coordinator case assignment/status clients exist, but coordinator/admin mobile screens, offline synchronization, push, biometric step-up, localization, accessibility and device security testing remain incomplete. TypeScript validation runs in CI.
- **Deployment foundation:** separate migration command and runtime/migration credentials, non-root distroless API container, Docker Compose local environment, and CI checks for Go tests/vet, PostgreSQL integration, web build, mobile typecheck, container build/Compose validation and secret scanning.

## Current API surface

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

All data-bearing endpoints above use verified middleware and scoped request transactions. The static referral-consent text endpoint contains no user data. /healthz and /readyz are operational health endpoints.

## Still incomplete

- **HART-ID:** production identity-provider configuration, identity proofing, MFA/step-up assurance mapping, lifecycle/revocation synchronization and trusted provisioning automation.
- **HART-MED and HART-PSY:** no clinical or psychological API workflows are exposed. The RLS foundation exists, but encryption/key management, treatment relationship verification, clinician governance, step-up claims, audit review and complete database-level denial tests remain prerequisites.
- **HART-SOCIAL:** veteran self-service and assigned social-worker review/approval/rejection states are implemented. Trusted assignment provisioning, evidence/document handling, notifications, service-specific approval criteria and closure/appeal workflows remain outstanding.
- **HART-LEGAL:** structured intake, veteran list/withdrawal, and assigned-adviser review/status transitions are implemented. Trusted assignment provisioning, evidence/document handling, notifications, legal review templates, closure/appeal workflow and external legal-provider referrals remain incomplete.
- **HART-WORK:** opportunity discovery is implemented as a read-only directory. Employer onboarding, candidate profiles, applications, consent, matching and outcome workflows remain outstanding.
- **HART-PARTNERS:** verified directory and veteran-initiated internal referral lifecycle are implemented. A trusted partner_verifier database role can create unverified registry entries and mark them verified under RLS; no public onboarding/verification API exists. Agreements, partner-side referral queue, external data transfer and partner portal remain outstanding.
- **HART-CASE:** coordinator queue, assignment/reassignment and core status transitions are implemented. E0–E3 in-app alerts, review, assignment, confirmation and appeal transitions are implemented. External notifications and cross-module closure checks remain outstanding.
- **HART-RECOVERY:** initial self-service lifecycle exists; coordinator collaboration, milestones, referrals, outcome evidence and cross-module orchestration remain outstanding.
- **HART-ANALYTICS:** current pipeline is a first slice only. Additional module feeds, dashboards, data-quality monitoring, disclosure review, differential privacy, export controls and retention automation remain outstanding.
- **HART-AI:** no model-backed AI inference service is deployed. Model selection, approved hosting, prompt/data minimization, retrieval citations, evaluation, monitoring, human review and model-risk governance remain outstanding.
- **Integrations:** no Diia, ЄДРВВ, ЕСОЗ, НСЗУ or other official production connector is connected. Each requires current official specifications, legal basis, agreements, sandbox credentials and authority approval. The generic gateway is not a substitute for provider-specific adapters and contract tests.
- **Web/mobile:** coordinator/admin mobile screens, employer-partner workspace, offline-safe design, push notifications, localization, accessibility review, biometric step-up, device security tests, app signing and store release are outstanding. Web OIDC client registration and production browser security controls remain outstanding.
- **Production infrastructure:** Kubernetes Deployment/Service/Ingress/migration Job/HPA/PDB/NetworkPolicy manifests and a CI render check now exist, but no cluster deployment has been performed. External egress restrictions, managed secrets, KMS/HSM, immutable external audit sink, tested backup restore/PITR, monitoring/alerting, disaster recovery exercise, load test and independent penetration test remain outstanding.

## Security and operational boundary

This branch is an incremental engineering build, not a complete or production-approved national platform. CI tests use synthetic records and a local PostgreSQL 16 service; they do not prove readiness against a managed production database. Do not process real veteran, medical or psychological records until legal, security, clinical governance, integration and operational gates have been independently completed.

The identity mapping lookup is a pre-transaction bootstrap lookup against the trusted identity directory; after it resolves the internal subject and tenant, protected domain queries run only inside the request-scoped transaction. Staging and production require an explicit MFA assertion. Provider assurance and fresh step-up verification remain outstanding. Sensitive clinical and psychological API routes remain unavailable.
