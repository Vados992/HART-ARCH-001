# Government connector contract
No Diia, ЄДРВВ, ЕСОЗ or НСЗУ endpoint, scope, payload, certificate or authentication method is invented in this repository.

For each provider obtain the official API specification/version, sandbox and production base URLs, lawful basis and data-controller agreement, client registration, approved scopes, mTLS/OAuth/JWT requirements, certificate chain, IP allowlist, rate limits, test identities, incident contact and written production approval.

Lifecycle: DISABLED (no network calls); CONFIGURED (values present, not proof of connectivity); SANDBOX_VERIFIED (provider-approved contract tests pass); PRODUCTION_APPROVED (legal/security/provider approval recorded); DEGRADED (health check failure/circuit breaker open).

Inject secrets at runtime from a managed secret store. Never commit credentials or real veteran records. Health checks transmit no personal data. Validate provider responses against versioned schemas, minimize fields, correlate and audit all exchanges. Retry only idempotent operations.
