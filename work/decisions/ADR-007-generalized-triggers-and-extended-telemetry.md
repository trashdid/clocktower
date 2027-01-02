# ADR-007: Generalized Whitelisted Admin Trigger Actions & Extended Host Telemetry JSON

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

Two operational gaps surfaced after deploying Clocktower `v0.2.1` on an Ubuntu home server (`context/invariants.md`, `context/deployment-contract.md`, `context/integrations/service-updates.md`, `context/integrations/host-telemetry-weather.md`, and `ADR-002`):

1. **One-Click Host Automation Beyond Updates:** The existing `updates-refresh.trigger` pattern safely notifies a host systemd `.path` unit without giving Clocktower Docker write access or shell execution. Operators want the same safe pattern generalized for additional admin actions (for example, triggering backup verification or asset rescans).
2. **Drive S.M.A.R.T. & iGPU / QSV Telemetry:** Operators want HDD S.M.A.R.T. temperatures/health (e.g., `/mnt/storage` drives) and Intel iGPU/QSV load alongside existing CPU temperature and disk capacity inside **System & Ops → Host Vitals**. Reading S.M.A.R.T. or GPU performance counters directly from inside the container would require mounting `/dev/*` devices and granting `CAP_SYS_RAWIO` / `CAP_PERFMON`, violating `cap_drop: [ALL]` and `distroless:nonroot`.

## Decision

1. **Generalized Whitelisted Admin Trigger Actions:**
   - Extend `services.yaml` with an optional top-level `actions:` list (`id`, `label`, `description`, `trigger_file`, `cooldown`, optional `confirm`).
   - All actions are strictly **`admin_only: true`**, enforced server-side (`401`/`403`) before touching the filesystem.
   - `trigger_file` must be a single safe filename matching `^[a-zA-Z0-9._-]+$` (no `/`, `\`, `..`, or NUL bytes), resolved strictly inside `CLOCKTOWER_TRIGGERS_DIR` (default `/triggers`) with symlink escape protection.
   - Expose `GET /api/v1/admin/actions` and `POST /api/v1/admin/actions/{id}` returning `202 Accepted`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `429 Too Many Requests` (per-action in-memory cooldown debounce), or `500 Internal Server Error`.
   - Reuse the existing atomic `0600` temp-file + `fsync` + `rename` writer (`backend/internal/statusfiles/updates.go`) and retain `POST /api/v1/admin/updates/refresh` for backwards compatibility.
   - **Post-Trigger Burst-Polling:** After `202 Accepted` on `POST /api/v1/admin/updates/refresh` or `POST /api/v1/admin/actions/{id}`, the frontend captures the current status snapshot's `lastUpdated` timestamp and runs a short burst poll (every `2–3s` for up to `30s`, displaying an in-progress `"Checking..."` state) that stops automatically as soon as `lastUpdated` changes—eliminating the up-to-120s delay before host systemd output reflects in the UI.
   - **Optional Whitelisted Local Webhook Mode:** Consider supporting an optional config-driven local HTTP webhook action type (`type: webhook` alongside `type: trigger_file`) for operators who want synchronous runner responses while keeping `read_only: true`, `cap_drop: [ALL]`, and zero shell execution inside Clocktower.
   - **Webhook mode outcome (Phase 11):** Evaluated and deferred. Only `trigger_file` actions ship; webhooks would introduce outbound request/SSRF and credential surface. Post-trigger burst-polling delivers the responsiveness goal.
2. **Optional Extended Telemetry JSON Merge (`smartDisks` & `gpu`):**
   - Extend `TelemetryResponse` with optional nullable `smartDisks[]` (drive label/device, temperature Celsius, health status, optional power-on hours / wear metrics) and `gpu` (utilization percent, engine/QSV percent, temperature Celsius, label) fields.
   - Support an optional `:ro` host-exported JSON file (`CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`, e.g. `/status/telemetry-extra.json`) merged alongside live direct `/proc`, sysfs, and `statvfs` reads—and also accept the same optional fields in `CLOCKTOWER_TELEMETRY_JSON_PATH` during full-JSON fallback mode.
   - Never require `/dev/sd*`, `/dev/dri/*`, `CAP_SYS_RAWIO`, `CAP_PERFMON`, `smartctl`, or `intel_gpu_top` inside the Clocktower container. When absent, stale, or malformed, omit the fields gracefully (`null` / empty) without affecting core Host Vitals.

## Alternatives Considered

- **Option A — Direct in-container S.M.A.R.T. / GPU device access and `docker-proxy` exec actions:** Violates `cap_drop: [ALL]`, `read_only: true`, `distroless:nonroot`, and Invariant #3 (least-privilege read-only Docker access).
- **Option B — Expose S.M.A.R.T. and GPU solely as standalone P0 widgets:** Feasible with zero schema changes, but splits core hardware vitals away from the unified `System & Ops → Host Vitals` workspace defined in `ADR-004`.

## Consequences & Contract Updates

- **Positive:** Preserves Clocktower's strict container hardening (`cap_drop: [ALL]`, zero shell execution, zero Docker writes) while enabling arbitrary admin-safe systemd triggers and rich drive/GPU observability inside Host Vitals.
- **Trade-offs / Risks:** Operators who want S.M.A.R.T. or iGPU telemetry must run a lightweight host exporter script/timer writing `/status/telemetry-extra.json` atomically (template provided in `docs/recipes/` during Phase 12).
- **Files in `context/`, `api/`, `deploy/`, and `fixtures/` to update during Phase 11:**
  - `api/openapi.yaml` (`GET /api/v1/admin/actions`, `POST /api/v1/admin/actions/{id}`, optional `smartDisks[]` and `gpu` on `TelemetryResponse`)
  - `context/integrations/admin-actions.md` (new shelf contract)
  - `context/integrations/service-updates.md` (cross-reference generalized trigger framework)
  - `context/integrations/host-telemetry-weather.md` (`CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`, `smartDisks[]`, `gpu`)
  - `context/integrations/CONTEXT.md` (register `admin-actions.md`)
  - `context/deployment-contract.md` (`CLOCKTOWER_TRIGGERS_DIR`, `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`)
  - `context/design-system.md` (Host Vitals extended hardware hooks & admin actions panel hooks)
  - `context/product-brief.md` (generalized admin actions & extended hardware vitals)
  - `fixtures/CONTEXT.md`, `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, and `README.md`
