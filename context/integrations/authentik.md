# Integration Contract: Authentik (Forward-Auth & Core API)

> **Status:** Active
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Authenticates incoming users via reverse-proxy-injected Authentik Forward Auth headers, evaluates server-side admin/group RBAC, and enriches user profiles (live avatar URL, display metadata) from Authentik's Core API.
- **Visibility / RBAC:** Authenticated User (profile & RBAC identity on `/api/v1/*`; admin role evaluation required for `/api/v1/admin/*`). `GET /healthz` remains unauthenticated.

## 2. Source, Transport & Configuration

- **Transport:**
  - **Identity & RBAC:** HTTP request headers injected by Nginx Proxy Manager / Authentik Outpost Forward Auth.
  - **Profile / Avatar Lookup:** Outbound HTTP REST (`GET`) to Authentik Core API over the internal `proxy-tier` Docker network.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_AUTHENTIK_URL` — Internal Authentik base URL (e.g., `http://authentik-server:9000`).
  - `CLOCKTOWER_AUTHENTIK_TOKEN` — Read-only Authentik Core API Bearer token (supplied via `.env`; never baked into image or committed).
  - `CLOCKTOWER_AUTHENTIK_USER_PROFILE_URL` — External Authentik user settings URL shown in account menu.
  - `CLOCKTOWER_AUTHENTIK_SIGNOUT_URL` — Single sign-out URL (default: `/outpost.goauthentik.io/sign_out`).
  - `CLOCKTOWER_ADMIN_GROUP` — Authentik group name granting admin privileges (default: `authentik Admins`).
  - `CLOCKTOWER_ADMIN_USER` — Optional designated admin username granting admin privileges when matched exactly.
  - `CLOCKTOWER_AUTHENTIK_CACHE_TTL` — In-memory profile/avatar cache TTL (default: `5m`).
  - Core API Endpoint: `GET {CLOCKTOWER_AUTHENTIK_URL}/api/v3/core/users/?username=<username>` with `Authorization: Bearer <CLOCKTOWER_AUTHENTIK_TOKEN>`.
- **Refresh / Caching Strategy:** Forward-Auth headers are parsed per request (zero caching across callers). Core API user profile lookups are cached server-side in memory per username for `CLOCKTOWER_AUTHENTIK_CACHE_TTL` (`5m`).
- **Write Side-Effects:** None (read-only API token and header inspection).

## 3. Input / Payload Schema

### 3.1 Forward-Auth Request Headers (Ingress)

| Header | Required | Notes |
| :--- | :--- | :--- |
| `X-authentik-username` | Yes | Canonical username; missing or blank fails closed (`401 Unauthorized`). |
| `X-authentik-groups` | No | Pipe-delimited (`\|`) or comma-delimited list of Authentik group names evaluated server-side for RBAC. |
| `X-authentik-name` | No | Display name fallback if Core API is unreachable. |
| `X-authentik-email` | No | User email address fallback if Core API is unreachable. |

### 3.2 Authentik Core API Response (`GET /api/v3/core/users/?username=<username>`)

```json
{
  "pagination": {
    "next": 0,
    "previous": 0,
    "count": 1,
    "current": 1,
    "total_pages": 1,
    "start_index": 1,
    "end_index": 1
  },
  "results": [
    {
      "pk": 2,
      "username": "alice",
      "name": "Alice Admin",
      "is_active": true,
      "email": "alice@example.invalid",
      "avatar": "https://auth.example.invalid/media/user_avatars/alice.png",
      "groups_obj": [
        {
          "pk": "00000000-0000-0000-0000-000000000001",
          "name": "authentik Admins"
        }
      ]
    }
  ]
}
```

### 3.3 Server-Side RBAC & Normalized BFF Identity

- `isAdmin` is `true` if and only if:
  - the user's parsed `X-authentik-groups` contains `CLOCKTOWER_ADMIN_GROUP` (default `authentik Admins`), **or**
  - `CLOCKTOWER_ADMIN_USER` is non-empty and equals `X-authentik-username`.
- `/api/v1/*` rejects missing/empty `X-authentik-username` with `401 Unauthorized`.
- `/api/v1/admin/*` rejects authenticated non-admin callers with `403 Forbidden`.

## 4. Stale, Missing & Error Behavior

- **Missing / empty `X-authentik-username`:** Fail closed immediately with `401 Unauthorized` JSON error; never fall back to an anonymous or default user.
- **Non-admin caller on `/api/v1/admin/*`:** Fail closed with `403 Forbidden`; admin data is never serialized or leaked.
- **Authentik Core API unreachable, unconfigured, `401`/`403`/`5xx`, or empty `results`:** Log a warning without exposing tokens, fall back to header-derived `name`/`email`/`groups`, and return an empty/omitted `avatarUrl` so the UI renders a clean initials/SVG avatar badge (Invariant #10).
- **Malformed Core API JSON:** Discard response, serve fallback header identity + initials/SVG avatar, and avoid poisoning the TTL cache.

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/authentik/users-alice.json` (admin user in `authentik Admins`)
  - `fixtures/authentik/users-bob.json` (standard user in `media-users`)
- **How to exercise locally:** Run `backend/cmd/mockserver` (Phase 3+) or point `CLOCKTOWER_AUTHENTIK_URL` to a local mock server serving `/api/v3/core/users/` backed by `fixtures/authentik/`, and send requests with simulated `X-authentik-*` headers in tests or local dev middleware.
