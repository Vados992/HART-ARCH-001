# Identity provisioning and API authorization

## Trust model

The API validates bearer tokens through the configured RFC 7662 introspection endpoint. The introspected `sub` is then resolved through `authz.identities` to an internal UUID user and tenant. A missing, inactive or ambiguous mapping fails closed.

Only an unmapped subject authenticated with MFA can apply via the optional [registration route](OPERATOR_UA.md). The server fixes its tenant. A separate registration operator checks documents and the applicant challenge before a database trigger provisions the veteran binding. The applicant cannot choose identifiers or roles. Existing or disabled subjects cannot enrol again. All staff enrolment stays on the controlled [administrative path](BOOTSTRAP_ADMIN.md).

## Provisioning

Run as a database operator through a controlled migration/administrative channel. Replace all example values with validated identifiers. Do not execute this example against production without the organization's approval and change record.

```sql
INSERT INTO authz.identities(subject, user_id, tenant_id, active)
VALUES ('<verified-idp-subject>', '<internal-user-uuid>', '<tenant-uuid>', true);

INSERT INTO authz.user_roles(user_id, role_id, tenant_id)
SELECT '<internal-user-uuid>'::uuid, r.id, '<tenant-uuid>'::uuid
FROM authz.roles r
WHERE r.code = 'veteran';
```

Allowed role codes are defined by the authz.roles catalogue and subsequent role migrations. The partner_verifier role is restricted to staff authorized to validate partner credentials and agreements. Role assignment changes must be audited by the trusted provisioning process. Do not grant the `admin` role to service accounts or general support staff.

## Partner registry verification

The partner_verifier role is separate from admin. It may create unverified partner registry entries and update their verification state through tenant-scoped database transactions. Ordinary veterans, coordinators and administrators cannot mark a partner verified. There is no public partner-onboarding or verification endpoint in this release. Every verification action must be performed through the approved trusted process and recorded in an auditable change record. The opportunity_publisher role is a separate trusted application role that may create draft employment opportunities and activate/update registry fields within its tenant; tenant ownership is immutable. Neither role is assigned through a public API.

## Request behavior

- `/v1/me`: server-derived purpose `self_access`.
- `/v1/cases`: server-derived purpose `case_management`.
- `/v1/connectors/status`: server-derived purpose `administration`; ABAC requires an administrative or auditor role.
- A transaction is opened for each protected request. PostgreSQL context values are transaction-local and cleared at commit/rollback.
- Responses are buffered until transaction commit, so a failed commit cannot be reported as a successful API response.
- Role membership is loaded inside the scoped transaction. ABAC decisions are made server-side and PostgreSQL RLS remains the database enforcement layer.

## Important limits

Staging and production require an active token with a trusted issuer, audience, expiry and an `amr` array containing `mfa`. File access requires this assertion in every environment. Confirm the provider's assurance semantics and session age independently. Fresh interactive step-up is still pending. Clinical and psychological routes remain unavailable.

Legacy case records with a null `tenant_id` become invisible under the new RLS policy. They require a controlled, verified tenant backfill before they can be accessed. Never infer tenant ownership from user-supplied values.

The application database role must not be a PostgreSQL superuser and must not have `BYPASSRLS`. Production deployments must use separate migration-owner and runtime roles, with runtime grants restricted to required operations.
