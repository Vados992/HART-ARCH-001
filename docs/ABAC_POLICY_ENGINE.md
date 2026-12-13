# ABAC policy engine — implementation status

HART uses a deny-by-default Go ABAC evaluator and matching PostgreSQL row-level security policies. The evaluator is called by the protected HTTP handlers; request middleware verifies the bearer token through RFC 7662 introspection, resolves the external subject through a pre-provisioned identity mapping, loads tenant-scoped roles and opens a transaction-local authorization context.

## Authorization inputs

- Verified subject and tenant identifiers from the trusted identity mapping.
- Server-resolved role membership.
- Resource owner, assigned user, tenant and sensitivity classification.
- Server-selected purpose for the route.
- Server-selected operation action where a route requires a narrower database capability.
- Step-up and treatment-relationship attributes. Step-up remains disabled until a validated IdP assurance claim is configured.

The client cannot set user ID, tenant ID, roles, purpose, operation action or step-up state. The middleware sets app.user_id, app.tenant_id, app.subject, app.purpose, app.action, app.request_id and app.step_up with transaction-local set_config(..., true).

## Purpose and operation separation

- Veteran self-service routes use self_access.
- Social-worker workflows use social_support; legal adviser workflows use legal_assistance; coordinators use case_management.
- Legal matter assignment uses the server-only assign_legal_matter action. A coordinator receives only the SELECT/UPDATE RLS exception required by that route; the same coordinator cannot list or read legal matters through ordinary routes.
- Social applications separate veteran self_access from assigned social-worker social_support review.
- Partner referrals are veteran-owned, require social_support, and are never delivered externally by the current API.
- Assigned staff case access is constrained by role, active veteran assignment and service category.

## Sensitive data boundary

Clinical and psychological data have separate schemas, purpose-bound RLS and ABAC rules. Clinical and psychological API routes are deliberately not exposed. An administrator does not receive blanket access to clinical, psychological, legal or social records. Clinical and psychological roles are not interchangeable. Veteran self-access is read-only for clinical/psychological records. Step-up authentication is not yet available, so staff access to these records remains unavailable.

## Verification

The CI suite includes unit tests for tenant isolation, ownership, assignment, role/category separation, purpose mismatch, operation allowlisting and default deny. PostgreSQL integration tests exercise transaction-local context, pooled-connection reset, RLS boundaries, OIDC middleware and domain workflows. CI passing does not establish production readiness; managed-database behavior, identity-provider assurance, external security review and operational controls remain separate gates.
