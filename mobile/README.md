# HART Mobile

Expo / React Native application for iOS and Android.

## Implemented client flows

- [Synthetic appointment requests, directory search and opt-in phone push](../docs/SUPPORT_UA.md).

- OIDC Authorization Code + PKCE sign-in through the configured identity provider.
- Foreground-only access tokens held in memory for up to five minutes. Backgrounding discards the workspace. Transient inactive states hide it. Startup attempts to clear legacy SecureStore tokens. Test app-switcher snapshots, biometric prompts and notification permissions on real devices before any pilot.
- Authenticated identity workspace and role display sourced from the API.
- Support request creation and listing.
- Veteran self-service recovery plan creation and controlled lifecycle transitions.
- Social support application creation, listing and withdrawal.
- Legal assistance request intake using a controlled matter-code catalogue and veteran withdrawal.
- Read-only employment opportunity discovery.
- Access tokens are sent only to the configured HTTPS HART API origin. The app does not directly connect to government registries or partner systems.

## Configuration

Set these public build-time values in the local Expo environment:

- EXPO_PUBLIC_OIDC_ISSUER — trusted OpenID Connect issuer URL.
- EXPO_PUBLIC_OIDC_CLIENT_ID — public native application client ID registered with PKCE enabled.
- EXPO_PUBLIC_HART_API_URL — HTTPS base URL for HART API.

Register the hart:// redirect URI with the identity provider. The provider must allow Authorization Code + PKCE and must not require a client secret in the native application. Never place client secrets or service credentials in EXPO_PUBLIC_* variables.

## Run

```bash
npm ci
npm run typecheck
npx expo start
```

## Current boundary

This is an implemented native client foundation, not a feature-complete production mobile product. Coordinator/admin queues and case assignment, offline synchronization, push notifications, biometric step-up, secure attachment upload, localization, accessibility validation, app-store signing and device-level security testing remain outstanding. Clinical and psychological records are not exposed in the mobile client. The app is not approved for real veteran data until the backend and production security gates are completed.
