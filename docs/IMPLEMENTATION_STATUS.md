# Implementation status — feature/hart-platform-completion

## Implemented in this branch
- Initial backend and PostgreSQL migration foundation with domain schemas.
- Role-specific web interface prototype; role switching is demonstrative and is not an authorization control.
- Deny-by-default ABAC policy evaluator in `internal/authz/policy.go`.
- Unit tests for tenant isolation, assignment and purpose constraints, sensitive-data role separation, self-service read-only access and default-deny behavior.
- `VerifiedContext` validation and `BeginScopedTx` helper in `internal/authz/transaction.go`. It validates UUID subject/tenant identifiers and an allow-listed purpose, then sets user, tenant, purpose, request ID and step-up values transaction-locally with PostgreSQL `set_config(..., true)`.
- Migration `004_request_scoped_abac_rls.sql` adds explicit veteran-to-staff assignments and tightens selected clinical, psychological, recovery, social and legal RLS policies around tenant, purpose and assignment.
- Migration runner now sorts embedded SQL migrations and records applied versions in `public.hart_schema_migrations`, avoiding repeated application on normal restarts.
- Added PostgreSQL integration test coverage for fresh migration application, repeated migration invocation, transaction-local context values and context reset after commit on a reused pooled connection.
- CI provisions PostgreSQL 16 and runs the database integration test alongside Go tests and `go vet`, web build and secret scanning.
- Integration contracts, production readiness gates, mobile security contract, AI boundary and backup script.

## Important integration boundary
The ABAC evaluator and scoped-transaction helper are implemented as reusable building blocks, but they are **not yet wired into every HTTP middleware/handler or every protected database operation**. The caller must construct `VerifiedContext` only from validated identity-provider claims and server-side authorization state. Purpose and step-up must never be accepted directly from client-supplied headers or request bodies. The helper does not itself authenticate a user, validate a treatment relationship, or prove that every handler uses the transaction.

Migration 004 has been authored but has not been applied to a live PostgreSQL instance in this workflow. RLS behavior, SQL privileges, SECURITY DEFINER ownership/search_path, and policy recursion must be validated with a real PostgreSQL integration test suite before relying on these policies.

## Still incomplete
- Authentication middleware must produce an immutable verified principal from the configured token introspection/identity provider; current API middleware does not yet bind identity-provider claims to tenant/user UUIDs or create scoped transactions.
- ABAC evaluation must be invoked for every protected API operation, with resource attributes loaded under a safe tenant scope.
- Every protected DB operation must use the scoped transaction; no unscoped pool query may bypass RLS.
- PostgreSQL integration coverage is currently limited to migration idempotency and transaction-local setting reset. Cross-tenant access, unassigned staff, purpose mismatch, step-up absence, role separation, INSERT/UPDATE WITH CHECK behavior and privilege escalation still need database-level tests.
- Complete business workflows and CRUD/API coverage for all 12 modules.
- Native mobile application is not implemented.
- Analytics ingestion, aggregation pipeline and dashboards are not implemented.
- AI service is not deployed; only safe-use boundaries are documented.
- Government provider adapters are not connected; official specifications, legal basis, agreements and credentials are required.
- Production KMS/HSM, immutable external audit sink, tested PITR/restore, deployment automation, observability, load testing and independent penetration testing remain outstanding.

## Safety and deployment status
This branch is an incremental engineering foundation, not a complete or production-approved platform. Do not process real veteran, medical or psychological records. Use synthetic data only until legal, security, clinical governance, integration and operational gates have been independently completed.
