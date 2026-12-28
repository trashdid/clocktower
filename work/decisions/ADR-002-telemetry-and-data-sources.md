# ADR-002: Host Telemetry & External Data Source Strategy

- **Status:** Accepted
- **Date:** 2026-12-28

## Context

Clocktower surfaces host telemetry (CPU, memory, disk capacity for `/` and `/mnt/storage`, network throughput, CPU temperature, uptime) alongside Authentik profile lookup, live container health, weather, per-user media highlights, and admin-only observability monitors. See `context/product-brief.md`, `context/invariants.md`, and `context/deployment-contract.md`.

We need to choose between direct in-container reads vs. host-exported JSON files while keeping container privileges minimal and avoiding host security exposure.

## Decision

Prefer **direct in-container reads** wherever they are safe and respect least-privilege container isolation; use **host-exported JSON files** only where reading directly from inside the container would require elevated host privileges or violate network/filesystem isolation.

### 1. Direct In-Container Reads (Safe, Minimal Privilege)

- **CPU usage, memory usage, uptime:** Read Linux `/proc/stat`, `/proc/meminfo`, and `/proc/uptime` directly inside the container. Mounting the host's full `/proc` is **not** required and is **prohibited** (mounting host `/proc` exposes `/proc/<pid>/cmdline` of all host processes).
- **Disk capacity:** Use `statvfs` directly on `/` (or an optional read-only empty probe directory if Docker storage sits on a separate partition) and on `/mnt/storage/.stats:/mnt/storage:ro` (empty directory strictly for `statvfs`, zero user data exposure per Invariant #4).
- **CPU temperature:** Read-only bind mount of kernel thermal/hwmon sysfs counters (`/sys/class/thermal:ro` or `/sys/class/hwmon:ro`), exposing only read-only sensor readings.
- **Host network throughput (security boundary note):**
  - Because Clocktower runs on isolated bridge networks (`proxy-tier` and `docker-proxynet`) and must **not** use `network_mode: host`, container `/proc/net/dev` only reports container virtual interfaces.
  - To read host NIC throughput safely without `network_mode: host` or full `/proc` mounts, support a scoped read-only bind mount of the host NIC's sysfs statistics directory (e.g., `/sys/devices/.../net/<iface>/statistics:/host/net-stats:ro` exposing only `rx_bytes`/`tx_bytes` counters), with graceful fallback (or optional host-exported metrics JSON override) when unmounted.
- **Networked integrations:** Query Authentik Core API, read-only `docker-socket-proxy` (`http://docker-proxy:2375`), and OpenMeteo directly over HTTP with server-side in-memory TTL caching.

### 2. Host-Exported JSON Files (Retained Where Direct Access Is Unsafe/Impractical)

The following sources require host-side daemons, root-owned logs/sockets, or cron jobs and remain read from mounted read-only status JSON files:
- Per-user Media Highlights (Streamystats / Jellyfin export)
- Security & IPS Monitor (Fail2Ban, CrowdSec, GeoIP2)
- Backup & DR Monitor (Restic nightly backup + weekly verify drill)
- Service Update Monitor (outdated/unpinned service report + scoped `:rw` systemd trigger file)

Per Invariant #12 (`context/invariants.md`), undocumented JSON schemas for these host exports remain `TBD` in `context/integrations/` until real sample outputs are provided.

### 3. Offsite Mockability

All telemetry readers and external adapters sit behind Go interfaces so offsite development and CI tests run cleanly against local fixtures in `fixtures/`.

## Alternatives Considered

- **Full host-exported telemetry JSON daemon:** Lowest container mounts, but adds an extra host daemon to maintain when CPU, RAM, uptime, thermal sensors, and `statvfs` are safely readable directly.
- **`network_mode: host` + `/proc:/host/proc:ro`:** Gives trivial access to all host stats, but **rejected** because it breaks `proxy-tier`/`docker-proxynet` network isolation and exposes host process command lines/metadata.

## Consequences & Contract Updates

- **Positive:** Minimal host dependencies for live telemetry; strictly preserves least-privilege non-root container posture without exposing host process secrets or user storage data.
- **Trade-offs / Risks:** Host network throughput requires either a single-NIC read-only sysfs statistics mount or optional JSON fallback; CPU temperature path varies slightly across Linux hardware (`/sys/class/thermal` vs `/sys/class/hwmon`), so the collector must handle missing sensors gracefully (Invariant #10).
- **Files in `context/` to update (if any):** `context/deployment-contract.md` (add optional `:ro` thermal/NIC sysfs mounts once exact collector paths are finalized in implementation).
