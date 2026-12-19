# Government connector contract
No Diia, ЄДРВВ, ЕСОЗ or НСЗУ endpoint, scope, payload, certificate or authentication method is invented in this repository.

For each provider obtain the official API specification/version, sandbox and production base URLs, lawful basis and data-controller agreement, client registration, approved scopes, mTLS/OAuth/JWT requirements, certificate chain, IP allowlist, rate limits, test identities, incident contact and written production approval.

Lifecycle: DISABLED (no network calls); CONFIGURED (values present, not proof of connectivity); SANDBOX_VERIFIED (provider-approved contract tests pass); PRODUCTION_APPROVED (legal/security/provider approval recorded); DEGRADED (health check failure/circuit breaker open).

Inject secrets at runtime from a managed secret store. Never commit credentials or real veteran records. Health checks transmit no personal data. Validate provider responses against versioned schemas, minimize fields, correlate and audit all exchanges. Retry only idempotent operations.


## Gateway implementation slice

The repository now includes a generic outbound gateway in `internal/connectors/gateway.go`:

- OAuth 2.0 client-credentials token acquisition and in-memory token caching.
- HTTPS-only API and token endpoints.
- Relative request paths resolved against the configured base URL; absolute URLs and host changes are rejected.
- Request and response size limits, request correlation ID and optional idempotency key.
- Explicit `Enabled` and `Approved` gates; disabled by default unless the caller constructs an approved provider configuration.
- No automatic retries. Provider-specific retry/idempotency rules must be defined from official documentation.

This gateway is not yet wired to Diia, ЄДРВВ, ЕСОЗ or НСЗУ. The environment registry still reports configuration presence only. No provider is considered connected or production-approved until its official contract and sandbox tests are implemented.
