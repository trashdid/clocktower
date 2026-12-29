# TASK-005: Backend Integrations — Docker Health, Telemetry, Weather & Status Adapters (Phase 3)

- **Status:** Done
- **Owner:** AI Agent (Coordinator + Parallel Workers)
- **Related ADRs:** ADR-001, ADR-002, ADR-003 (`work/decisions/ADR-003-pluggable-provider-agnostic-auth.md`)

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `work/decisions/ADR-003-pluggable-provider-agnostic-auth.md`
- `context/invariants.md`
- `context/integrations/authentication.md`
- `context/integrations/docker-socket-proxy.md`
- `context/integrations/host-telemetry-weather.md`
- `context/integrations/media-highlights.md`
- `context/integrations/security-ips.md`
- `context/integrations/backup-dr.md`
- `context/integrations/service-updates.md`
- `api/openapi.yaml`

## Scope

- **In scope (branch `phase/3-backend-integrations`):**
  - Implement `internal/dockerhealth`: read-only `docker-socket-proxy` client (`http://docker-proxy:2375`) with TTL cache matching container names from `services.yaml` (YAML).
  - Implement `internal/telemetry`: direct container reads of `/proc/stat`, `/proc/meminfo`, `/proc/uptime`, `statvfs` (`/` and `/mnt/storage`), `:ro` sysfs thermal/hwmon CPU temp (cool/warm/hot bands), `:ro` NIC sysfs `rx_bytes`/`tx_bytes` throughput with optional JSON fallback, and cached OpenMeteo weather client.
  - Implement `internal/statusfiles`: **pluggable Go parser adapters** whose raw host-exported JSON input schemas remain explicitly marked **`TBD`** (per Invariant #12) for **Media Highlights** (per-user matched to authenticated username with path sanitization), **Security & IPS**, **Backup & DR** (including `Stale` threshold detection), and **Service Updates**, plus atomic debounced trigger-file writing on `POST /api/v1/admin/updates/refresh`.
  - Preserve existing Phase 2 core behavior including `services.yaml` catalog RBAC and runtime `GET /custom.css` override support (`CLOCKTOWER_CUSTOM_CSS_PATH`, single `:ro` file, 512 KiB cap) for the **Clocktower Default** theme.
  - Build `backend/cmd/mockserver` serving a mock OIDC IdP per `ADR-003` using `fixtures/auth/` (discovery, JWKS, `authorize` with PKCE `S256`, `token`, `userinfo`, `end-session`), `docker-socket-proxy` (`fixtures/docker/`), and OpenMeteo (`fixtures/weather/`), plus degraded-state unit/integration tests (stale/malformed JSON, missing sysfs, unreachable upstreams, unwritable trigger path) and an automated local smoke check.
  - Produce `work/reports/PHASE-3-report.md` and update `work/phase-log.md`.
- **Out of scope:**
  - React frontend UI (Phase 4/5) and production Docker/Compose files (Phase 6).
  - Inventing unconfirmed host JSON keys outside `TBD` adapter boundaries (Invariant #12).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Definition of Done

- [x] `internal/dockerhealth` and `internal/telemetry` read live health, `/proc`, `statvfs`, `:ro` sysfs, and OpenMeteo with graceful degradation on missing/unreachable inputs.
- [x] `internal/statusfiles` implements pluggable adapters with `TBD` raw host-exported JSON input schemas for Media Highlights, Security/IPS, Backup/DR, and Service Updates, strictly enforcing per-user media isolation and admin-only visibility on `/api/v1/admin/*`.
- [x] `POST /api/v1/admin/updates/refresh` atomically writes a debounced trigger file for admin callers and fails closed (`401`/`403`) otherwise.
- [x] `services.yaml` catalog loading and `GET /custom.css` (`CLOCKTOWER_CUSTOM_CSS_PATH`, 512 KiB cap, Clocktower Default theme override) remain intact and tested.
- [x] `backend/cmd/mockserver`, degraded-state tests, and end-to-end backend smoke check pass `go test -race -cover ./...`, `golangci-lint`, `govulncheck`, invariants, and hygiene.
- [x] `work/reports/PHASE-3-report.md` written and `work/phase-log.md` updated.

## Verification Check (Quality Gate)

- **Check type:** Automated Test, Mock Smoke Script, Security Scan & Hygiene Gate
- **How to verify:** Run `cd backend && go test -race -cover ./... && golangci-lint run && govulncheck ./...`, run the local `mockserver` + `clocktower` smoke script asserting all user & admin endpoints, and run `bash scripts/check-invariants.sh && bash scripts/check-repo-hygiene.sh`.
