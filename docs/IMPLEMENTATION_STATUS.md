# Implementation status — feature/hart-platform-completion

## Implemented in this branch
- Initial backend and PostgreSQL migration foundation with domain schemas.
- Role-specific web interface prototype; role switching is demonstrative and is not an authorization control.
- Deny-by-default ABAC policy evaluator in `internal/authz/policy.go`.
- Unit tests for tenant isolation, assignment and purpose constraints, sensitive-data role separation, self-service read-only access and default-deny behavior.
- `VerifiedContext` validation and `BeginScopedTx` helper in `internal/authz/transaction.go`. It validates internal UUIDs, external IdP subject and allow-listed purpose, then sets user, tenant, external subject, purpose, request ID and step-up values transaction-locally with PostgreSQL `set_config(..., true)`.
- Migration `004_request_scoped_abac_rls.sql` adds explicit veteran-to-staff assignments and tightens selected clinical, psychological, recovery, social and legal RLS policies around tenant, purpose and assignment.
- Migration runner now sorts embedded SQL migrations and records applied versions in `public.hart_schema_migrations`, avoiding repeated application on normal restarts.
- Added PostgreSQL integration tests for migration idempotency, cross-tenant row isolation, cross-tenant INSERT rejection, unassigned coordinator denial, transaction-local context values and pooled-connection context reset. The RLS scenarios run through a separate non-superuser runtime role without `BYPASSRLS` or table ownership.
- CI provisions PostgreSQL 16, creates a non-superuser/no-`BYPASSRLS` test role and runs database integration tests alongside Go tests and `go vet`, web build and secret scanning.
- Native Expo/React Native client foundation with OIDC Authorization Code + PKCE, SecureStore token handling, authenticated profile and basic support-case list/create flow. TypeScript validation is included in CI.
- Separate runtime and migration database credentials, least-privilege runtime grants in migration 006, and a dedicated `cmd/hart-migrate` deployment command. Production API startup does not apply schema migrations.
- Integration contracts, production readiness gates, AI boundary and backup script.

## Important integration boundary
The ABAC evaluator and scoped-transaction helper are implemented as reusable building blocks, but they are **not yet wired into every HTTP middleware/handler or every protected database operation**. The caller must construct `VerifiedContext` only from validated identity-provider claims and server-side authorization state. Purpose and step-up must never be accepted directly from client-supplied headers or request bodies. The helper does not itself authenticate a user, validate a treatment relationship, or prove that every handler uses the transaction.

Migration 004 has been authored but has not been applied to a live PostgreSQL instance in this workflow. RLS behavior, SQL privileges, SECURITY DEFINER ownership/search_path, and policy recursion must be validated with a real PostgreSQL integration test suite before relying on these policies.

## Still incomplete
- Expand route coverage as additional module endpoints are implemented; each new protected route must register through the verified middleware and use the transaction from request context.
- Add complete ABAC policy coverage for all module resource types and actions, including clinical/psychological RLS integration scenarios and step-up claims.
- Extend scoped transaction enforcement to every future module repository and verify no unscoped pool query can access protected data.
- Extend PostgreSQL integration coverage to clinical/psychological purpose mismatch, step-up absence, specialist role separation, INSERT/UPDATE WITH CHECK and privilege escalation.
- Complete business workflows and CRUD/API coverage for the remaining modules. HART-ID, a first HART-PROFILE slice and a first HART-CASE slice are present; the 12-module platform is not complete.
- Native mobile client currently covers authentication, identity workspace and basic support-case flow only. Offline sync, push, biometrics/step-up, full coordinator/admin journeys, localization, accessibility, app signing and device security testing remain outstanding.
- Analytics ingestion, aggregation pipeline and dashboards are not implemented.
- AI service is not deployed; only safe-use boundaries are documented.
- Generic HTTPS/OAuth connector gateway with target-host validation, bounded payloads, request correlation and approval gates is implemented and tested. Provider-specific Diia, ЄДРВВ, ЕСОЗ and НСЗУ adapters are not connected; official specifications, legal basis, agreements, sandbox credentials and contract tests are required.
- Production KMS/HSM, managed secrets, immutable external audit sink, tested PITR/restore, Kubernetes deployment automation, observability, load testing and independent penetration testing remain outstanding.

## Safety and deployment status
This branch is an incremental engineering foundation, not a complete or production-approved platform. Do not process real veteran, medical or psychological records. Use synthetic data only until legal, security, clinical governance, integration and operational gates have been independently completed.
