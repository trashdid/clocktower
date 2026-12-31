# ADR-006: Directory Mount Hardening, Per-User UX Personalization & Smart Polling

- **Status:** Accepted
- **Date:** 2026-12-30

## Context

Production feedback from Ubuntu Linux / Docker Compose deployments (`context/deployment-contract.md`, `context/design-system.md`, `context/invariants.md`, and `ADR-004`) highlighted three practical operational and UX improvements:

1. **Stale Inodes on Atomic Host Updates:** Single-file bind mounts (`services.yaml`, `security.json`, `backups.json`, `updates.json`) bind to a fixed inode at container start. When host scripts or editors update those files via atomic temp-file + `rename()`, the running container continues seeing stale content until restarted.
2. **Everyday Ergonomics for Large Catalogs:** Operators running 15–30+ services (such as the 16-app *ArtCraft Creative Suite*) benefit from persistent Quick Launch favorites, persisted group collapse/expand state, ranked fuzzy `Cmd/Ctrl+K` search, a Privacy Mode blur toggle for sensitive metrics during screen sharing, and quick admin links from service cards straight to container logs.
3. **Polling Efficiency vs. SSE / `ntfy` Complexity:** Currently, `useDashboardData.ts` polls `/api/v1/telemetry` every 5 seconds even when the tab is hidden or the user is not viewing System & Ops. Replacing polling with a unified SSE endpoint (`/api/v1/events`) and a built-in `ntfy` notification drawer right now introduces reverse-proxy buffering issues, idle stream timeouts, vendor lock-in, and Forward Auth session-revocation hazards on long-lived connections.

## Decision

1. **Directory Mount Standard:**
   - Standardize production and dev Compose manifests and `context/deployment-contract.md` on read-only directory mounts (`/config:/config:ro`, `/status:/status:ro`) rather than individual file bind mounts so atomic `rename()` updates on the host are immediately visible inside the container without stale inodes.
2. **Per-User UX Personalization (v1 `localStorage`):**
   - Persist pinned **Quick Launch** favorites (4–8 services, dynamically pruned against the server-side RBAC-filtered catalog), per-user group collapse/expand overrides, and Privacy Mode default in `localStorage` keyed by `me.username` (`clocktower_prefs_<user>_v1`), matching existing `useWidgetPreferences`.
   - Defer optional server-side `/data/prefs/<username>.json` persistence (`v2`) until `v1` proves out; if added later, `/data` must remain strictly optional so `read_only: true` deployments without `/data` continue working cleanly.
     - *Update (2026-12-31, `v0.5.1`):* Implemented as `GET`/`PATCH /api/v1/preferences` backed by optional `CLOCKTOWER_PREFS_DIR` (`/data/prefs` in `deploy/docker-compose.yml`). When `CLOCKTOWER_PREFS_DIR` is unset, the backend falls back cleanly to an in-memory per-user store so `read_only: true` deployments without `/data` continue working without disruption.
3. **Privacy Mode & Fuzzy `Cmd/Ctrl+K`:**
   - Add a global header Privacy Mode eye toggle paired with semantic CSS blur hooks (`data-ct-privacy-mode`, `data-ct-sensitive`) so any sensitive widget or metric can be blurred by default and revealed intentionally.
   - Upgrade `CommandPalette.tsx` from substring `.includes()` matching to lightweight ranked fuzzy search and expose an extensible item-provider hook so pluggable widgets can register searchable entries (e.g., recently played games or Continue Watching items).
4. **Templated Admin Container Log Links:**
   - Provide a generic configurable URL template env var (`CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE`, substituting `{container}` for tools like Dozzle, Portainer, or Grafana/Loki) exposed strictly to admins (`me.isAdmin === true`).
   - Render a subtle quick-inspect action on service cards that have a `container` field, visually highlighted when `containerStatus` is `unhealthy` or `exited`.
5. **View- & Visibility-Aware Polling (Defer SSE & `ntfy` Drawer):**
   - Pause background polling whenever `document.hidden === true`.
   - Pause 5-second `/api/v1/telemetry` and high-frequency admin panel polling when the user is not viewing **System & Ops** (retaining only lightweight/low-frequency or on-demand refresh for the masthead Ops status dot).
   - Explicitly **defer** `/api/v1/events` SSE and a built-in `ntfy` notification drawer until real-time push is a core requirement backed by a provider-agnostic notification interface and a Forward Auth stream-expiry / revalidation design.

## Alternatives Considered

- **Option A — Implement unified SSE (`/api/v1/events`) + built-in `ntfy` drawer now:** Adds stateful background goroutines, reverse-proxy tuning (`X-Accel-Buffering: no`, heartbeat keepalives, 60s timeout handling), vendor coupling to `ntfy`, and a Forward Auth session-revocation gap where long-lived streams continue pushing admin events after SSO logout.
- **Option B — Hardcode Dozzle `/container/<name>` URLs and add `/data/prefs` `:rw` mounts immediately:** Hardcoded `/container/<name>` routes break across Dozzle versions (some expect container ID rather than name) and tie Clocktower to one viewer; requiring a `:rw` `/data` mount complicates minimal hardened deployments.

## Consequences & Contract Updates

- **Positive:** Eliminates stale-inode bugs on atomic config/status swaps; significantly cuts unnecessary polling traffic with minimal code; delivers high-impact daily UX wins while remaining completely provider-agnostic and preserving `read_only: true` hardening.
- **Trade-offs / Risks:** `localStorage` preferences do not roam across browsers/devices until optional `v2` server-side prefs are introduced. SSE-pushed instant alerts remain out of scope for now (admin `list` widgets can surface alert summaries via P0 polling instead).
- **Files in `context/`, `api/`, and `deploy/` to update during Phase 7:**
  - `api/openapi.yaml` (if exposing `containerLogsUrlTemplate` on `/api/v1/admin/shortcuts`)
  - `context/deployment-contract.md` (directory mount standard + `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE`)
  - `context/design-system.md` (Quick Launch row, `data-ct-privacy-mode`, `data-ct-sensitive`, admin container-log action hooks)
  - `context/product-brief.md` (UX personalization, Privacy Mode, templated container log links, smart polling)
  - `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, and `README.md`
