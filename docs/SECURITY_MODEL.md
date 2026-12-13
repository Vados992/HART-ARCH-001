# HART authorization and data-class model

## Authentication
Protected HTTP routes require OAuth 2.0 RFC 7662 introspection. Subject is the immutable `sub` claim. No endpoint allows a user to grant themselves a staff role.

## RBAC roles
`veteran`, `coordinator`, `case_manager`, `social_worker`, `legal_worker`, `medical_worker`, `psychologist`, `employment_counselor`, `partner_manager`, `admin`, `auditor`.

Role membership is provisioned out-of-band by authorized administrators. Staff access also requires a matching active care assignment for the relevant domain. Admin and auditor roles do not automatically unlock medical or psychological records.

## ABAC attributes
- authenticated subject;
- role membership;
- veteran ownership;
- active assignment (veteran, staff, domain);
- purpose of access;
- record domain/classification.

## PostgreSQL RLS
Migration 002 enables and forces RLS on module_records, medical_records and psychological_records. Each request transaction sets `app.subject`, `app.roles` and `app.purpose` with transaction-local `set_config`. Runtime database user is a non-superuser with NOBYPASSRLS. Migration owner credentials are separate.

## Sensitive data
Medical and psychological data are stored as AES-256-GCM ciphertext with nonce and key version. The key is supplied via `HART_DATA_ENCRYPTION_KEY`; this environment-variable implementation is a bootstrap only. Production must use KMS/HSM envelope encryption, key rotation, separate keys per data class, access audit and formal retention policy.

## Known scope limitation
The initial implementation provides domain isolation and row-level controls for the new tables. Existing support_cases, audit_events and identity/profile legacy tables still require a dedicated RLS migration and complete transaction-scoped access refactor before production. A DB administrator/superuser can always bypass application controls.
