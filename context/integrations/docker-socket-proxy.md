# Integration Contract: Docker Socket Proxy (Container Health)

> **Status:** Active
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Queries live Docker container run and health states so service cards in `services.yaml` with a configured `container` field display real-time status badges.
- **Visibility / RBAC:** Authenticated User (container health is attached only to service cards the caller is already authorized to see via `services.yaml` RBAC; never exposes raw container inspect data or host environment variables).

## 2. Source, Transport & Configuration

- **Transport:** Read-only HTTP REST API over the internal `docker-proxynet` Docker bridge network (`tecnativa/docker-socket-proxy` or compatible read-only proxy). Never mount `/var/run/docker.sock` directly into Clocktower (Invariant #3).
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_DOCKER_PROXY_URL` — Base URL of the read-only Docker socket proxy (default: `http://docker-proxy:2375`).
  - `CLOCKTOWER_DOCKER_CACHE_TTL` — In-memory TTL cache duration for container list responses (default: `15s`).
  - API Endpoint: `GET {CLOCKTOWER_DOCKER_PROXY_URL}/containers/json?all=true`
- **Refresh / Caching Strategy:** Backend queries `/containers/json?all=true` with a short bounded HTTP timeout and caches normalized container state keyed by container name in memory for `CLOCKTOWER_DOCKER_CACHE_TTL` (`15s`).
- **Write Side-Effects:** None (strictly read-only `CONTAINERS=1` proxy access; no start/stop/exec/post permissions).

## 3. Input / Payload Schema

### 3.1 Docker Engine `GET /containers/json?all=true` (Subset Consumed)

```json
[
  {
    "Id": "a1b2c3d4e5f60000000000000000000000000000000000000000000000000001",
    "Names": [
      "/jellyfin"
    ],
    "Image": "jellyfin/jellyfin:10.10.3",
    "State": "running",
    "Status": "Up 6 days (healthy)"
  },
  {
    "Id": "a1b2c3d4e5f60000000000000000000000000000000000000000000000000002",
    "Names": [
      "/navidrome"
    ],
    "Image": "deluan/navidrome:0.54.0",
    "State": "running",
    "Status": "Up 2 hours (unhealthy)"
  }
]
```

### 3.2 Name Matching & Health Normalization

- Docker container names in `Names[]` carry a leading `/` (e.g., `"/jellyfin"`); strip the leading `/` before matching `service.container` from `services.yaml`.
- Normalized per-service `containerStatus` values (`ContainerStatus` enum in `api/openapi.yaml`) surfaced in `/api/v1/services`:
  - `healthy`: `State == "running"` and `Status` contains `(healthy)`
  - `running`: `State == "running"` with no Docker `HEALTHCHECK` (`(healthy)`/`(unhealthy)` absent)
  - `unhealthy`: `State == "running"` and `Status` contains `(unhealthy)`
  - `exited`: `State` is `exited`, `dead`, `created`, or `paused`
  - `unknown`: `service.container` is configured but the container name is not found or `docker-proxy` is unreachable
  - `none`: service card in `services.yaml` has no `container` field configured

## 4. Stale, Missing & Error Behavior

- **Stale threshold:** Cache expires after `CLOCKTOWER_DOCKER_CACHE_TTL` (`15s`).
- **Unreachable / timeout / non-200 from `docker-proxy`:** Log warning, degrade gracefully by setting `containerStatus: "unknown"` on each linked service card (and `"none"` on unlinked cards) without adding extra fields to `ServicesResponse` (`additionalProperties: false`: `title`, `groups`, `updatedAt`), and continue serving the full authorized service catalog (Invariant #10).
- **Malformed JSON response:** Discard payload, log parse failure, and return `containerStatus: "unknown"` for linked containers rather than failing `/api/v1/services`.

## 5. Offsite Local Mock Fixture

- **Fixture path:** `fixtures/docker/containers.json` (contains `healthy`, `unhealthy`, `running`, and `exited` sample containers matching `fixtures/services.yaml`).
- **How to exercise locally:** Run `backend/cmd/mockserver` serving `/containers/json` from `fixtures/docker/containers.json` and point `CLOCKTOWER_DOCKER_PROXY_URL` to the mock server URL.
