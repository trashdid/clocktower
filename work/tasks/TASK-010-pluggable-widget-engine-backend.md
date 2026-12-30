# TASK-010: Pluggable Widget Engine Backend & Hardened Media Proxy (Phase 8)

- **Status:** Planned
- **Owner:** Human / AI Agent
- **Related ADRs:** ADR-002, ADR-003, ADR-005
- **Branch & Release Target:** `phase/8-pluggable-widget-engine-backend` (off `main` after `v0.3.0`; PR -> `main`; additive backend, no standalone release tag — ships in **`v0.4.0`** with Phase 9)

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `work/decisions/ADR-005-pluggable-widget-engine-and-media-proxy.md`
- `context/invariants.md`
- `context/deployment-contract.md`
- `context/integrations/service-catalog.md`
- `context/integrations/media-highlights.md`
- `api/openapi.yaml`
- `backend/internal/catalog/catalog.go`
- `backend/internal/statusfiles/media.go`
- `backend/internal/server/server.go`
- `scripts/check-invariants.sh`

## Scope

- **In scope (branch `phase/8-pluggable-widget-engine-backend`):**
  - Promote `work/decisions/ADR-005-pluggable-widget-engine-and-media-proxy.md` from `Proposed` to `Accepted`.
  - Extend `services.yaml` YAML schema and validation in `backend/internal/catalog/catalog.go` for `service.widget` and top-level `widgets:` (`type: file | http`, `template`, `placement`, `per_user`, `stale_after`, `allowed_groups`, `admin_only`, `sensitive`, `ttl`, `http: { url, headers, fields }`, and `media_proxy` allowlist).
  - Update `api/openapi.yaml` with `GET /api/v1/widgets`, `GET /api/v1/widgets/{id}`, and `GET /api/v1/widgets/{id}/media` (`401` on all, strict `ErrorResponse`, normalized `sourceState` incl. `unconfigured`), and regenerate Go/TS bindings (`make codegen-go && make codegen-ts`).
  - Implement `backend/internal/widgets`:
    - **File-backed provider (`type: file`):** Global `/status/widgets/<id>.json` and per-user `/status/widgets/<id>/<username>.json`, reusing `^[a-zA-Z0-9._-]+$` validation and `os.OpenInRoot` symlink containment; `camelCase` + RFC3339 `updatedAt` + staleness detection.
    - **HTTP proxy provider (`type: http`):** `${ENV_VAR}` interpolation at config load/reload time (missing env marks widget `unconfigured` gracefully without breaking catalog reload; resolved values never logged or returned to clients), JSONPath / `gjson` extraction, `3s` default timeout, `512 KiB` response body cap, disabled cross-host redirect forwarding / stripped sensitive headers, TTL cache, and `singleflight` request deduplication.
    - **Server-side RBAC enforcement:** Derive identity strictly from `auth.Identity` (`ADR-003`), enforce `admin_only` / `allowed_groups` before fetching or serializing, and compute `service.widget` visibility as the stricter intersection of parent group, parent service, and widget `allowed_groups`.
    - **Hardened media proxy (`GET /api/v1/widgets/{id}/media?ref=...`):** Resolve server-issued opaque/HMAC-bound item refs strictly against configured upstream origins (no arbitrary client URLs), allowlist raster `image/*` MIME types only (explicitly block `image/svg+xml`), emit `X-Content-Type-Options: nosniff`, enforce `2 MiB` per-image cap and byte-bounded in-memory LRU cache (`16 MiB` default, configurable).
  - Wire widget endpoints into `backend/internal/server/` and `backend/cmd/clocktower/main.go`.
  - Add sanitized widget fixtures under `fixtures/status/widgets/`, extend `fixtures/services.yaml` and `backend/cmd/mockserver` with sample widget JSON & PNG endpoints, and update `scripts/check-invariants.sh` to register `context/integrations/widgets.md` and validate widget fixtures.
  - Add comprehensive unit, `-race`, and Challenger regression tests covering RBAC intersection, path traversal, `${ENV}` secret non-leakage, redirect header stripping, `singleflight` coalescing, LRU eviction, SVG blocking, timeout/cap handling, and `unconfigured`/`stale`/`error` degradation.
- **Out of scope:**
  - Frontend widget template renderers and UI wiring (Phase 9).
  - Hardcoded app-specific Go adapters (Jellyfin, Firefly III, Immich, RomM, Rankd, Seafile, Dispatcharr) or write/upload proxy endpoints.
  - Companion exporter scripts and `docs/recipes/` presets (Phase 11).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Documentation & Contract Updates

- [ ] Update `work/decisions/ADR-005-pluggable-widget-engine-and-media-proxy.md` status to `Accepted`.
- [ ] Create `context/integrations/widgets.md` following `context/integrations/_template.md` and register it in `context/integrations/CONTEXT.md`.
- [ ] Update `context/integrations/service-catalog.md` (`service.widget`, top-level `widgets:`, and RBAC intersection rules).
- [ ] Update `context/deployment-contract.md` (`/status/widgets` dir, widget timeout/body cap/media LRU env vars, and security note on optional HTTP widget tokens).
- [ ] Update `api/openapi.yaml`, `fixtures/CONTEXT.md`, `deploy/.env.example`, `deploy/docker-compose.yml`, and `deploy/docker-compose.dev.yml`.
- [ ] Write `work/reports/PHASE-8-report.md` and update `work/phase-log.md`.

## Definition of Done

- [ ] New file-backed and HTTP-proxied widgets load via `services.yaml` hot-reload with zero image rebuild.
- [ ] Per-user file widgets isolate `<username>.json` and reject traversal/symlink escapes.
- [ ] HTTP widgets interpolate `${ENV}`, mark missing env as `unconfigured`, cache with `singleflight`, strip auth headers on redirects, and never leak URLs/headers to clients.
- [ ] Media proxy blocks `image/svg+xml`, validates opaque/HMAC refs against allowlisted origins, sets `nosniff`, and enforces per-image and byte-bounded LRU caps.
- [ ] `go test -count=1 -race -cover ./...`, `golangci-lint`, `govulncheck`, all doc updates, and `make ci-local` pass.

## Verification Check (Quality Gate)

- **Check type:** Automated Backend Tests, Race/Security Scans & Contract/Hygiene Gate
- **How to verify:** Run `make codegen-go && make codegen-ts`, `cd backend && go test -count=1 -race -cover ./... && golangci-lint run && GOTOOLCHAIN=go1.26.12 govulncheck ./...`, `make build`, and `make ci-local`.
