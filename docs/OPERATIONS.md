# Operational deployment gates

- Keep migration-owner and runtime DB credentials separate. Runtime must be NOSUPERUSER and NOBYPASSRLS.
- Replace all local passwords before any shared environment. Do not expose PostgreSQL publicly.
- Terminate TLS at managed ingress/WAF; enforce TLS 1.2+ and secure headers.
- Store OAuth secrets and encryption keys in a managed secret store, not Git or .env.
- Encrypt off-site backups and use immutable retention in a separate account/region.
- Export audit events to an independently administered SIEM/WORM destination.
- Configure metrics, traces, alerting, rate limits, incident response, SBOM, SAST/DAST and dependency scanning.
- Complete DPIA, legal review, accessibility review, penetration test, threat-model review and clinical governance before production.
