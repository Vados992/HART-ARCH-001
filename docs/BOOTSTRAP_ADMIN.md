# Initial administrator provisioning

There is intentionally no public endpoint that grants roles. After identity-provider onboarding, a trusted database administrator must provision the first HART administrator through an audited, controlled change process.

Example SQL (replace the subject with the exact immutable `sub` claim returned by the approved identity provider):

```sql
INSERT INTO hart_users(subject) VALUES ('REPLACE_WITH_VERIFIED_SUBJECT')
ON CONFLICT (subject) DO NOTHING;

INSERT INTO hart_user_roles(subject, role)
VALUES ('REPLACE_WITH_VERIFIED_SUBJECT', 'admin')
ON CONFLICT DO NOTHING;
```

Execute only through a restricted administrative session, record the approval/change ticket, and remove temporary DBA access afterwards. Never use a real person's subject in a public issue, commit, test fixture or documentation example. Review admin membership periodically.
