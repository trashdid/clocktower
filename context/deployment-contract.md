# Deployment Contract

Defines the target runtime environment and container boundaries for Clocktower on the Ubuntu Linux home server.

---

## 1. Target Runtime Topology

- **Host OS:** Ubuntu Linux home server.
- **Orchestration:** Docker Compose.
- **Ingress & Auth:** Nginx Proxy Manager (OpenResty) + Authentik Forward Auth.
  - NPM forwards requests with standard Authentik headers (`X-authentik-username`, `X-authentik-groups`, `X-authentik-name`, `X-authentik-email`).
  - No custom Nginx Lua scripts—Clocktower serves both its frontend and `/api/*` endpoints directly.

## 2. Container Packaging & Networking

- **Image:** Single Docker container image containing frontend and backend.
- **Port:** Exposes one internal HTTP port (e.g., `3000`). **No host ports published** in production Compose.
- **Healthcheck:** Unauthenticated `GET /healthz` endpoint.
- **Docker Bridge Networks (external, pre-existing):**
  1. `proxy-tier` — Reverse proxy ingress from Nginx Proxy Manager and internal access to Authentik's Core API.
  2. `docker-proxynet` — Internal-only network providing read-only access to `docker-socket-proxy` (`http://docker-proxy:2375`).

## 3. Volume Mount Contract

Keep host mounts minimal and read-only wherever possible:

| Purpose | Mode | Notes |
| :--- | :--- | :--- |
| Service catalog config (YAML or JSON) | `:ro` | Mounted so editing services/groups never requires an image rebuild. |
| Custom icons directory | `:ro` | Served dynamically at runtime so adding icons never requires a restart or rebuild. |
| Status JSON directory | `:ro` *(or scoped `:rw` only for update trigger path)* | Host-exported JSONs for security, backups, service updates, and per-user media highlights. |
| On-demand update refresh trigger | `:rw` *(scoped mount/path)* | Writes a trigger file watched by systemd on the host to kick off an update check. |
| Bulk storage capacity probe *(optional)* | `:ro` | `/mnt/storage/.stats:/mnt/storage:ro` — empty directory strictly for `statvfs` capacity reads without exposing user data. |

> [!NOTE]
> Exact container mount paths and trigger file location will be finalized once integration contracts are filled in `context/integrations/`.

## 4. Configuration & Secrets Boundary

- **Environment variables (`.env`):**
  - Authentik internal Core API URL and read-only API token.
  - Authentik user profile URL and sign-out path (`/outpost.goauthentik.io/sign_out`).
  - Admin authorization config (admin group name such as `authentik Admins`, and/or designated admin username).
  - Weather location / OpenMeteo configuration and cache TTL.
  - External admin tool shortcut URLs (metrics dashboard, live container logs).
  - `docker-socket-proxy` base URL (default `http://docker-proxy:2375`).
  - File/directory paths for config, icons, status JSONs, and update trigger (overridable for offsite dev with `fixtures/`).
- **Mounted config file:**
  - Service groups and service card definitions (name, description, URL, icon, Docker container name, optional allowed groups).
