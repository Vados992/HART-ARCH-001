# Government connector onboarding

HART does not guess API routes, payload formats, OAuth grants or scopes for public-sector systems. A connector is production-ready only after official technical onboarding.

For each of Diia, ЄДРВВ, ЕСОЗ and НСЗУ: obtain written authorization and legal basis; receive current official API specification and sandbox credentials; confirm OAuth grant, scopes, audience, mTLS and rate limits; map minimum approved fields; implement a provider-specific adapter against that specification; add sandbox contract and negative authorization tests; obtain authority sign-off and security approval; issue production credentials; monitor expiry and schema drift.

Current environment variables only support endpoint/credential inventory. They do not prove authorization and do not perform data exchange. No government provider is connected by default.
