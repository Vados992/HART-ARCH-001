# HART web application

The web client uses OpenID Connect Authorization Code + PKCE through oidc-client-ts. It does not collect passwords or accept client-selected roles. After sign-in it calls GET /v1/me and renders workspaces from the server-returned role list.

## Local setup

1. Copy .env.example to .env.local.
2. Set VITE_HART_API_URL to the HART API origin.
3. Set VITE_OIDC_ISSUER and VITE_OIDC_CLIENT_ID to the approved identity provider and public SPA client.
4. Register the exact redirect and post-logout redirect URIs with the identity provider. Require Authorization Code + PKCE (S256); do not configure a client secret.
5. Configure the API CORS allowlist for the web origin and the identity provider's SPA CORS policy.
6. Run npm ci and npm run dev.

The browser stores OIDC state and the short-lived user session in sessionStorage, not localStorage. A five-minute idle timer clears the local session and rendered workspace. The portal requests fresh authentication. Silent refresh is disabled and the user must sign in again when the session expires. The API remains the authorization authority. The UI never grants a role based on a client-side toggle.

## Workspaces

- Veteran: profile, support cases, recovery plans, social applications, legal intake, employment opportunities/applications and internal partner requests.
- Coordinator: tenant case queue, case assignment, recovery review and the minimized legal assignment queue.
- Social worker: assigned social application review.
- Legal adviser: assigned legal matter queue.
- Administrator/auditor: aggregate analytics; administrator additionally sees connector status.

Clinical and psychological records are not exposed in this client. Consent text for internal employment and partner requests is a technical placeholder and must receive legal review before production use. Partner and employer requests are recorded inside HART only; this client does not send them to external organizations.

## Current limitations

This is an operational client foundation, not a production release. Production requires approved IdP registration and CORS, accessibility/localization review, device/browser security review, CSP and security headers, session lifecycle design, end-to-end testing and independent penetration testing. Some staff workflows have typed API access but not dedicated mobile screens.
