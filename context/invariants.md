# Non-Negotiable Invariants

Every architectural decision, API endpoint, UI component, and pull request must uphold these invariants. Any proposed exception requires an explicit ADR in `work/decisions/`.

---

## Security & Access Control

1. **Server-Side RBAC Enforcement:** Admin authorization and group-based service visibility must be enforced on the backend before serializing any response. Never return admin data or restricted service metadata to unauthorized callers and rely on UI hiding.
2. **Forward-Auth Trust Model:** User identity is derived from reverse-proxy-injected Authentik headers (`X-authentik-username`, `X-authentik-groups`, `X-authentik-name`, `X-authentik-email`). Admin endpoints and privileged actions must fail closed if identity headers are missing or invalid.
3. **Least-Privilege Docker Access:** Container health lookups must use the read-only `docker-socket-proxy` over `docker-proxynet` (`http://docker-proxy:2375`). Never require mounting `/var/run/docker.sock` directly into the Clocktower container.
4. **No User Data Exposure for Disk Stats:** Checking `/mnt/storage` capacity must not require mounting user storage data; if mounted directly, only an empty stats directory (`/mnt/storage/.stats:/mnt/storage:ro`) is permitted for `statvfs`.
5. **Externalized Secrets:** API tokens (Authentik read-only token, etc.) and environment-specific settings must come strictly from environment variables (`.env`), never committed to git or baked into the container image.

## Deployment & Operations

6. **Single Container Image:** Frontend and backend must be packaged into one Docker image exposing a single HTTP port (e.g., `3000`), with no host ports published directly in production Compose.
7. **Zero-Rebuild Config & Icons:** Service definitions (YAML/JSON) and custom icons must be read from mounted read-only paths at runtime so adding services or icons never requires rebuilding the container image.
8. **Unauthenticated Healthcheck:** `/healthz` must remain accessible without Authentik headers for Docker healthchecks and must not leak sensitive internal state.
9. **No Custom Nginx Lua Scripts:** All `/api/*` endpoints, Authentik Core API calls, and admin RBAC logic belong inside Clocktower so Nginx Proxy Manager stays a clean reverse proxy with standard Authentik forward-auth headers.

## Reliability & Offsite Development

10. **Graceful Degradation:** Missing, stale, or malformed external inputs (Authentik API unreachable, missing per-user media JSON, stale backup/security JSON, unreachable `docker-proxy` or weather API) must degrade gracefully in the UI without crashing the dashboard.
11. **Offsite Mockability:** Because Clocktower is developed offsite from the target Ubuntu server, every external boundary (forward-auth headers, Authentik API, `docker-proxy`, host status JSONs, telemetry, weather) must be cleanly mockable using local fixtures in `fixtures/`.
12. **No Fabricated External Schemas:** Never invent undocumented keys for host-exported JSON files (`security`, `backups`, `updates`, `media highlights`). Check `context/integrations/` first and mark unconfirmed fields as `TBD`.
