# Security baseline and production gate

- OAuth 2.0 RFC 7662 introspection is mandatory for protected API routes.
- TLS 1.2+ (prefer 1.3) at ingress; use managed secrets and KMS/HSM in production.
- Separate identity, medical, psychological, legal and general case domains before enabling them.
- Implement complete RBAC + ABAC, least privilege, purpose limitation, assignment scope, MFA and privileged-access review.
- Restrict exports; dual approval for bulk sensitive exports.
- Encrypt database volumes and backups; test key rotation and restore.
- Add rate limiting, WAF, SBOM, SAST/DAST, dependency scanning, penetration tests and incident response.
- Export audit events to independently controlled immutable storage. The database trigger is not tamper-proof against database owners.
- Use synthetic data only in development and CI.

This repository is not certified, legally approved, clinically validated or production-hardened.
