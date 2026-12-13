# ABAC policy engine — implementation tranche

This package implements a deny-by-default attribute-based decision function. It evaluates verified subject identity and tenant, role membership, resource ownership/assignment, sensitivity class, declared purpose, treatment relationship and step-up authentication.

Sensitive-data rules are intentionally stricter than ordinary case access. An administrator does not receive blanket access to clinical or psychological records. Clinical and psychological roles are not interchangeable. Sensitive write access is denied to veterans; self-service is read-only.

## Integration status

The evaluator is implemented as a standalone Go package with unit tests. It is not yet wired into HTTP middleware or PostgreSQL transaction-local RLS context. Until that integration and database negative tests are complete, this package must not be treated as an enforcement boundary and HART must remain non-production.

## Required next integration

1. Extend the trusted introspection response contract with tenant and assurance attributes from the configured identity provider.
2. Start one database transaction per protected request.
3. Set subject, tenant, purpose and request identifiers with transaction-local set_config.
4. Evaluate ABAC before each resource operation and enforce matching RLS predicates.
5. Add negative integration tests for cross-tenant, unassigned, purpose-mismatch and staff-role separation cases.
