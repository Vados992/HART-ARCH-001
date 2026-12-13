# Implementation status — feature/hart-platform-completion

## Implemented in this branch
- Initial backend and PostgreSQL migration foundation.
- Domain schemas and initial RLS policies for selected domains.
- Role-specific Ukrainian web interface prototype (demo roles are not authorization).
- ABAC policy evaluator package at `internal/authz`, with deny-by-default decisions, tenant isolation, ownership/assignment checks, purpose limitation, step-up authentication for sensitive access, and explicit clinical/psychological separation.
- Unit tests for tenant isolation, purpose mismatch, assignment, sensitive-role separation, self-service read-only access and default-deny behavior.
- CI workflow now includes Go unit tests and `go vet`, alongside web build and secret scanning.
- Integration contracts, production readiness gates, mobile security contract, AI boundary and backup script.

## Still incomplete
- ABAC evaluator is not yet wired into HTTP request middleware or resource handlers.
- Verified tenant, assurance and purpose claims are not yet bound to PostgreSQL transaction-local context.
- Existing RLS policies require a security review and alignment with the verified request context; negative database integration tests are not yet present.
- Business workflows and CRUD/API coverage for all 12 modules are incomplete.
- Native mobile application is not implemented.
- Analytics ingestion, aggregation pipeline and dashboards are not implemented.
- AI service is not deployed; only safe-use boundaries are documented.
- Government provider adapters are not connected; official specifications, legal basis, agreements and credentials are required.
- Production KMS/HSM, immutable external audit sink, tested PITR/restore, deployment automation, observability and independent penetration testing remain outstanding.

## Safety and deployment status
This branch is an incremental engineering foundation, not a complete or production-approved platform. The standalone ABAC package is not an enforcement boundary until it is integrated into every protected API operation and matched by PostgreSQL RLS. Use synthetic data only. Do not process real veteran, medical or psychological records.
