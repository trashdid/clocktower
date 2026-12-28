# ADR-003: Pluggable Provider-Agnostic Authentication (Native OIDC & Generic Forward Auth)

- **Status:** Accepted
- **Date:** 2026-12-28

## Context

Initial Clocktower contracts (`context/invariants.md`, `context/deployment-contract.md`, `context/integrations/authentik.md`) and Phase 2's `internal/auth` package coupled authentication directly to Authentik:

- Hardcoded Authentik Forward Auth header names (`X-authentik-username`, `X-authentik-groups`, `X-authentik-name`, `X-authentik-email`).
- An Authentik-specific Core API client (`GET /api/v3/core/users/?username=...`) for avatar and display metadata lookup.
- Authentik-specific environment variable names (`CLOCKTOWER_AUTHENTIK_*`) and defaults (`authentik Admins`, `/outpost.goauthentik.io/sign_out`).

To make Clocktower usable natively by any self-hosted operator regardless of identity provider (Keycloak, Authentik, Authelia, Pocket ID, Okta, Auth0, Entra ID, Google, Kanidm, Zitadel, Dex, `oauth2-proxy`, Traefik/Caddy/Nginx Forward Auth, etc.), authentication must be abstracted behind a provider-agnostic interface with zero IdP-specific API clients.

## Decision

1. **Abstract `auth.Authenticator` Interface:**
   - All HTTP middleware (`RequireAuth`, `OpenAPISecurityMiddleware`) and API handlers depend exclusively on `auth.Authenticator` and canonical `auth.Identity` (`Username`, `DisplayName`, `Email`, `AvatarURL`, `Groups`, `IsAdmin`), never on a specific identity provider.
   - Server-side RBAC (`ComputeIsAdmin`, `RequireAdmin`, `catalog.FilterForUser`) operates purely on canonical `Identity.Username` and `Identity.Groups` using `CLOCKTOWER_ADMIN_GROUP` (default `admins`) and `CLOCKTOWER_ADMIN_USER`.
2. **Two First-Class Pluggable Modes (`CLOCKTOWER_AUTH_MODE`):**
   - **`forward_auth` (default):** Stateless reverse-proxy header authentication with fully configurable header names (`CLOCKTOWER_AUTH_HEADER_USER`, `CLOCKTOWER_AUTH_HEADER_GROUPS`, `CLOCKTOWER_AUTH_HEADER_NAME`, `CLOCKTOWER_AUTH_HEADER_EMAIL`, `CLOCKTOWER_AUTH_HEADER_AVATAR`) and configurable group delimiters (`CLOCKTOWER_AUTH_GROUP_DELIMITERS`, default `|,`). Default headers follow standard reverse-proxy conventions (`Remote-User`, `Remote-Groups`, `Remote-Name`, `Remote-Email`, `Remote-Avatar`), and operators using Authentik, Authelia, `oauth2-proxy`, or custom gateways simply configure the header names via env vars.
   - **`oidc`:** Native OpenID Connect Relying Party implemented directly in Go's standard library (`crypto/rsa`, `crypto/ecdsa`, `crypto/ed25519`, `crypto/aes`/`cipher.GCM`) with zero external OIDC/JWT library dependencies:
     - OIDC Discovery (`/.well-known/openid-configuration`) and cached JWKS with automatic refresh on key rotation (`RS256/384/512`, `PS256/384/512`, `ES256/384/512`, `EdDSA`).
     - Authorization Code + PKCE (`S256`), `state` and `nonce` CSRF/replay protection in a short-lived encrypted `HttpOnly` transaction cookie.
     - Configurable claim mapping (`CLOCKTOWER_OIDC_CLAIM_USER`, `CLOCKTOWER_OIDC_CLAIM_GROUPS` supporting dot-path nested claims such as `realm_access.roles`, `CLOCKTOWER_OIDC_CLAIM_NAME`, `CLOCKTOWER_OIDC_CLAIM_EMAIL`, `CLOCKTOWER_OIDC_CLAIM_AVATAR`).
     - Optional UserInfo endpoint enrichment (`CLOCKTOWER_OIDC_SKIP_USERINFO=false` by default) to populate `picture`, `name`, `email`, or `groups` omitted from compact ID tokens.
     - AES-256-GCM encrypted `HttpOnly; SameSite=Lax` session cookie (`CLOCKTOWER_OIDC_SESSION_SECRET`, `CLOCKTOWER_OIDC_SESSION_TTL`, `CLOCKTOWER_OIDC_COOKIE_NAME`, `CLOCKTOWER_OIDC_COOKIE_SECURE`).
     - Provider-mounted auth routes: `GET /auth/login`, `GET /auth/callback`, `GET|POST /auth/logout` (with optional RP-Initiated Logout via `end_session_endpoint`).
     - Protected `/api/v1/*` endpoints continue to fail closed with `401 Unauthorized` JSON `ErrorResponse` (never redirecting API calls to HTML login pages).
3. **Remove Provider-Specific Profile API Client:**
   - Drop `AuthentikClient` and all `CLOCKTOWER_AUTHENTIK_*` environment variables.
   - Avatar and profile metadata come natively from OIDC claims (`picture` / UserInfo) or the configured Forward Auth avatar header (`CLOCKTOWER_AUTH_HEADER_AVATAR`), with graceful fallback to server-computed initials (`ComputeInitials`) when absent.
4. **Update Invariant #2 & Contracts:**
   - Supersede Authentik-specific wording in Invariant #2 (`context/invariants.md`) with the provider-agnostic **Pluggable Identity Trust Model** (`oidc` or `forward_auth`, always failing closed on `/api/v1/*` and `/api/v1/admin/*`).

## Alternatives Considered

- **Generic Forward Auth only:** Keeps Clocktower stateless, but forces every user who only has an OIDC provider (Keycloak, Pocket ID, Okta, Google, etc.) to deploy and maintain an external Forward Auth proxy (`oauth2-proxy`, Authelia, Authentik Outpost).
- **Native OIDC only:** Removes reverse-proxy Forward Auth support for homelab deployments that already terminate SSO at Nginx Proxy Manager, Traefik, or Caddy.
- **Third-party Go OIDC / JWT libraries (`coreos/go-oidc`, `golang.org/x/oauth2`):** Adds external dependency and CVE surface; implementing standard OIDC Discovery + JWKS + PKCE + AES-GCM cookies directly with Go 1.26's standard library keeps dependencies minimal and `govulncheck` clean.

## Consequences & Contract Updates

- **Positive:**
  - Any self-hosted or enterprise user can deploy Clocktower natively with any OIDC provider or any Forward Auth proxy using environment variables alone.
  - Zero vendor-specific code, API tokens, or default group names remain in the codebase.
  - Zero new Go dependencies added to `backend/go.mod`.
- **Trade-offs / Risks:**
  - Operators deploying `oidc` mode across restarts should set `CLOCKTOWER_OIDC_SESSION_SECRET` (otherwise an ephemeral random key is generated at startup and existing sessions require re-login after restart).
  - Reverse-proxy operators using Authentik Forward Auth now configure `CLOCKTOWER_AUTH_HEADER_USER=X-authentik-username` (and corresponding group/name/email headers) explicitly in `.env` instead of relying on Authentik-specific hardcoded defaults.
- **Files in `context/` and repo updated:**
  - `context/invariants.md`
  - `context/product-brief.md`
  - `context/deployment-contract.md`
  - `context/CONTEXT.md`
  - `context/integrations/authentication.md` (replaces `context/integrations/authentik.md`)
  - `context/integrations/CONTEXT.md`
  - `api/openapi.yaml`
  - `scripts/check-invariants.sh`
  - `fixtures/services.yaml`, `fixtures/auth/*` (replaces `fixtures/authentik/*`), `fixtures/CONTEXT.md`
  - `AGENTS.md`, `README.md`
