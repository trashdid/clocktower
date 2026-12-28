# Product Brief — Clocktower

Clocktower is a lightweight, config-driven, self-hosted server homepage web application replacing `gethomepage/homepage`, deployed as a single Docker container behind Nginx Proxy Manager (OpenResty) and Authentik SSO.

---

## 1. Authentication, Identity & Access Control

- **Forward-Auth Native:** Trusts verified Authentik Forward Auth headers injected by Nginx Proxy Manager (`X-authentik-username`, `X-authentik-groups`, `X-authentik-name`, `X-authentik-email`).
- **Live Profile Lookup:** Backend queries Authentik's Core API (internal URL + read-only API token from environment variables) to retrieve the signed-in user's live avatar and profile metadata, with a clean initials/SVG fallback when unavailable.
- **Server-Side RBAC:**
  - Admin privileges are determined exclusively on the backend using configured admin group(s) (default `authentik Admins`) or a designated admin username.
  - Service cards and sections support optional group/role-based visibility filtered on the server so users only receive and see items they are permitted to access.
- **Account Actions:** Direct links to Authentik user profile/avatar settings and single sign-out (`/outpost.goauthentik.io/sign_out`).

## 2. Core User Interface & Features

- **Default Theme & Runtime CSS Override:**
  - Ships with the built-in **Clocktower Default** dark glassmorphic theme (`data-ct-theme="default"`), powered by `--ct-*` CSS custom properties and semantic `data-ct-*` DOM hooks (`context/design-system.md`).
  - Supports zero-rebuild runtime theme overrides via a **single optional read-only `custom.css` file** (`CLOCKTOWER_CUSTOM_CSS_PATH`, served at `GET /custom.css` with a 512 KiB / `524,288` B cap and safe `200 OK` empty comment fallback when unmounted).
- **Personalized Hero / Header:**
  - Time-of-day greeting, user avatar with online indicator, live local clock/date, and dynamic page title.
- **Categorized Service Launcher (`services.yaml`):**
  - Config-driven **YAML (`services.yaml`)** groups and service cards containing: `id`, `name`, `description`, `url`, `icon`, optional Docker `container` name, optional `allowed_groups`, `collapsed`, and `open_in_new_tab`.
  - Initial catalog scale: 25 services across 3 groups (*Media*, *Cloud & Storage*, and a collapsible 16-app *ArtCraft Creative Suite*).
  - **Live Container Health:** Backend queries a read-only `docker-socket-proxy` (`http://docker-proxy:2375`) to display live container health (`running`, `healthy`, `unhealthy`, `exited`, `unknown`, `none`) on each linked service card.
  - **Scalable UX:** Handles large groups gracefully with collapsible/filterable sections, instant search, and a `Cmd/Ctrl+K` command palette.
- **Per-User Media Highlights Strip:**
  - Reads per-user streaming highlight JSON files (exported by a host cron job from Streamystats/Jellyfin) matched strictly to the authenticated username via a pluggable Go adapter (raw host JSON schema marked **`TBD`** until real server samples are provided).
  - Displays hours watched / plays, movies & episodes completed, top/last watched title, and quick links to full stats & Wrapped, with graceful empty/missing/stale degradation.
- **System Telemetry & Weather Bar:**
  - Live host telemetry per `ADR-002`: direct container reads of `/proc/stat`, `/proc/meminfo`, `/proc/uptime`, `statvfs` on `/` and `/mnt/storage` (via empty `.stats` probe mount), `:ro` sysfs CPU temperature (`/sys/class/thermal` / `/sys/class/hwmon` with cool/warm/hot bands), and `:ro` scoped host NIC stats (`rx_bytes`/`tx_bytes` with optional JSON fallback).
  - Local weather widget (OpenMeteo), cached server-side.

## 3. Admin-Only Operations & Observability

> Strictly enforced on the backend (`401`/`403`); completely absent from API responses and UI for non-admin users. Raw host-exported JSON schemas remain explicitly marked **`TBD`** behind pluggable Go adapters, exposing normalized status responses with `sourceState` (`ok | stale | missing | error`).

- **Security & IPS Monitor:**
  - Summary status pill + accessible detail modal backed by a mounted `:ro` JSON file.
  - Surfaces Fail2Ban jails, active bans, ban history, flagged probes, CrowdSec collaborative IPS status/decisions, and GeoIP2 edge filter drops.
- **Backup & DR Monitor:**
  - Summary status pill (`ok` / `stale` / `error`) + detail modal backed by a mounted `:ro` JSON file.
  - Surfaces nightly cross-drive Restic backup status, repository sizes (HDD & NVMe tiers), weekly verify drill status, and errors.
- **Service Update Monitor:**
  - Summary status pill (pending update count) + detail modal backed by a mounted `:ro` JSON file.
  - Lists outdated/unpinned services with release links and notes.
  - Includes an **on-demand refresh trigger** (atomically writing a debounced trigger file to a scoped `:rw` mount watched by systemd on the host).
- **Admin Tool Shortcuts:**
  - Quick-launch links to external admin tools (metrics dashboard and live container logs).

## 4. Extensibility Goal

- Adding or editing services (`services.yaml`), groups, custom icons (`CLOCKTOWER_ICONS_DIR`), or theme overrides (`CLOCKTOWER_CUSTOM_CSS_PATH`) is purely config/asset-driven via mounted `:ro` paths—never requiring a Docker image rebuild.
