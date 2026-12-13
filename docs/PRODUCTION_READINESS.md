# Production readiness gate
- [ ] Data-controller/operator roles, lawful basis, retention and data-subject workflows approved by counsel.
- [ ] DPIA, threat model, data-flow inventory and transfer assessment completed.
- [ ] RBAC/ABAC matrix reviewed; negative authorization tests pass for every resource class.
- [ ] RLS enabled and forced on every tenant-owned table; application DB role is not superuser and does not own protected tables.
- [ ] Clinical and psychological keys separated in KMS/HSM; key rotation and break-glass access tested.
- [ ] MFA, OIDC issuer/audience validation, session revocation and secure recovery verified.
- [ ] Independent penetration test and remediation sign-off.
- [ ] SBOM, dependency/license scan, secret scan, SAST and container scan reviewed.
- [ ] Encrypted backups, point-in-time recovery, restore drill and documented RPO/RTO proven.
- [ ] Immutable external audit sink, alerting, incident response and breach runbook tested.
- [ ] Government provider approvals and sandbox/production certification complete.
- [ ] Accessibility audit, load test, UAT and support training complete.
- [ ] Clinical safety review confirms HART does not make diagnosis or treatment decisions.

A successful build does not authorize production use. Synthetic data only until all applicable gates are signed.
