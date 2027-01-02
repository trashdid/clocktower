# TASK-012: Generalized Admin Trigger Actions & Extended Host Telemetry (Phase 11)

- **Status:** Done
- **Owner:** Human / AI Agent
- **Related ADRs:** ADR-002, ADR-004, ADR-007, ADR-008
- **Branch & Release Target:** `phase/11-generalized-actions-and-extended-telemetry` (off `main` after `v0.5.0` / Phase 10 `TASK-014`; PR -> `main`; ships in **`v0.6.0`** with Phase 12)

## Reconciliation Note (v0.5.1 deviation)

This brief predates `v0.5.1`, which added `GET`/`PATCH /api/v1/preferences` (`backend/internal/prefs/store.go`), `CLOCKTOWER_PREFS_DIR`, and an optional `/data:rw` mount. Phase 11 deviates as follows:

- The prefs store is left untouched (no duplication). New write paths (`CLOCKTOWER_TRIGGERS_DIR`) reuse the same hardened pattern: `0600` temp file + `fsync` + `rename`, strict single-segment filename validation, and symlink containment (`filepath.EvalSymlinks` base dir + `Rel` escape check + `Lstat` symlink-target rejection).
- `/triggers:rw` and `/data:rw` remain two independent scoped mounts; no new mounts are introduced.
- The optional `type: webhook` action mode is evaluated and **deferred** (see ADR-007): it would add outbound SSRF/credential surface; file triggers plus burst-polling meet the goal.
- The raw `telemetry-extra.json` exporter schema is a provisional decoder behind an interface; marked `TBD` per Invariant #12 in `context/integrations/`.

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `work/decisions/ADR-007-generalized-triggers-and-extended-telemetry.md`
- `work/decisions/ADR-008-slim-tower-rail-home-apps-split-and-ui-primitives.md`
- `context/invariants.md`
- `context/deployment-contract.md`
- `context/integrations/service-updates.md`
- `context/integrations/host-telemetry-weather.md`
- `api/openapi.yaml`
- `backend/internal/statusfiles/updates.go`
- `backend/internal/telemetry/telemetry.go`
- `frontend/src/components/ui/`
- `frontend/src/components/OpsWorkspace.tsx`
- `frontend/src/components/TelemetryBar.tsx`

## Scope

- **In scope (branch `phase/11-generalized-actions-and-extended-telemetry`):**
  - Promote `work/decisions/ADR-007-generalized-triggers-and-extended-telemetry.md` from `Proposed` to `Accepted`.
  - Extend `services.yaml` validation with optional top-level `actions:` (`id`, `label`, `description`, safe single-segment `trigger_file`, per-action `cooldown`, optional `confirm`, strictly `admin_only: true`).
  - Update `api/openapi.yaml` with `GET /api/v1/admin/actions`, `POST /api/v1/admin/actions/{id}` (`401`/`403`/`404`/`429`/`202`/`500`, retaining `POST /api/v1/admin/updates/refresh` for backwards compatibility), and optional nullable `smartDisks[]` and `gpu` fields on `TelemetryResponse`; regenerate Go/TS code (`make codegen-go && make codegen-ts`).
  - Implement backend generalized trigger writer (`CLOCKTOWER_TRIGGERS_DIR`, default `/triggers`, safe filename `^[a-zA-Z0-9._-]+$`, symlink containment, atomic `0600` temp-file + `fsync` + `rename`, per-action in-memory debounce cooldown).
  - Implement optional `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH` (default `/status/telemetry-extra.json`) reader merged alongside live direct `/proc`, sysfs, and `statvfs` telemetry (and also supported inside `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback mode), degrading gracefully when absent, stale, or malformed.
  - Surface authorized admin trigger actions in `OpsWorkspace.tsx` and `CommandPalette.tsx` (optional confirmation dialog when `confirm: true`, cooldown/status feedback, zero DOM/network leakage for non-admins), reusing Phase 10's (`TASK-014`) shared `frontend/src/components/ui/` primitives (`Button`, `IconButton`, `SectionHeading`, `Skeleton`), single-row Ops header, `≥44px`/`≥36px` hit targets, and `≥11px` type floor.
  - Add post-trigger burst-polling (`2–3s` for up to `30s`, stopping as soon as `lastUpdated` advances with an in-progress `"Checking..."` state) for both `POST /api/v1/admin/updates/refresh` and `POST /api/v1/admin/actions/{id}` on top of Phase 10's fixed `usePollingQuery` / `TelemetryBar` loading states so host systemd outputs appear quickly instead of waiting for the 120s poll interval; evaluate optional whitelisted local webhook mode (`type: webhook` alongside `type: trigger_file`) for synchronous runner responses per `ADR-007`.
  - Render HDD S.M.A.R.T. drive temps/health and iGPU/QSV utilization panels in `TelemetryBar.tsx` (gracefully hidden when `smartDisks`/`gpu` are null or absent), reusing Phase 10's shared `SectionHeading` / `Skeleton` primitives, type ramp, and neutral loading states.
  - Add sanitized fixture `fixtures/telemetry/host-metrics-extra.json`, update `scripts/check-invariants.sh` to register `context/integrations/admin-actions.md`, and add Go `-race` tests, Vitest tests, and Playwright E2E checks (`403` non-admin, `202`/`429` trigger creation, extended telemetry UI).
- **Out of scope:**
  - Mounting `/dev/sd*`, `/dev/dri/*`, or adding `CAP_SYS_RAWIO` / `CAP_PERFMON` / shell execution.
  - Host exporter scripts and systemd `.path`/`.service` recipe templates (Phase 12).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Documentation & Contract Updates

- [x] Update `work/decisions/ADR-007-generalized-triggers-and-extended-telemetry.md` status to `Accepted`.
- [x] Create `context/integrations/admin-actions.md` following `context/integrations/_template.md` and register it in `context/integrations/CONTEXT.md`.
- [x] Update `context/integrations/service-updates.md` (reference generalized trigger framework while keeping `updates-refresh.trigger` compatible).
- [x] Update `context/integrations/host-telemetry-weather.md` (`CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`, `smartDisks[]`, `gpu`).
- [x] Update `context/deployment-contract.md`, `context/design-system.md`, `context/product-brief.md`, `api/openapi.yaml`, `fixtures/CONTEXT.md`, `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, and `README.md`.
- [x] Write `work/reports/PHASE-11-report.md` and update `work/phase-log.md`.

## Definition of Done

- [x] Admin trigger actions are config-driven in `services.yaml`, strictly `admin_only: true`, reject traversal filenames, enforce per-action cooldowns (`429`), and write atomically (`0600`) inside `CLOCKTOWER_TRIGGERS_DIR`.
- [x] Existing `POST /api/v1/admin/updates/refresh` remains fully backwards compatible.
- [x] Triggering `POST /api/v1/admin/updates/refresh` or `POST /api/v1/admin/actions/{id}` starts a bounded burst poll (`2–3s` up to `30s`) that stops as soon as `lastUpdated` updates in the UI.
- [x] Optional `smartDisks[]` and `gpu` merge cleanly into `/api/v1/telemetry` and render gracefully in `TelemetryBar` without requiring privileged container capabilities or `/dev` mounts.
- [x] Non-admin callers receive `403` on `/api/v1/admin/actions*` and see zero action DOM/requests.
- [x] All Go, frontend, E2E, doc updates, and `make ci-local` checks pass.

## Verification Check (Quality Gate)

- **Check type:** Automated Backend + Frontend + Playwright E2E + Hygiene Gate
- **How to verify:** Run `make codegen-go && make codegen-ts`, `cd backend && go test -count=1 -race ./... && golangci-lint run && GOTOOLCHAIN=go1.26.12 govulncheck ./...`, `cd frontend && npm run lint && npm run typecheck && npm run test && npm run test:e2e`, and `make ci-local`.
