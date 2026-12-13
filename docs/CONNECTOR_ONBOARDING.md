# Government connector onboarding

HART does not guess API routes, payload formats, OAuth grants or scopes for public-sector systems. A connector is considered production-ready only after official technical onboarding.

For each of Diia, ЄДРВВ, ЕСОЗ and НСЗУ:
1. Obtain written authorization, data-controller/processor roles, legal basis, agreement and named technical owner.
2. Receive the official API specification and current version, sandbox and production base URLs, OAuth grant type, token endpoint, scopes, audience, mTLS/certificate requirements, rate limits and error contract.
3. Confirm permitted data categories and purpose; map only minimum fields to HART.
4. Implement a provider-specific adapter using the received OpenAPI/schema. Do not copy data outside approved purpose.
5. Add contract tests against sandbox fixtures and negative authorization tests.
6. Obtain provider sign-off, DPIA/security approval and production credentials from the authority.
7. Monitor expiry, token failure, schema drift and rate limits; support revocation and kill switch.

Current environment variables only support endpoint/credential inventory for readiness reporting. They do not establish authorization and do not perform data exchange. No provider is connected by default.
