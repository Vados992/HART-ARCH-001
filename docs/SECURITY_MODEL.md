# HART authorization and data-class model

Authentication: protected routes require OAuth 2.0 RFC 7662 introspection. Subject is the immutable sub claim. No public endpoint grants staff roles.

RBAC: veteran, coordinator, case_manager, social_worker, legal_worker, medical_worker, psychologist, employment_counselor, partner_manager, admin, auditor. Roles are provisioned out-of-band. Staff access additionally requires an active care assignment for the relevant domain.

ABAC attributes: authenticated subject, role, veteran ownership, active assignment, domain and declared purpose.

PostgreSQL RLS: migration 002 enables and forces RLS on module_records, medical_records and psychological_records. Each request transaction sets app.subject, app.roles and app.purpose using transaction-local set_config. Runtime DB user is NOSUPERUSER and NOBYPASSRLS; migration owner credentials are separate.

Sensitive records: medical and psychological content is stored as AES-256-GCM ciphertext. HART_DATA_ENCRYPTION_KEY is a bootstrap-only environment variable; production must use KMS/HSM envelope encryption, separate keys per data class, key rotation, access audit and formal retention.

Known limitation: support_cases, veteran_profiles, hart_user_roles and audit_events still require dedicated RLS policies and transaction-scoped refactoring. The current coordinator/admin case listing remains application-enforced. This branch is not production approved.
