# Integration onboarding

The current registry checks only whether base URL, token URL, client ID and secret are configured. It always reports ready=false: configuration does not prove provider authorization, supported API access or contractual permission.

For each provider: (1) obtain written authorization, legal basis, agreement and technical contact; (2) obtain current official API specification, environment URLs, OAuth grant, scopes, audience, rate limits and certificate requirements; (3) define field minimization, purpose, retention, access and audit; (4) implement a provider-specific adapter against documented endpoints—never guess paths or payloads; (5) run sandbox contract tests with synthetic records; (6) complete security review and authority approval before production credentials are installed.

Planned providers: Diia identity assertion; ЄДРВВ verification attributes; ЕСОЗ/eHealth and НСЗУ interoperability; social registries, clinics, employers and partner organizations. Each requires its own agreement and approved data scopes.

Never commit credentials. Use a secret manager, rotate secrets, separate sandbox and production clients, and restrict outbound hosts.
