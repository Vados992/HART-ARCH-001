# Initial staff provisioning

The API reads authz.identities and authz.user_roles. Legacy hart_user_roles records alone cannot open a staff workspace. Use an approved administrative connection after migration 030. Verify the immutable IdP subject, organization and change request outside HART. Require MFA. Never promote an applicant or share one identity between duties.

Open psql with -X on the controlled connection, then supply the four values with the prompts below. Run the file from the repository root. Do not copy production subjects into scripts or logs.

```sql
\prompt 'Verified IdP subject  ' verified_subject
\prompt 'Approved tenant UUID  ' tenant_id
\prompt 'Duty (admin or registration_operator)  ' staff_role
\prompt 'Approved change ticket  ' change_ticket
\i infra/db/bootstrap-staff.sql
```

The script generates a new UUID and writes the role, binding and audit event atomically. It refuses an existing subject, including disabled ones. A registration operator has a separate account and cannot use the case API or combine roles. An administrator sees aggregate indicators and connector configuration. Administrator privileges do not permit approving registrations. Keep the migration login off the API host.

For revocation, disable the mapping through the trusted identity process, audit the change, end the IdP session and verify denial on a new request. An in-flight operation may already have passed authorization. Do not delete the mapping to release a disabled subject for enrolment.
