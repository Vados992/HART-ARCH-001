# HART Mobile

Expo / React Native application foundation for iOS and Android.

## Implemented
- Native Expo application structure and TypeScript strict mode.
- OAuth 2.0 Authorization Code flow with PKCE through the configured OpenID Connect discovery document.
- Access-token storage using iOS Keychain / Android Keystore through Expo SecureStore; no password collection.
- API client for the authenticated profile, support case listing and support case creation.
- Role-aware workspace label based on server-returned roles. The mobile app does not simulate or grant roles.

## Configuration

Set these public build-time values in the local Expo environment:

- `EXPO_PUBLIC_OIDC_ISSUER` — trusted OpenID Connect issuer URL.
- `EXPO_PUBLIC_OIDC_CLIENT_ID` — public native application client ID registered with PKCE enabled.
- `EXPO_PUBLIC_HART_API_URL` — HTTPS base URL for HART API.

Register the `hart://` redirect URI with the identity provider. The provider must allow Authorization Code + PKCE and must not require a client secret in the native application. Never place client secrets or service credentials in `EXPO_PUBLIC_*` variables.

## Run

```bash
npm install
npm run typecheck
npx expo start
```

## Current boundary

This is a working mobile client foundation, not a feature-complete production mobile product. It currently exposes the identity workspace and basic support-case flow only. Offline synchronization, push notifications, device attestation, biometric step-up, accessibility validation, localization, full coordinator/admin workflows, clinical/psychological screens, app-store signing and device-level security testing remain outstanding. Sensitive clinical and psychological records are not exposed in the mobile client.
