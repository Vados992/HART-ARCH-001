# Operational deployment gates

- Use separate migration-owner and runtime database credentials; runtime must be NOSUPERUSER and NOBYPASSRLS.
- Replace all local passwords in compose before any shared environment. Do not expose PostgreSQL publicly.
- Put TLS termination behind a managed ingress/WAF; enforce TLS 1.2+ and secure headers.
- Store OAuth client secrets and encryption keys in a managed secret store, not .env files or GitHub.
- Use encrypted off-site backups with immutable retention and tested restore.
- Export audit events to an independently administered SIEM/WORM destination; local database audit alone is insufficient.
- Configure metrics, traces, alerting, rate limits, incident response, vulnerability scanning and SBOM.
- Complete DPIA, legal review, accessibility review, penetration test, threat-model review and clinical governance before production.
