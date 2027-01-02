<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/clocktower-logo-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/clocktower-logo-light.svg" />
  <img alt="Clocktower" src="docs/assets/clocktower-logo-dark.svg" width="368" />
</picture>

<p><strong>A hardened, config-driven self-hosted server homepage with server-side RBAC, pluggable authentication, live container health, and unified host observability.</strong></p>

<p>
  <img alt="Go 1.26 + React 19 / TypeScript" src="https://img.shields.io/badge/Go_1.26_%2B_React_19_%2F_TS-131617?style=flat-square&labelColor=0D0F10&color=7EB39A" />
  <img alt="~20 MB distroless:nonroot" src="https://img.shields.io/badge/~20_MB-distroless%3Anonroot-7FA6BF?style=flat-square&labelColor=131617" />
  <img alt="Native OIDC & Forward Auth" src="https://img.shields.io/badge/Auth-Native_OIDC_%26_Forward_Auth-C9A86A?style=flat-square&labelColor=131617" />
  <a href="LICENSE"><img alt="License: GPL-3.0" src="https://img.shields.io/badge/License-GPL--3.0-7EB39A?style=flat-square&labelColor=131617" /></a>
</p>

</div>

---

## What is Clocktower?

Clocktower is a single-container, self-hosted server homepage designed as an alternative to `gethomepage/homepage` with stronger security boundaries, deeper host observability, and zero-rebuild extensibility. It pairs a static Go backend and embedded React SPA inside a ~20 MB `distroless:nonroot` image—eliminating reverse-proxy Lua scripts, direct Docker socket mounts, and client-side-only access hiding.

### Key Features

- **Strict Server-Side RBAC:** Group-scoped services (`allowed_groups`) and host telemetry (`CLOCKTOWER_TELEMETRY_GROUPS`) are filtered on the backend before serialization. Unauthorized callers receive zero admin DOM, zero admin fetches, and fail-closed `401`/`403` API responses.
- **Pluggable Authentication (`ADR-003`):** Run as a **Native OIDC** Authorization Code + PKCE relying party with AES-256-GCM encrypted `HttpOnly` session cookies, or use stateless **Generic Forward Auth** headers from any reverse proxy or auth gateway.
- **Zero-Rebuild Extensibility:** Edit `services.yaml` (live-reloaded via inode/mtime/size check on `:ro` directory mounts), drop custom SVGs/PNGs into `/config/icons` (served dynamically at `/icons/{filename}`), or mount a single optional `custom.css` override over the **Clocktower Default** theme (512 KiB safety cap).
- **UX Personalization & Smart Polling (`ADR-006`):** Server-persisted per-user preferences (`GET`/`PATCH /api/v1/preferences`, atomic `/data/prefs/<username>.json` with `localStorage` cache and in-memory fallback when unmounted) sync pinned **Quick Launch** favorites (up to 8, dynamically RBAC-pruned), service group collapse overrides, default landing view, widget customization, and the masthead **Privacy Mode** eye toggle across tabs and sessions. `Cmd/Ctrl+K` uses ranked fuzzy search with an extensible item hook, while polling pauses on hidden tabs and suspends 5-second host telemetry outside **System & Ops**.
- **Pluggable Two-Tier Widget Engine (`ADR-005`):** Declare zero-rebuild `type: file` (default, `/status/widgets`) or server-side cached `type: http` widgets (`${ENV_VAR}` interpolation, TTL/`singleflight`, redirect safety) in `services.yaml` across 5 built-in templates (`stat-badges`, `progress`, `kv`, `list`, `media-row`), 5 placements (`sidebar`, `top`, `above-groups`, `below-groups`, `service-card` micro-badges), a hardened raster-only media proxy (blocks `image/svg+xml`), and searchable `Cmd/Ctrl+K` widget items.
- **Slim Left Tower Rail, Hybrid Home/Apps Split & Unified System & Ops Hub (`ADR-004`, `ADR-007`, `ADR-008`):** A slim persistent Left Tower (`~248px` desktop, compact sticky top bar on mobile) hosts the brand mark, chronometer/greeting, primary navigation (`Home` / `Apps` / RBAC-gated `System & Ops`), `⌘K` trigger, and consolidated Radix **Avatar Account Menu** (`Refresh`, `Privacy Mode`, `Customize Widgets`, `Default Landing`, `Profile`, `Sign out`). **`Home`** (`/`) combines pinned **Quick Launch** favorites with a responsive multi-column **Widget Canvas** (Weather, Personal Media, and all standalone pluggable widgets) and auto-falls back directly to **`Apps`** (`/apps`) when a user has zero visible widgets. Authorized admins and telemetry groups access the single-row **`System & Ops`** hub (`/ops/*`)—combining Host Vitals (with optional S.M.A.R.T. drives and iGPU/QSV panels), Security & IPS, Backup & DR, Service Updates (with debounced refresh trigger, post-trigger burst-polling, and `Unpinned / skipped` count breakdown), config-driven **Host Actions** (`services.yaml` `actions:`), external shortcuts (inline at `>=1400px` / `"Tools ▾"` dropdown below `1400px`), and templated per-container log deep-links.
- **Least-Privilege Container Health:** Queries a read-only `docker-socket-proxy` over an internal bridge network (`docker-proxynet`) to display live container states (`healthy`, `running`, `unhealthy`, `exited`, `unknown`, `none`) without ever mounting the host Docker socket.
- **Hardened Single-Container Packaging:** Multi-stage static Go `1.26` (`CGO_ENABLED=0`) + React `19` / TypeScript SPA on `gcr.io/distroless/static-debian12:nonroot` (~20 MB, UID/GID `65532`, `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, unauthenticated `GET /healthz`, and built-in `--healthcheck`).

---

## Architecture & Security Posture

Clocktower enforces strict network, filesystem, and identity boundaries so the container holds minimal privileges on your server:

```mermaid
flowchart LR
  Proxy["Reverse Proxy (proxy-tier)"] -->|"HTTP :3000"| CT["Clocktower Container (UID 65532, read_only)"]
  CT -->|"Read-only HTTP :2375 (docker-proxynet)"| DSP["docker-socket-proxy"]
  CT -.->|"Optional OIDC & OpenMeteo"| Ext["OIDC IdP / OpenMeteo API"]
  Cfg["Host Config & Icons (:ro)"] --> CT
  Status["Host Status JSONs & Optional Sysfs (:ro)"] --> CT
  CT -->|"Atomic 0600 trigger write (:rw)"| Trig["/triggers (UID 65532 -> systemd path unit)"]
  CT -->|"Atomic 0600 prefs write (:rw, opt.)"| Data["/data/prefs (UID 65532)"]
```

- **Zero published host ports** in production Compose (`deploy/docker-compose.yml`); all ingress enters through your reverse proxy on `proxy-tier`.
- **No direct Docker socket mount and no host networking:** Container health uses read-only `docker-socket-proxy` over `docker-proxynet`.
- **Minimal read-only mounts:** Config, icons, optional `custom.css`, status JSONs, and optional telemetry probes are mounted `:ro`. Bulk disk capacity reads use an empty probe directory (`/mnt/storage/.stats:/mnt/storage:ro`) so user data is never exposed.
- **Scoped writable mounts:** Only `/triggers` (owned by UID/GID `65532` for debounced atomic writes to `updates-refresh.trigger`) and optional `/data` (owned by UID/GID `65532` for atomic per-user preference JSON files under `/data/prefs`) are mounted `:rw`. If `CLOCKTOWER_PREFS_DIR` is unset, Clocktower falls back cleanly to in-memory preference storage under `read_only: true`.

---

## Deployment Guide (Docker Compose)

### 1. Prerequisites

1. **Create the external Docker bridge networks:**

   ```bash
   docker network create proxy-tier
   docker network create docker-proxynet
   ```

2. **Deploy a read-only `docker-socket-proxy`** (such as `tecnativa/docker-socket-proxy` with `CONTAINERS=1` and all write/exec flags disabled) attached to `docker-proxynet` with service/container name `docker-proxy` on port `2375`.

3. **Prepare host directories and trigger ownership:**

   ```bash
   mkdir -p deploy/config/icons deploy/status/media deploy/triggers deploy/data
   sudo chown 65532:65532 deploy/triggers deploy/data
   ```

> [!IMPORTANT]
> `deploy/triggers` and `deploy/data` **must** be writable by UID/GID `65532` (distroless `nonroot`) so Clocktower can perform atomic temp-file + rename (`0600`) writes to `/triggers/updates-refresh.trigger` and `/data/prefs/<username>.json` while running with `read_only: true`.

### 2. Quickstart

1. **Create your environment file** from the template (never commit `deploy/.env`):

   ```bash
   cp deploy/.env.example deploy/.env
   ```

   Edit `deploy/.env` to set your auth mode, RBAC groups, weather coordinates, and host paths. By default, `deploy/docker-compose.yml` pulls `ghcr.io/trashdid/clocktower:latest`; for reproducible production upgrades, pin a semantic release tag such as `ghcr.io/trashdid/clocktower:v1.0.0` via `CLOCKTOWER_IMAGE`.

2. **Create `deploy/config/services.yaml`** (see the minimal example below or start from [`fixtures/services.yaml`](fixtures/services.yaml)).

3. **Start Clocktower:**

   ```bash
   docker compose -f deploy/docker-compose.yml up -d
   ```

### 3. Reverse Proxy Notes

- Attach your reverse proxy (Nginx Proxy Manager, Traefik, Caddy, etc.) to `proxy-tier` and proxy requests to `http://clocktower:3000`.
- **No host ports** need to be exposed on the Clocktower container, and **no Nginx Lua scripts** are required—Clocktower serves both its embedded SPA and `/api/v1/*` directly.
- `GET /healthz` is intentionally unauthenticated for Docker healthchecks (`CMD ["/usr/local/bin/clocktower", "--healthcheck"]`).
- In **Forward Auth** mode, ensure your reverse proxy strips any client-supplied identity headers before injecting verified ones.
- In **Native OIDC** mode, forward `X-Forwarded-Proto: https` (for `CLOCKTOWER_OIDC_COOKIE_SECURE=auto`) and ensure the container can reach your OIDC issuer over `proxy-tier`.

---

## Authentication Setup (`ADR-003`)

Select your authentication backend via `CLOCKTOWER_AUTH_MODE`.

### Mode A: Generic Forward Auth (`CLOCKTOWER_AUTH_MODE=forward_auth`)

Default mode. Clocktower reads verified identity headers injected by your reverse proxy:

| Env Var | Default Header | Purpose |
| :--- | :--- | :--- |
| `CLOCKTOWER_AUTH_HEADER_USER` | `Remote-User` | Unique username (required for authenticated requests) |
| `CLOCKTOWER_AUTH_HEADER_GROUPS` | `Remote-Groups` | Group/role list split by `CLOCKTOWER_AUTH_GROUP_DELIMITERS` (default `\|,`) |
| `CLOCKTOWER_AUTH_HEADER_NAME` | `Remote-Name` | Display name |
| `CLOCKTOWER_AUTH_HEADER_EMAIL` | `Remote-Email` | Email address |
| `CLOCKTOWER_AUTH_HEADER_AVATAR` | `Remote-Avatar` | Optional avatar URL (falls back to initials when unset) |

**Authentik Forward Auth example (`deploy/.env`):**

```env
CLOCKTOWER_AUTH_MODE=forward_auth
CLOCKTOWER_AUTH_HEADER_USER=X-authentik-username
CLOCKTOWER_AUTH_HEADER_GROUPS=X-authentik-groups
CLOCKTOWER_AUTH_HEADER_NAME=X-authentik-name
CLOCKTOWER_AUTH_HEADER_EMAIL=X-authentik-email
CLOCKTOWER_AUTH_GROUP_DELIMITERS=|,
```

### Mode B: Native OIDC (`CLOCKTOWER_AUTH_MODE=oidc`)

Built-in OpenID Connect Authorization Code + PKCE relying party compatible with Keycloak, Authentik, Authelia, Pocket ID, Okta, Auth0, Entra ID, Google, Kanidm, Zitadel, and other standard OIDC providers.

```env
CLOCKTOWER_AUTH_MODE=oidc
CLOCKTOWER_OIDC_ISSUER_URL=https://auth.home.example.test/application/o/clocktower
CLOCKTOWER_OIDC_CLIENT_ID=clocktower
# Leave empty for public PKCE clients; set for confidential clients:
CLOCKTOWER_OIDC_CLIENT_SECRET=
CLOCKTOWER_OIDC_REDIRECT_URL=https://home.example.test/auth/callback
# Persistent AES-256-GCM cookie encryption key (generate 32+ random bytes):
CLOCKTOWER_OIDC_SESSION_SECRET=<generate-32-byte-random-secret>
CLOCKTOWER_OIDC_SCOPES=openid profile email groups
```

- **Nested claim mapping:** Claim env vars (`CLOCKTOWER_OIDC_CLAIM_USER`, `CLOCKTOWER_OIDC_CLAIM_GROUPS`, `CLOCKTOWER_OIDC_CLAIM_NAME`, `CLOCKTOWER_OIDC_CLAIM_EMAIL`, `CLOCKTOWER_OIDC_CLAIM_AVATAR`) support dot-path lookups such as `CLOCKTOWER_OIDC_CLAIM_GROUPS=realm_access.roles` (Keycloak).
- **Session persistence:** If `CLOCKTOWER_OIDC_SESSION_SECRET` is omitted, Clocktower generates an ephemeral key on startup and active sessions reset across container restarts.
- **Built-in auth routes:** Register `https://<your-domain>/auth/callback` as the redirect URI in your IdP. Clocktower exposes `/auth/login`, `/auth/callback`, and `/auth/logout` (with optional `CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL`).

### RBAC & Telemetry Scoping

| Env Var | Default | Behavior |
| :--- | :--- | :--- |
| `CLOCKTOWER_ADMIN_GROUP` | `admins` | Exact group name granted full admin privileges (Security, Backups, Updates, Shortcuts, and Host Vitals) |
| `CLOCKTOWER_ADMIN_USER` | *(empty)* | Optional single username granted full admin privileges |
| `CLOCKTOWER_TELEMETRY_GROUPS` | *(empty)* | Comma/pipe-delimited groups allowed to view Host Vitals (`/api/v1/telemetry`) alongside admins. Empty = admins only; `*` = all authenticated users |
| `CLOCKTOWER_AUTH_PROFILE_URL` | *(empty)* | Optional external account profile link shown in the user menu |
| `CLOCKTOWER_AUTH_SIGNOUT_URL` | `/logout` (Forward Auth) / `/auth/logout` (OIDC) | Sign-out link shown in the user menu |

---

## Configuration, Volume Mounts & Theming

### Volume Mounts

| Purpose | Container Path | Mode | Env Var | Notes |
| :--- | :--- | :--- | :--- | :--- |
| Service catalog, icons & theme override | `/config` | `:ro` | `CLOCKTOWER_SERVICES_CONFIG_PATH`, `CLOCKTOWER_ICONS_DIR`, `CLOCKTOWER_CUSTOM_CSS_PATH` | Directory mount (`./config:/config:ro`) preventing stale inodes on atomic `rename()`; holds `services.yaml`, `icons/`, and optional `custom.css` (512 KiB cap) |
| Host-exported status JSONs | `/status` | `:ro` | `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR`, `CLOCKTOWER_WIDGETS_DIR`, `CLOCKTOWER_SECURITY_STATUS_PATH`, `CLOCKTOWER_BACKUP_STATUS_PATH`, `CLOCKTOWER_UPDATES_STATUS_PATH` | Directory mount (`./status:/status:ro`) preventing stale inodes on atomic `rename()`; holds `media/<username>.json`, `widgets/`, `security.json`, `backups.json`, and `updates.json` |
| Admin action triggers dir | `/triggers` | `:rw` *(scoped)* | `CLOCKTOWER_UPDATES_TRIGGER_PATH`, `CLOCKTOWER_TRIGGERS_DIR` | Owned by UID `65532`; atomic `0600` trigger writes for updates refresh and config-driven `actions:` (`ADR-007`) |
| User preferences *(optional)* | `/data` | `:rw` *(scoped)* | `CLOCKTOWER_PREFS_DIR` | Owned by UID `65532`; atomic `/data/prefs/<username>.json` (`localStorage` cache + in-memory fallback when unset) |
| Storage capacity probe *(optional)* | `/mnt/storage` | `:ro` | `CLOCKTOWER_STORAGE_PROBE_PATH` | Mount empty `/mnt/storage/.stats` strictly for `statvfs` |
| CPU thermal sensors *(optional)* | `/sys/class/thermal` | `:ro` | `CLOCKTOWER_THERMAL_PATH` | Kernel thermal sysfs (`/sys/class/hwmon:ro` supported as fallback) |
| Host NIC stats *(optional)* | `/host/net-stats` | `:ro` | `CLOCKTOWER_NET_STATS_PATH` | Scoped `:ro` NIC `statistics` dir (`rx_bytes`/`tx_bytes`); optional `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback |

### Minimal `services.yaml` (`version: 1`)

```yaml
version: 1
title: "Clocktower"

groups:
  - id: "media"
    name: "Media"
    description: "Streaming, music, and request portals."
    icon: "group-media.svg"
    collapsed: false
    allowed_groups: []
    services:
      - id: "jellyfin"
        name: "Jellyfin"
        description: "Movies, series, and live media streaming."
        url: "https://jellyfin.home.example.test"
        icon: "jellyfin.svg"
        container: "jellyfin"
        allowed_groups: []
        open_in_new_tab: true

  - id: "ops-tools"
    name: "Operations & Backup"
    description: "Restricted admin utilities."
    icon: "group-cloud-storage.svg"
    collapsed: true
    allowed_groups:
      - "admins"
    services:
      - id: "restic-browser"
        name: "Restic Snapshot Browser"
        description: "Snapshot explorer for off-box & local Restic repos."
        url: "https://restic.home.example.test"
        icon: "restic-browser.svg"
        container: "restic-browser"
        allowed_groups:
          - "admins"
        open_in_new_tab: true
```

Empty `allowed_groups` makes an item visible to all authenticated users; specifying group names restricts visibility server-side (admins bypass group restrictions).

### Pluggable Widgets & Privacy Mode (`ADR-005`)

Clocktower supports two declarative widget tiers in `services.yaml` with **zero container rebuild**:

- **`type: file` (zero-credential default):** Reads normalized JSON from `/status/widgets/<id>.json` (global) or `/status/widgets/<id>/<username>.json` (`per_user: true`).
- **`type: http` (server-side cached):** Interpolates `${ENV_VAR}` credentials strictly on the backend (marking missing env vars `unconfigured` gracefully), applies TTL + `singleflight` caching, and blocks cross-host redirects and credential leakage.
- **5 Built-in Templates:** `stat-badges`, `progress`, `kv`, `list`, and `media-row` (thumbnails served through `/api/v1/widgets/{id}/media?ref=...` with strict raster MIME allowlist and `image/svg+xml` blocking).
- **Placements:** Standalone `widgets:` use `sidebar`, `top`, `above-groups`, or `below-groups`; `service.widget` attaches micro-badges directly onto service cards (`standard` and `compact` densities) using the stricter RBAC intersection of group, service, and widget.
- **Privacy Mode & `sensitive: true`:** Marking a widget `sensitive: true` blurs its values by default, adds a per-widget eye-icon reveal toggle (`data-ct-widget-reveal`), re-blurs immediately whenever global **Privacy Mode** is enabled, excludes blurred entries from `Cmd/Ctrl+K`, and suppresses unmasked `title`/`aria-label` strings while blurred.

```yaml
# Inside a service entry (micro-badge)
        widget:
          id: "paperless-inbox"
          title: "Paperless Inbox"
          type: "http"
          template: "stat-badges"
          ttl: "60s"
          http:
            url: "${PAPERLESS_BASE_URL}/api/documents/?page_size=1"
            headers:
              Authorization: "Token ${PAPERLESS_API_TOKEN}"
            fields:
              - id: "inbox-count"
                label: "Inbox"
                path: "$.count"
                format: "number"
                tone: "warning-if-gt-0"

# Top-level standalone widgets
widgets:
  - id: "homelab-storage"
    title: "Storage Overview"
    type: "file"
    template: "progress"
    placement: "sidebar"
    stale_after: "24h"
    allowed_groups: []

  - id: "finance-snapshot"
    title: "Finance Snapshot"
    type: "file"
    template: "kv"
    placement: "sidebar"
    per_user: true
    sensitive: true
    allowed_groups: []
```

See [`context/integrations/widgets.md`](context/integrations/widgets.md) for the full payload schema, environment variables, and media proxy guarantees, and [`docs/recipes/README.md`](docs/recipes/README.md) for copy-paste app presets, companion per-user exporters, telemetry-extra scripts, and systemd trigger unit templates.

### Zero-Rebuild Custom Theming

Clocktower ships with the **Clocktower Default** dark graphite theme (`data-ct-theme="default"`), driven by `--ct-*` CSS custom properties and semantic `data-ct-*` DOM hooks ([`context/design-system.md`](context/design-system.md)).

To re-theme Clocktower without rebuilding the image:

1. Mount your CSS file read-only at `/config/custom.css` and set `CLOCKTOWER_CUSTOM_CSS_PATH=/config/custom.css`.
2. Clocktower serves it at `GET /custom.css` **after** the core stylesheet with live `mtime` + `ETag` caching (`Cache-Control: no-cache`), so edits appear on browser reload.
3. Files larger than **512 KiB (`524,288` bytes)** are rejected with a warning and replaced by a safe empty CSS comment fallback; unmounted setups also return `200 OK` cleanly with zero 404 console errors.

See [`fixtures/custom.css`](fixtures/custom.css) for a complete "Midnight Teal" runtime override example.

### Host-Exported Status JSONs (`TBD` Adapter Boundary)

Per-user media highlights (`/status/media/<username>.json`) and admin monitors (`security.json`, `backups.json`, `updates.json`) are ingested behind pluggable Go adapters. Raw host-exporter schemas remain explicitly marked **`TBD`** in [`context/integrations/CONTEXT.md`](context/integrations/CONTEXT.md) until confirmed against live server exports; every normalized API payload exposes a `sourceState` (`ok | stale | missing | error`) so missing or stale host files degrade gracefully in the UI.

---

## Offsite Local Development & Verification

### Fixture-Backed Dev Stack

Run the production `distroless:nonroot` Clocktower image locally alongside the bundled `mockserver` (ephemeral OIDC IdP, Docker socket proxy, and OpenMeteo weather backed by `fixtures/`):

```bash
docker compose -f deploy/docker-compose.dev.yml up --build
```

- Dashboard: `http://127.0.0.1:3000` (defaults to `forward_auth`; pass `Remote-User` / `Remote-Groups` headers or set `CLOCKTOWER_AUTH_MODE=oidc` to test the full OIDC PKCE flow against `mockserver`).
- Preview runtime `custom.css` without rebuilding:

  ```bash
  CLOCKTOWER_CUSTOM_CSS_PATH=/config/custom.css docker compose -f deploy/docker-compose.dev.yml up
  ```

### Local CI & Test Suites

```bash
# Full local CI gate (repo hygiene, Trivy secret scan, invariants, OpenAPI, actionlint, hadolint)
make ci-local

# Go backend unit & integration tests with race detector
make test-go

# Frontend unit & component tests (Vitest + React Testing Library)
make test-fe

# Playwright E2E suite (local dev server)
cd frontend && npm run test:e2e

# Container-backed E2E verification against a built distroless image
docker build -t clocktower:verify .
cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:verify npm run test:e2e
```

---

## Repository Navigation & License

- **Agent entry point & rules:** [`AGENTS.md`](AGENTS.md)
- **Requirements, invariants & integration contracts:** [`context/CONTEXT.md`](context/CONTEXT.md)
- **Canonical OpenAPI 3.1 contract:** [`api/openapi.yaml`](api/openapi.yaml)
- **Deployment manifests & env template:** [`deploy/`](deploy/)
- **Sanitized local fixtures:** [`fixtures/CONTEXT.md`](fixtures/CONTEXT.md)
- **App widget presets, companion exporters & host systemd templates:** [`docs/recipes/README.md`](docs/recipes/README.md)
- **Architecture decisions (`ADR-001`–`ADR-008`), tasks & phase reports:** [`work/CONTEXT.md`](work/CONTEXT.md)

Clocktower is licensed under the **GNU General Public License v3.0** — see [`LICENSE`](LICENSE) for details.
