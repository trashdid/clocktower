# Clocktower Widget Recipes, Exporters & Host Ops Templates

Decoupled, copy-paste-ready presets, companion exporter scripts, and systemd unit templates for Clocktower.

- **Not baked into the Go binary:** Everything under `docs/recipes/` is excluded from the Docker build context via `.dockerignore` (`docs/`).
- **Sanitized placeholders only:** All URLs use placeholder domains such as `home.example.test`, and all tokens use `${ENV_VAR}` references. Never commit real tokens, IPs, or personal domains.
- **Canonical contracts:**
  - Widget engine & media proxy: [`context/integrations/widgets.md`](../../context/integrations/widgets.md)
  - Generalized admin trigger actions: [`context/integrations/admin-actions.md`](../../context/integrations/admin-actions.md)
  - Extended host telemetry (`smartDisks` / `gpu`): [`context/integrations/host-telemetry-weather.md`](../../context/integrations/host-telemetry-weather.md)

## Security & Placement Model

- **Two widget tiers (`ADR-005`):**
  - **`type: file` (zero-credential default):** Companion scripts or systemd timers write normalized `camelCase` JSON atomically to `/status/widgets/<id>/<username>.json` (or `/status/widgets/<id>.json` for global widgets). Clocktower stays completely free of per-user API tokens.
  - **`type: http` (server-side cached opt-in):** Clocktower reads API tokens strictly from `.env` via `${ENV_VAR}` interpolation at catalog reload time. Missing env vars mark the widget `unconfigured` gracefully without breaking reload; resolved URLs and headers are never logged or returned to clients, and cross-host redirects are blocked.
- **Home / Apps placements (`ADR-008`):**
  - Standalone placements (`sidebar`, `top`, `above-groups`, `below-groups`) all consolidate onto the responsive **Home Widget Canvas** (`/`).
  - `service.widget` entries render compact micro-badges directly on `/apps` service cards (and pinned **Quick Launch** cards on `/`).
- **Host ownership & atomic writes:**
  - `/status` is mounted read-only (`:ro`) into Clocktower. Exporters write to a temp file on the same filesystem, flush/sync, set permissions (`0644` for host-to-container `:ro` reads, or `0600` when owned by UID `65532`), and atomically `mv`/`rename` into place so Clocktower's inode-safe reload never sees partial JSON.
  - `/triggers` is mounted `:rw` and **must** be owned by UID/GID `65532:65532` (`distroless:nonroot`) so Clocktower can write `0600` trigger files atomically under `read_only: true`.

## Index

### 1. P0 HTTP `services.yaml` Presets (`http-presets/`)

| App | File | Template & Placement | Notes |
| :--- | :--- | :--- | :--- |
| **Paperless-ngx** | [`http-presets/paperless-ngx.yaml`](http-presets/paperless-ngx.yaml) | `stat-badges` (`service-card` + Home) | Inbox + Total Docs; intentionally **no upload proxy** (`ADR-005`) |
| **Immich** | [`http-presets/immich.yaml`](http-presets/immich.yaml) | `stat-badges` (Home + admin job queue) | Library counts + `admin_only: true` ML/transcode queue |
| **Jellyfin Now Playing** | [`http-presets/jellyfin-now-playing.yaml`](http-presets/jellyfin-now-playing.yaml) | `stat-badges` / `list` (Home) | Active `/Sessions` streams |
| **Dispatcharr** | [`http-presets/dispatcharr.yaml`](http-presets/dispatcharr.yaml) | `stat-badges` / `list` (Home) | Live TV active streams / tuner status |
| **RomM** | [`http-presets/romm.yaml`](http-presets/romm.yaml) | `stat-badges` (`service-card` + Home) | Platforms, ROM count, and total library size |

### 2. Companion Per-User File-Backed Exporters (`exporters/`)

All scripts validate required env vars, use safe quoting and `mktemp` + `chmod` + `mv -f` atomic writes, and emit normalized `camelCase` JSON matching `context/integrations/widgets.md` §3.1.

| App | Script | Template | Flags |
| :--- | :--- | :--- | :--- |
| **Jellyfin Continue Watching** | [`exporters/jellyfin-continue-watching.sh`](exporters/jellyfin-continue-watching.sh) | `media-row` | `per_user: true`, `media_proxy.allowed_origins` |
| **Firefly III** | [`exporters/firefly-iii.sh`](exporters/firefly-iii.sh) | `kv` / `progress` | `per_user: true`, `sensitive: true` |
| **Immich "On This Day"** | [`exporters/immich-memories.sh`](exporters/immich-memories.sh) | `media-row` | `per_user: true`, `media_proxy.allowed_origins` |
| **Seafile Storage Quota** | [`exporters/seafile-quota.sh`](exporters/seafile-quota.sh) | `progress` | `per_user: true` |
| **RomM Recently Played** | [`exporters/romm-recently-played.sh`](exporters/romm-recently-played.sh) | `media-row` / `list` | `per_user: true` |
| **Custom App Template** | [`exporters/custom-app-template.sh`](exporters/custom-app-template.sh) | Any template | Generic starter (e.g., bespoke apps such as Rankd) |

See [`exporters/systemd-and-compose.md`](exporters/systemd-and-compose.md) for matching `services.yaml` snippets, systemd `.service`/`.timer` units, and an optional sidecar Compose pattern.

### 3. Host Telemetry Extra & Admin Trigger Units (`host-ops/`)

| File | Purpose |
| :--- | :--- |
| [`host-ops/README.md`](host-ops/README.md) | Host installation guide, UID `65532` permissions, and burst-polling overview |
| [`host-ops/export-telemetry-extra.sh`](host-ops/export-telemetry-extra.sh) | Collects `smartctl` HDD stats + Intel iGPU/QSV telemetry -> atomic `/status/telemetry-extra.json` |
| [`host-ops/clocktower-telemetry-extra.service`](host-ops/clocktower-telemetry-extra.service) | Systemd oneshot unit for `export-telemetry-extra.sh` |
| [`host-ops/clocktower-telemetry-extra.timer`](host-ops/clocktower-telemetry-extra.timer) | Runs telemetry-extra export every 2 minutes |
| [`host-ops/clocktower-trigger@.path`](host-ops/clocktower-trigger@.path) | Parameterized systemd `.path` watcher for `/triggers/%i.trigger` |
| [`host-ops/clocktower-trigger@.service`](host-ops/clocktower-trigger@.service) | Parameterized systemd `.service` handler consuming trigger files safely |
