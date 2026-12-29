# Integration Contract: Authentication & Identity (Pluggable OIDC / Forward Auth)

> **Status:** Active (`ADR-003`)
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Authenticates incoming users via a provider-agnostic `auth.Authenticator` abstraction supporting both **Native OIDC** (any standard OpenID Connect provider) and **Generic Forward Auth** (any reverse-proxy auth gateway), and evaluates server-side admin/group RBAC.
- **Visibility / RBAC:** Authenticated User (profile & RBAC identity on `/api/v1/*`; admin role evaluation required for `/api/v1/admin/*`). `GET /healthz`, `GET /icons/{filename}`, `GET /custom.css`, and (in `oidc` mode) `/auth/login`, `/auth/callback`, `/auth/logout` remain unauthenticated.

## 2. Source, Transport & Configuration

### 2.1 Mode Selection & Common Settings

- `CLOCKTOWER_AUTH_MODE` — `forward_auth` (default) or `oidc`.
- `CLOCKTOWER_ADMIN_GROUP` — Group name granting admin privileges (default: `admins`). Set to empty string to disable group-based admin matching.
- `CLOCKTOWER_ADMIN_USER` — Optional designated admin username granting admin privileges when matched exactly.
- `CLOCKTOWER_AUTH_PROFILE_URL` — Optional external user profile/settings URL surfaced in `GET /api/v1/me` (`profileUrl`).
- `CLOCKTOWER_AUTH_SIGNOUT_URL` — Sign-out URL surfaced in `GET /api/v1/me` (`signOutUrl`). Defaults to `/logout` in `forward_auth` mode and `/auth/logout` in `oidc` mode.

### 2.2 Mode A: Generic Forward Auth (`CLOCKTOWER_AUTH_MODE=forward_auth`)

- **Transport:** HTTP request headers injected by any trusted reverse proxy or Forward Auth gateway (Authelia, Authentik, `oauth2-proxy`, Pomerium, Traefik, Caddy, Nginx, etc.).
- **Environment Variables:**
  - `CLOCKTOWER_AUTH_HEADER_USER` — Canonical username header (default: `Remote-User`).
  - `CLOCKTOWER_AUTH_HEADER_GROUPS` — Delimited groups header (default: `Remote-Groups`). Multiple header lines per RFC 9110 §5.3 are combined and deduplicated.
  - `CLOCKTOWER_AUTH_HEADER_NAME` — Display name header (default: `Remote-Name`).
  - `CLOCKTOWER_AUTH_HEADER_EMAIL` — Email header (default: `Remote-Email`).
  - `CLOCKTOWER_AUTH_HEADER_AVATAR` — Optional avatar URL header (default: `Remote-Avatar`). Many reverse-proxy auth gateways (such as Authentik Forward Auth) do not emit an avatar header by default; map it explicitly to a full `https://` URL (or proxy-accessible path permitted by the reverse proxy's `img-src` CSP) or leave unset for initials fallback.
  - `CLOCKTOWER_AUTH_GROUP_DELIMITERS` — Characters used to split group header values (default: `|,`).
- **Refresh / Caching Strategy:** Stateless per-request parsing (zero caching across callers).
- **Write Side-Effects:** None.

### 2.3 Mode B: Native OIDC (`CLOCKTOWER_AUTH_MODE=oidc`)

- **Transport:** Standard OpenID Connect 1.0 Authorization Code + PKCE (`S256`) over HTTPS/HTTP (`/.well-known/openid-configuration`, JWKS, token endpoint, optional UserInfo endpoint, optional `end_session_endpoint`).
- **Environment Variables:**
  - `CLOCKTOWER_OIDC_ISSUER_URL` — *(Required)* OIDC issuer base URL for discovery.
  - `CLOCKTOWER_OIDC_CLIENT_ID` — *(Required)* OAuth2/OIDC client identifier.
  - `CLOCKTOWER_OIDC_CLIENT_SECRET` — *(Optional)* Client secret for confidential clients (omit for public PKCE clients; always redacted from logs).
  - `CLOCKTOWER_OIDC_REDIRECT_URL` — *(Required)* Full callback URL pointing to Clocktower's `/auth/callback` route.
  - `CLOCKTOWER_OIDC_SCOPES` — Space- or comma-separated scopes (default: `openid profile email groups`).
  - `CLOCKTOWER_OIDC_SESSION_SECRET` — *(Recommended)* Secret string used to derive the AES-256-GCM session cookie encryption key (always redacted from logs; if unset, an ephemeral random key is generated at startup).
  - `CLOCKTOWER_OIDC_SESSION_TTL` — Encrypted session cookie lifetime (default: `12h`).
  - `CLOCKTOWER_OIDC_COOKIE_NAME` — Session cookie name (default: `clocktower_session`).
  - `CLOCKTOWER_OIDC_COOKIE_SECURE` — `auto` (default; `true` when `CLOCKTOWER_OIDC_REDIRECT_URL` uses `https://`), `true`, or `false`.
  - `CLOCKTOWER_OIDC_CLAIM_USER` — Primary claim for canonical username (default: `preferred_username`, falling back to `email`, then `sub`).
  - `CLOCKTOWER_OIDC_CLAIM_GROUPS` — Claim path for groups (default: `groups`; supports JSON string arrays, delimited strings, and dot-separated nested paths such as `realm_access.roles`).
  - `CLOCKTOWER_OIDC_CLAIM_NAME` — Claim path for display name (default: `name`).
  - `CLOCKTOWER_OIDC_CLAIM_EMAIL` — Claim path for email (default: `email`).
  - `CLOCKTOWER_OIDC_CLAIM_AVATAR` — Claim path for avatar URL (default: `picture`).
  - `CLOCKTOWER_OIDC_SKIP_USERINFO` — Skip optional UserInfo enrichment call (`true`/`false`, default: `false`).
  - `CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL` — Optional redirect URI passed to the IdP `end_session_endpoint` on logout.
  - `CLOCKTOWER_OIDC_HTTP_TIMEOUT` — Timeout for outbound IdP HTTP calls (default: `10s`).
- **Mounted Auth Routes (`oidc` mode):**
  - `GET /auth/login` — Initiates Authorization Code + PKCE (`S256`) flow with encrypted `state`/`nonce`/`verifier` transaction cookie and optional validated relative `return_to` path.
  - `GET /auth/callback` — Verifies `state`, exchanges code + PKCE verifier, validates ID token JWS (`RS256/384/512`, `PS256/384/512`, `ES256/384/512`, `EdDSA`), checks `iss`/`aud`/`exp`/`nbf`/`nonce`, optionally merges UserInfo claims, writes encrypted `HttpOnly` session cookie, and redirects to `return_to` (default `/`).
  - `GET /auth/logout` & `POST /auth/logout` — Clears session cookie and redirects to IdP `end_session_endpoint` (when advertised) or `CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL` / `/`.
- **Refresh / Caching Strategy:** OIDC discovery metadata and JWKS keys are cached in memory and automatically refreshed when an unknown `kid` is encountered.

## 3. Input / Payload Schema

### 3.1 Forward-Auth Request Headers (Default Names)

| Setting | Default Header | Required | Notes |
| :--- | :--- | :---: | :--- |
| `CLOCKTOWER_AUTH_HEADER_USER` | `Remote-User` | Yes | Canonical username; missing or blank fails closed (`401 Unauthorized`). |
| `CLOCKTOWER_AUTH_HEADER_GROUPS` | `Remote-Groups` | No | Delimited list of group names (`CLOCKTOWER_AUTH_GROUP_DELIMITERS`, default `\|,`). |
| `CLOCKTOWER_AUTH_HEADER_NAME` | `Remote-Name` | No | Display name; falls back to username when omitted. |
| `CLOCKTOWER_AUTH_HEADER_EMAIL` | `Remote-Email` | No | User email address. |
| `CLOCKTOWER_AUTH_HEADER_AVATAR` | `Remote-Avatar` | No | Optional avatar URL; omitted/blank falls back to initials badge. |

### 3.2 Standard OIDC ID Token / UserInfo Claims (Example)

```json
{
  "sub": "00000000-0000-0000-0000-000000000001",
  "preferred_username": "alice",
  "name": "Alice Admin",
  "email": "alice@example.test",
  "picture": "https://idp.home.example.test/avatars/alice.png",
  "groups": ["admins", "artcraft"]
}
```

### 3.3 Server-Side RBAC & Normalized BFF Identity

- `isAdmin` is `true` if and only if:
  - the user's canonical `Groups` contains `CLOCKTOWER_ADMIN_GROUP` (default `admins`), **or**
  - `CLOCKTOWER_ADMIN_USER` is non-empty and equals `Username`.
- `/api/v1/*` rejects missing/invalid identity (missing header in `forward_auth` mode, or missing/expired/tampered session cookie in `oidc` mode) with `401 Unauthorized` JSON `ErrorResponse`.
- `/api/v1/admin/*` rejects authenticated non-admin callers with `403 Forbidden` JSON `ErrorResponse`.

## 4. Stale, Missing & Error Behavior

- **Missing / invalid identity:** Fail closed immediately with `401 Unauthorized` JSON error; never fall back to an anonymous or default user.
- **Non-admin caller on `/api/v1/admin/*`:** Fail closed with `403 Forbidden`; admin data is never serialized or leaked.
- **OIDC UserInfo unreachable or returns error:** Log a warning without exposing tokens and continue with verified ID token claims (graceful degradation, Invariant #10).
- **Missing avatar claim / header:** Return `avatarUrl: null` and server-computed `initials` so the UI renders a clean initials/SVG avatar badge.
- **Open-redirect protection:** `return_to` on `/auth/login` is accepted only for safe relative paths starting with `/` (rejecting `//`, scheme-prefixed URLs, and backslashes).

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/auth/userinfo-alice.json` (admin user in `admins` + `artcraft` groups with `picture` URL)
  - `fixtures/auth/userinfo-bob.json` (standard user in `media-users` group with `picture: null` for initials fallback and RBAC stripping)
- **How to exercise locally:**
  - In `forward_auth` mode: send requests with configured headers (default `Remote-User`, `Remote-Groups`, `Remote-Name`, `Remote-Email`, `Remote-Avatar`).
  - In `oidc` mode: point `CLOCKTOWER_OIDC_ISSUER_URL` at an in-process or local mock OIDC server serving discovery, JWKS, token, and UserInfo backed by `fixtures/auth/`.
