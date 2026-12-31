# ADR-005: Pluggable Two-Tier Widget Engine & Hardened Media Proxy

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

Operators deploying Clocktower want richer per-app and per-user dashboard insights—such as Paperless-ngx inbox counts, Immich library statistics and memories, Jellyfin Continue Watching and Now Playing, Firefly III personal finance snapshots, RomM recently played games, Seafile storage quotas, and Dispatcharr stream counts—without rebuilding the Docker image.

At the same time, Clocktower's non-negotiable constraints (`context/invariants.md`, `context/product-brief.md`, `context/integrations/service-catalog.md`, and `work/decisions/ADR-004-widget-sidebar-and-ops-view.md`) prohibit bloating the static single-container Go binary with dozens of hardcoded, app-specific API clients. Many target apps also require *per-user* credentials (for example, Firefly III Personal Access Tokens, Immich Memories API keys, Seafile user tokens, or divergent Jellyfin user IDs). Storing per-user credentials inside Clocktower would break its minimal, stateless, read-only security posture and widen blast radius dramatically.

## Decision

1. **Two-Tier Declarative Widget Engine (`services.yaml`):**
   - **Tier 1 — File-Backed Widgets (`type: file`, zero-credential default):** Reads normalized JSON files from `/status/widgets/<widget-id>.json` (global) or `/status/widgets/<widget-id>/<username>.json` (per-user, strictly validating `username` against `^[a-zA-Z0-9._-]+$` and enforcing `os.OpenInRoot` / symlink containment, matching `backend/internal/statusfiles/media.go`). Payloads use `camelCase` keys, RFC3339 `updatedAt`, normalized `sourceState` (`ok | stale | missing | error | unconfigured`), optional `sensitive: true`, `badge`, `metrics[]`, `progress[]`, and `items[]`.
   - **Tier 2 — HTTP-Proxied Widgets (`type: http`, server-side cached):** Supports declarative `url`, `${ENV_VAR}` interpolation at config parse/reload time (if a referenced variable is missing, mark the widget `unconfigured` gracefully without breaking catalog reload; resolved secrets are never logged or serialized to the browser), JSONPath / `gjson` `fields[]` extraction (`format`, `tone`), server-side TTL caching with `singleflight` deduplication, a `3s` default request timeout, a `512 KiB` response body cap, and **disabled cross-host redirect forwarding** (or stripped sensitive headers such as `Authorization` and `Cookie` on redirect) so secrets can never leak to another host.
2. **Placements & Built-In Templates:**
   - Support both service-card micro-widgets (`service.widget`) and standalone dashboard widgets (top-level `widgets:` with `placement: sidebar | top | above-groups | below-groups`).
   - Ship 5 tokenized (`--ct-*`, `data-ct-*`) UI templates: `stat-badges`, `progress`, `kv`, `list`, and `media-row`.
3. **Strict Server-Side RBAC (Provider-Agnostic):**
   - Derive caller identity exclusively from `auth.Identity` (`ADR-003`, working identically across `oidc` and `forward_auth`).
   - Enforce `admin_only` and `allowed_groups` server-side before fetching upstream data or serializing responses.
   - For `service.widget`, effective visibility MUST be the stricter intersection of parent group, parent service, and widget `allowed_groups`—a widget may never widen access beyond its parent service or group.
4. **Hardened Media / Thumbnail Proxy (`GET /api/v1/widgets/{id}/media?ref=...`):**
   - Resolve only server-issued opaque or HMAC-bound item references against upstream origins explicitly allowlisted by the widget's configuration; never proxy arbitrary client-supplied URLs.
   - Allowlist safe raster `image/*` MIME types only (**explicitly block `image/svg+xml`** to prevent stored/reflected XSS) and always emit `X-Content-Type-Options: nosniff`.
   - Enforce a per-image size cap (`2 MiB`) and a byte-bounded in-memory LRU cache (`16 MiB` default, configurable) to remain comfortably inside Clocktower's `256 MB` container memory budget.
5. **No Hardcoded App Adapters or Write Proxies in Core:**
   - Do **not** bake app-specific Go clients (Jellyfin, Firefly III, Immich, RomM, Rankd, Seafile, Dispatcharr) or multipart write/upload proxies (such as a Paperless-ngx PDF upload modal) into the Clocktower binary.
   - Deliver app integrations as decoupled `services.yaml` HTTP presets and companion exporter scripts documented under `docs/recipes/`.

## Alternatives Considered

- **Option A — Hardcoded Go adapters per app + per-user secret vault inside Clocktower:** Increases maintenance burden whenever upstream APIs change, requires a persistent encrypted secret store, breaks stateless `read_only` simplicity, and dramatically expands credential blast radius.
- **Option B — File-backed widgets only (no HTTP proxy tier):** Maximally isolated with zero upstream credentials in Clocktower, but forces operators to maintain external cron/sidecar scripts even for simple single-token global KPI endpoints (such as Paperless-ngx document counts or Immich server statistics).

## Consequences & Contract Updates

- **Positive:** Generalized, zero-rebuild widget extensibility without bloating the binary; preserves strict server-side RBAC and `256 MB` memory budget; cleanly handles per-user apps via decoupled exporters while supporting declarative HTTP KPIs for global endpoints.
- **Trade-offs / Risks:** Operators who opt into `type: http` widgets with API tokens over `proxy-tier` intentionally expand Clocktower's `.env` threat model compared to a zero-token posture. Mitigated by keeping `type: file` as the zero-secret default, interpolating secrets strictly server-side, never logging resolved URLs/headers, stripping credentials across redirects, and blocking SVG in the media proxy.
- **Files in `context/`, `api/`, `deploy/`, and `fixtures/` to update during Phases 8–9 & 11:**
  - `api/openapi.yaml` (`GET /api/v1/widgets`, `GET /api/v1/widgets/{id}`, `GET /api/v1/widgets/{id}/media`, normalized `sourceState` incl. `unconfigured`)
  - `context/integrations/widgets.md` (new shelf contract)
  - `context/integrations/CONTEXT.md` (register `widgets.md`)
  - `context/integrations/service-catalog.md` (`service.widget` and top-level `widgets:` schema + RBAC intersection rules)
  - `context/deployment-contract.md` (widget mount path, HTTP timeouts/caps, media cache env vars)
  - `context/design-system.md` (widget template & privacy DOM hooks)
  - `context/product-brief.md` (pluggable two-tier widget engine overview)
  - `fixtures/CONTEXT.md` (sanitized widget fixtures)
  - `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, and `README.md`
