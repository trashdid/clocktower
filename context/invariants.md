# Non-Negotiable Invariants

Every architectural decision, API endpoint, UI component, and pull request must uphold these invariants. Any proposed exception requires an explicit ADR in `work/decisions/`.

---

## Security & Access Control

1. **Server-Side RBAC Enforcement:** Admin authorization and group-based service visibility must be enforced on the backend before serializing any response. Never return admin data or restricted service metadata to unauthorized callers and rely on UI hiding.
2. **Pluggable Identity Trust Model (`ADR-003`):** User identity is resolved server-side through an abstract `auth.Authenticator` interface supporting both **Native OIDC** (`CLOCKTOWER_AUTH_MODE=oidc`, any OpenID Connect provider with encrypted `HttpOnly` session cookies) and **Generic Forward Auth** (`CLOCKTOWER_AUTH_MODE=forward_auth`, configurable reverse-proxy headers such as `Remote-User`, `Remote-Groups`, `Remote-Name`, `Remote-Email`, `Remote-Avatar`). Protected endpoints and admin actions must fail closed (`401`/`403`) if identity is missing, expired, or invalid.
3. **Least-Privilege Docker Access:** Container health lookups must use the read-only `docker-socket-proxy` over `docker-proxynet` (`http://docker-proxy:2375`). Never require mounting `/var/run/docker.sock` directly into the Clocktower container.
4. **No User Data Exposure for Disk Stats:** Checking `/mnt/storage` capacity must not require mounting user storage data; if mounted directly, only an empty stats directory (`/mnt/storage/.stats:/mnt/storage:ro`) is permitted for `statvfs`.
5. **Externalized Secrets:** Secrets (OIDC client secret, session encryption secret, etc.) and environment-specific settings must come strictly from environment variables (`.env`), never committed to git or baked into the container image.

## Deployment & Operations

6. **Single Container Image:** Frontend and backend must be packaged into one Docker image exposing a single HTTP port (e.g., `3000`), with no host ports published directly in production Compose.
7. **Zero-Rebuild Config & Icons:** Service definitions (YAML/JSON) and custom icons must be read from mounted read-only paths at runtime so adding services or icons never requires rebuilding the container image.
8. **Unauthenticated Healthcheck:** `/healthz` must remain accessible without authentication headers or cookies for Docker healthchecks and must not leak sensitive internal state.
9. **No Custom Nginx Lua Scripts:** All `/api/*` endpoints, OIDC/Forward Auth handling, and admin RBAC logic belong inside Clocktower so any reverse proxy stays clean and minimal.

## Reliability & Offsite Development

10. **Graceful Degradation:** Missing, stale, or malformed external inputs (OIDC UserInfo unreachable, missing per-user media JSON, stale backup/security JSON, unreachable `docker-proxy` or weather API) must degrade gracefully in the UI without crashing the dashboard.
11. **Offsite Mockability:** Because Clocktower is developed offsite from the target Ubuntu server, every external boundary (OIDC provider, forward-auth headers, `docker-proxy`, host status JSONs, telemetry, weather) must be cleanly mockable using local fixtures in `fixtures/`.
12. **No Fabricated External Schemas:** Never invent undocumented keys for host-exported JSON files (`security`, `backups`, `updates`, `media highlights`). Check `context/integrations/` first and mark unconfirmed fields as `TBD`.
