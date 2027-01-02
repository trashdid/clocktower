# Deployment Contract

Defines the target runtime environment, least-privilege container boundaries, and configuration surface for Clocktower on the Ubuntu Linux home server.

---

## 1. Target Runtime Topology

- **Host OS:** Ubuntu Linux home server.
- **Orchestration:** Docker Compose.
- **Ingress & Auth:** Any reverse proxy (Nginx Proxy Manager, Traefik, Caddy, etc.) using either **Native OIDC** (`CLOCKTOWER_AUTH_MODE=oidc`) or **Generic Forward Auth** (`CLOCKTOWER_AUTH_MODE=forward_auth` with configurable identity headers).
  - No custom Nginx Lua scripts—Clocktower serves both its embedded React frontend and `/api/v1/*` endpoints directly.

## 2. Container Packaging & Networking

- **Image:** Single distroless/static Docker container image containing the Go backend (`CGO_ENABLED=0`, built with Go `1.26.12+`) and embedded React SPA (`gcr.io/distroless/static-debian12:nonroot`, runtime binary `/usr/local/bin/clocktower`, UID/GID `65532` `nonroot`, per `ADR-001`).
- **Hardening:** Production Compose (`deploy/docker-compose.yml`) runs with `read_only: true`, `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, and a small `noexec,nosuid` `/tmp` tmpfs.
- **Port:** Exposes one internal HTTP port (`3000`, configurable via `CLOCKTOWER_ADDR`). **No host ports published** in production Compose (`deploy/docker-compose.yml`). Offsite development Compose (`deploy/docker-compose.dev.yml`) binds `127.0.0.1:3000` strictly to localhost.
- **Healthcheck:** Unauthenticated `GET /healthz` endpoint (`security: []`) plus built-in `--healthcheck` CLI flag (`CMD ["/usr/local/bin/clocktower", "--healthcheck"]`).
- **Docker Bridge Networks (external, pre-existing):**
  1. `proxy-tier` — Reverse proxy ingress (and outbound access to the configured OIDC issuer when `CLOCKTOWER_AUTH_MODE=oidc`).
  2. `docker-proxynet` — Internal-only network providing read-only access to `docker-socket-proxy` (`http://docker-proxy:2375`). Never use `network_mode: host` or mount `/var/run/docker.sock`.

## 3. Volume Mount Contract

Keep host mounts minimal and read-only wherever possible (see `ADR-002`, `deploy/docker-compose.yml`, and `context/integrations/CONTEXT.md` for per-source contracts):

| Purpose | Container Path (Default) | Mode | Env Var | Notes |
| :--- | :--- | :--- | :--- | :--- |
| Service catalog, icons & theme override | `/config` | `:ro` | `CLOCKTOWER_SERVICES_CONFIG_PATH`, `CLOCKTOWER_ICONS_DIR`, `CLOCKTOWER_CUSTOM_CSS_PATH` | Read-only **directory mount** (`${CLOCKTOWER_CONFIG_HOST_DIR:-./config}:/config:ro`) preventing stale inodes on atomic host `rename()` updates. Holds `services.yaml` (hot-reloaded on inode/mtime/size change), `icons/` (`GET /icons/{filename}`), and optional `custom.css` (`GET /custom.css`, 512 KiB / `524,288` B cap, `200 OK` comment fallback when unmounted). |
| Host-exported status JSONs | `/status` | `:ro` | `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR`, `CLOCKTOWER_WIDGETS_DIR`, `CLOCKTOWER_SECURITY_STATUS_PATH`, `CLOCKTOWER_BACKUP_STATUS_PATH`, `CLOCKTOWER_UPDATES_STATUS_PATH` | Read-only **directory mount** (`${CLOCKTOWER_STATUS_HOST_DIR:-./status}:/status:ro`) preventing stale inodes on atomic host `rename()` updates. Holds `media/<sanitized-username>.json`, `widgets/<id>.json`, `widgets/<id>/<sanitized-username>.json`, `security.json`, `backups.json`, and `updates.json`; raw host JSON schemas remain marked `TBD` behind pluggable adapters. |
| On-demand trigger dir | `/triggers` (`updates-refresh.trigger`, configured action triggers) | `:rw` *(scoped)* | `CLOCKTOWER_UPDATES_TRIGGER_PATH`, `CLOCKTOWER_TRIGGERS_DIR` | Scoped `:rw` directory (writable by UID `65532`) so atomic `0600` temp-file + `fsync` + `rename` writes trigger files cleanly under `read_only: true` for host systemd (symlink-target safe). |
| Per-user preferences *(optional)* | `/data` (`/data/prefs/<username>.json`) | `:rw` *(scoped)* | `CLOCKTOWER_PREFS_DIR` | Optional scoped `:rw` directory (writable by UID `65532`) storing atomic `0600` per-user preference JSON files (`GET`/`PATCH /api/v1/preferences`). Active in `deploy/docker-compose.yml`; when `CLOCKTOWER_PREFS_DIR` is unset, the binary falls back cleanly to an in-memory per-user store so existing `read_only: true` deployments without `/data` continue running cleanly. |
| Bulk storage capacity probe *(optional)* | `/mnt/storage` | `:ro` | `CLOCKTOWER_STORAGE_PROBE_PATH` | `/mnt/storage/.stats:/mnt/storage:ro` — empty directory strictly for `statvfs` capacity reads without exposing user data. |
| CPU thermal sensors *(optional)* | `/sys/class/thermal` | `:ro` | `CLOCKTOWER_THERMAL_PATH` | Read-only kernel thermal zone sysfs counters (`/sys/class/hwmon:ro` supported as fallback). |
| Hardware monitor sensors *(optional)* | `/sys/class/hwmon` | `:ro` | — | Optional read-only hwmon sysfs fallback when `/sys/class/thermal` is absent. |
| Host NIC stats *(optional)* | `/host/net-stats` | `:ro` | `CLOCKTOWER_NET_STATS_PATH` | Scoped `:ro` mount of host NIC `statistics` directory (`rx_bytes`/`tx_bytes` only); optional `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback also supported. |

> [!IMPORTANT]
> **Prohibited Mounts & Modes:** Never mount `/var/run/docker.sock`, host `/proc`, host `/mnt/storage` user data directories, or run with `network_mode: host`. Container `/proc/stat`, `/proc/meminfo`, and `/proc/uptime` are read directly inside the container (`CLOCKTOWER_PROC_PATH`, default `/proc`).

## 4. Configuration & Secrets Boundary

- **Environment template:** `deploy/.env.example` (copy to `deploy/.env`; never commit real `.env` files or secrets to git).
  - **Server:** `CLOCKTOWER_ADDR` (default `:3000`).
  - **Authentication & RBAC (`ADR-003`, `ADR-004`):** `CLOCKTOWER_AUTH_MODE` (`forward_auth` | `oidc`), `CLOCKTOWER_ADMIN_GROUP` (default `admins`), `CLOCKTOWER_ADMIN_USER`, `CLOCKTOWER_TELEMETRY_GROUPS` (optional comma/pipe-separated groups allowed to view Host Vitals alongside admins; empty = admins only, `*` = all authenticated users), `CLOCKTOWER_AUTH_PROFILE_URL`, `CLOCKTOWER_AUTH_SIGNOUT_URL`; Forward Auth headers (`CLOCKTOWER_AUTH_HEADER_USER`, `CLOCKTOWER_AUTH_HEADER_GROUPS`, `CLOCKTOWER_AUTH_HEADER_NAME`, `CLOCKTOWER_AUTH_HEADER_EMAIL`, `CLOCKTOWER_AUTH_HEADER_AVATAR`, `CLOCKTOWER_AUTH_GROUP_DELIMITERS`); Native OIDC (`CLOCKTOWER_OIDC_ISSUER_URL`, `CLOCKTOWER_OIDC_CLIENT_ID`, `CLOCKTOWER_OIDC_CLIENT_SECRET`, `CLOCKTOWER_OIDC_REDIRECT_URL`, `CLOCKTOWER_OIDC_SCOPES`, `CLOCKTOWER_OIDC_SESSION_SECRET`, `CLOCKTOWER_OIDC_SESSION_TTL`, `CLOCKTOWER_OIDC_COOKIE_NAME`, `CLOCKTOWER_OIDC_COOKIE_SECURE`, `CLOCKTOWER_OIDC_CLAIM_USER`, `CLOCKTOWER_OIDC_CLAIM_GROUPS`, `CLOCKTOWER_OIDC_CLAIM_NAME`, `CLOCKTOWER_OIDC_CLAIM_EMAIL`, `CLOCKTOWER_OIDC_CLAIM_AVATAR`, `CLOCKTOWER_OIDC_SKIP_USERINFO`, `CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL`, `CLOCKTOWER_OIDC_HTTP_TIMEOUT`).
  - **Docker Socket Proxy:** `CLOCKTOWER_DOCKER_PROXY_URL` (default `http://docker-proxy:2375`), `CLOCKTOWER_DOCKER_CACHE_TTL` (default `15s`).
  - **Catalog, Icons & Theme Override:** `CLOCKTOWER_SERVICES_CONFIG_PATH`, `CLOCKTOWER_ICONS_DIR`, `CLOCKTOWER_CUSTOM_CSS_PATH`.
  - **User Preferences:** `CLOCKTOWER_PREFS_DIR` (optional; default empty = in-memory fallback; set `/data/prefs` with writable `/data:rw` mount owned by UID `65532` for persistence across restarts).
  - **Telemetry & Weather:** `CLOCKTOWER_PROC_PATH`, `CLOCKTOWER_STORAGE_PROBE_PATH`, `CLOCKTOWER_THERMAL_PATH`, `CLOCKTOWER_NET_STATS_PATH`, `CLOCKTOWER_TELEMETRY_JSON_PATH`, `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH` (default `/status/telemetry-extra.json`), `CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER` (default `10m`), `CLOCKTOWER_WEATHER_URL` (default `https://api.open-meteo.com/v1/forecast`), `CLOCKTOWER_WEATHER_LAT`, `CLOCKTOWER_WEATHER_LON`, `CLOCKTOWER_WEATHER_LOCATION_NAME`, `CLOCKTOWER_WEATHER_CACHE_TTL` (default `15m`).
  - **Media & Admin Status / Triggers:** `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR`, `CLOCKTOWER_MEDIA_STALE_AFTER` (default `24h`), `CLOCKTOWER_MEDIA_STATS_URL`, `CLOCKTOWER_MEDIA_WRAPPED_URL`, `CLOCKTOWER_SECURITY_STATUS_PATH`, `CLOCKTOWER_SECURITY_STALE_AFTER` (default `2h`), `CLOCKTOWER_BACKUP_STATUS_PATH`, `CLOCKTOWER_BACKUP_STALE_AFTER` (default `26h`), `CLOCKTOWER_UPDATES_STATUS_PATH`, `CLOCKTOWER_UPDATES_STALE_AFTER` (default `24h`), `CLOCKTOWER_UPDATES_TRIGGER_PATH`, `CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN` (default `60s`), `CLOCKTOWER_TRIGGERS_DIR` (default `/triggers`), and admin shortcut URLs (`CLOCKTOWER_ADMIN_METRICS_URL`, `CLOCKTOWER_ADMIN_LOGS_URL`, `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` with `{container}` substitution).
  - **Pluggable Widget Engine & Media Proxy (`ADR-005`):** `CLOCKTOWER_WIDGETS_DIR` (default `/status/widgets`), `CLOCKTOWER_WIDGET_DEFAULT_STALE_AFTER` (default `24h`), `CLOCKTOWER_WIDGET_DEFAULT_TTL` (default `60s`), `CLOCKTOWER_WIDGET_HTTP_TIMEOUT` (default `3s`), `CLOCKTOWER_WIDGET_MAX_BODY_BYTES` (default `524288` / `512 KiB`), `CLOCKTOWER_WIDGET_MEDIA_MAX_BYTES` (default `2097152` / `2 MiB`), `CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES` (default `16777216` / `16 MiB`). Operators opting into `type: http` widgets with API tokens interpolated via `${ENV_VAR}` from `.env` intentionally expand Clocktower's credential scope compared to the zero-secret `type: file` default; secrets are never logged, never returned to clients, and stripped on redirects (cross-host redirects are blocked).
- **Authoritative Integration Shelf:** Exact transport, caching, staleness thresholds, and `TBD` raw host JSON boundaries for each source live in `context/integrations/`.
