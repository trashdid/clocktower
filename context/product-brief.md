# Product Brief — Clocktower

Clocktower is a lightweight, config-driven, self-hosted server homepage web application replacing `gethomepage/homepage`, deployed as a single Docker container behind Nginx Proxy Manager (OpenResty) and Authentik SSO.

---

## 1. Authentication, Identity & Access Control

- **Forward-Auth Native:** Trusts verified Authentik Forward Auth headers injected by Nginx Proxy Manager (`X-authentik-username`, `X-authentik-groups`, `X-authentik-name`, `X-authentik-email`).
- **Live Profile Lookup:** Backend queries Authentik's Core API (internal URL + read-only API token from environment variables) to retrieve the signed-in user's live avatar and profile metadata, with a clean initials/SVG fallback when unavailable.
- **Server-Side RBAC:**
  - Admin privileges are determined exclusively on the backend using configured admin group(s) (e.g., `authentik Admins`) or a designated admin username.
  - Service cards and sections support optional group/role-based visibility filtered on the server so users only receive and see items they are permitted to access.
- **Account Actions:** Direct links to Authentik user profile/avatar settings and single sign-out (`/outpost.goauthentik.io/sign_out`).

## 2. Core User Interface & Features

- **Personalized Hero / Header:**
  - Time-of-day greeting, user avatar with online indicator, live local clock/date, and dynamic page title.
- **Categorized Service Launcher:**
  - Config-driven groups and service cards containing: name, description, URL, icon, optional Docker container name, and optional allowed groups.
  - Initial catalog scale: ~25 services across 3 groups (*Media*, *Cloud & Storage*, and a 16-app *ArtCraft Creative Suite*).
  - **Live Container Health:** Backend queries a read-only `docker-socket-proxy` (`http://docker-proxy:2375`) to display live running/unhealthy status on each linked service card.
  - **Scalable UX:** Handles large groups gracefully (e.g., collapsible/filterable sections, quick search, or command palette).
- **Per-User Media Highlights Strip:**
  - Reads per-user streaming highlight JSON files (exported by a host cron job from Streamystats/Jellyfin) matched to the signed-in username.
  - Displays hours watched / plays, movies & episodes completed, top/last watched title, and quick links to full stats & Wrapped.
- **System Telemetry & Weather Bar:**
  - Live host telemetry: CPU usage, memory usage, disk capacity for `/` and `/mnt/storage`, network throughput, CPU temperature (with cool/warm/hot thresholds), and uptime.
  - Ingestion mode (to be finalized via ADR): read host stats directly (`/proc` + `/mnt/storage` mount) or consume a mounted read-only JSON metrics file exported by a host daemon.
  - Local weather widget (e.g., OpenMeteo), cached server-side.

## 3. Admin-Only Operations & Observability

> Strictly enforced on the backend; completely absent from API responses and UI for non-admin users.

- **Security & IPS Monitor:**
  - Summary status pill + detail modal/view backed by a mounted JSON file.
  - Shows Fail2Ban jails, active bans, ban history, flagged probes, CrowdSec collaborative IPS status/decisions, and GeoIP2 edge filter drops.
- **Backup & DR Monitor:**
  - Summary status pill (`OK` / `Stale` / `Error`) + detail view backed by a mounted JSON file.
  - Shows nightly cross-drive Restic backup status, repository sizes (HDD & NVMe tiers), weekly verify drill status, and errors.
- **Service Update Monitor:**
  - Summary status pill (pending update count) + detail view backed by a mounted JSON file.
  - Lists outdated/unpinned services with release links and notes.
  - Includes an **on-demand refresh trigger** (e.g., writing a trigger file to a mounted path watched by systemd on the host).
- **Admin Tool Shortcuts:**
  - Quick-launch links to external admin tools (metrics dashboard and live container logs).

## 4. Extensibility Goal

- Adding or editing services, groups, or custom icons must be purely config/asset-driven via mounted paths—never requiring a Docker image rebuild.
