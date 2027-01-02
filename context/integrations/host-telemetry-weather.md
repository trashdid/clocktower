# Integration Contract: Host Telemetry & Weather (OpenMeteo)

> **Status:** Active
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Provides live host telemetry (CPU usage, memory usage, `/` and `/mnt/storage` disk capacity, host network throughput, CPU temperature with cool/warm/hot bands, uptime) and cached local weather conditions.
- **Visibility / RBAC:**
  - `/api/v1/telemetry`: Restricted server-side to **admins by default** plus any groups listed in `CLOCKTOWER_TELEMETRY_GROUPS` (`*` for all authenticated users) per `ADR-004` (`401 Unauthorized` when pluggable auth identity is missing; `403 Forbidden` when authenticated without telemetry permission).
  - `/api/v1/weather`: Available to any authenticated user (`401 Unauthorized` when pluggable auth identity is missing).

## 2. Source, Transport & Configuration

### 2.1 Host Telemetry (Direct In-Container Reads per ADR-002)

- **Transport:** Direct filesystem reads inside the container using least-privilege `:ro` paths (never `network_mode: host`, never full host `/proc`, never mounting user data under `/mnt/storage`).
- **Mount Paths & Environment Variables:**
  - `CLOCKTOWER_PROC_PATH` — Path to procfs directory for `/stat`, `/meminfo`, and `/uptime` (default: `/proc`).
  - `CLOCKTOWER_STORAGE_PROBE_PATH` — Empty `:ro` probe directory for bulk storage `statvfs` capacity (default: `/mnt/storage`, backed by `/mnt/storage/.stats:/mnt/storage:ro` per Invariant #4). Root capacity uses `statvfs` on `/`.
  - `CLOCKTOWER_THERMAL_PATH` — Read-only sysfs thermal zone directory (default: `/sys/class/thermal`, falling back to `/sys/class/hwmon` when `thermal_zone*` is unavailable).
  - `CLOCKTOWER_NET_STATS_PATH` — Scoped `:ro` NIC sysfs statistics directory containing `rx_bytes` and `tx_bytes` counters (default: `/host/net-stats`).
  - `CLOCKTOWER_TELEMETRY_JSON_PATH` — Optional read-only JSON fallback/override file for offsite mocks or hosts without sysfs NIC mounts (unset in production unless fallback override is desired).
  - `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH` — Optional read-only host-exported JSON file merged alongside direct reads (or fallback JSON when fields are unset) for HDD S.M.A.R.T. drives and iGPU/QSV telemetry (`ADR-007`, default: `/status/telemetry-extra.json`). Never requires `/dev/sd*`, `/dev/dri/*`, `CAP_SYS_RAWIO`, or `CAP_PERFMON`.
  - `CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER` — Max age for `telemetry-extra.json` before `smartDisks`/`gpu` are gracefully omitted (default: `10m`).
- **Refresh / Caching Strategy:** CPU delta (`stat`) and NIC throughput (`rx_bytes`/`tx_bytes` delta) are sampled continuously or on a short background ticker / bounded interval; responses reflect live system counters.
- **Write Side-Effects:** None (read-only).

### 2.2 Weather (OpenMeteo HTTP API)

- **Transport:** Outbound HTTPS (`GET`) to OpenMeteo Forecast API. By default, the frontend requests **browser geolocation** (rounded to 2 decimal places for privacy and cache reuse) so weather reflects each user's current location.
- **Endpoint / Environment Variables:**
  - `CLOCKTOWER_WEATHER_URL` — OpenMeteo forecast endpoint (default: `https://api.open-meteo.com/v1/forecast`).
  - `CLOCKTOWER_WEATHER_LAT` — Optional passive fallback latitude coordinate (e.g., `40.7128`) used only when browser geolocation is denied or unavailable.
  - `CLOCKTOWER_WEATHER_LON` — Optional passive fallback longitude coordinate (e.g., `-74.0060`) used only when browser geolocation is denied or unavailable.
  - `CLOCKTOWER_WEATHER_LOCATION_NAME` — Human-readable display label for the fallback location (e.g., `"Home Server"` / city name).
  - `CLOCKTOWER_WEATHER_CACHE_TTL` — In-memory weather response cache TTL (default: `15m`).
- **Refresh / Caching Strategy:** Server-side in-memory TTL cache (`15m` default) so page reloads never hammer OpenMeteo.
- **Write Side-Effects:** None (read-only).

## 3. Input / Payload Schema

### 3.1 Direct Host Telemetry Sources & Temperature Bands

- `/proc/stat`: Aggregate `cpu` line user/nice/system/idle/iowait ticks for CPU utilization percentage (`0–100`).
- `/proc/meminfo`: `MemTotal` and `MemAvailable` (fallback `MemFree + Buffers + Cached`) for used/total bytes and percentage.
- `/proc/uptime`: First float field in seconds for system uptime.
- `statvfs("/")` and `statvfs(CLOCKTOWER_STORAGE_PROBE_PATH)`: `Blocks`, `Bfree`, `Bavail`, `Frsize` for root and bulk storage capacity.
- Thermal (`temp` in millidegrees Celsius -> °C):
  - **Cool:** `< 60.0°C` (`band: "cool"`)
  - **Warm:** `60.0°C <= temp < 78.0°C` (`band: "warm"`)
  - **Hot:** `>= 78.0°C` (`band: "hot"`)
- Optional JSON fallback (`CLOCKTOWER_TELEMETRY_JSON_PATH`, matching `fixtures/telemetry/host-metrics.json` & `TelemetryResponse`):

```json
{
  "collectedAt": "2026-12-28T21:30:00Z",
  "cpuPercent": 18.4,
  "memoryUsedBytes": 24910810317,
  "memoryTotalBytes": 68719476736,
  "memoryPercent": 36.25,
  "uptimeSeconds": 1425680,
  "cpuTempCelsius": 47.5,
  "rootDisk": {
    "path": "/",
    "usedBytes": 128849018880,
    "totalBytes": 512110190592,
    "usedPercent": 25.16
  },
  "storageDisk": {
    "path": "/mnt/storage",
    "usedBytes": 8796093022208,
    "totalBytes": 16000000000000,
    "usedPercent": 54.98
  },
  "networkRxBytesPerSec": 1843200,
  "networkTxBytesPerSec": 624640
}
```

### 3.2 Extended Host Telemetry Extra JSON (`TBD` raw host exporter schema — Invariant #12)

> [!NOTE]
> Per **Invariant #12**, Clocktower never invents undocumented raw host exporter keys. The provisional shape accepted by `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH` (and optionally inline in `CLOCKTOWER_TELEMETRY_JSON_PATH`) exposes optional nullable `smartDisks[]` (`device`, `label`, `model`, `health`: `passed|warning|failed|unknown`, `tempCelsius`, `tempBand`, `powerOnHours`, `wearPercent`) and `gpu` (`label`, `utilizationPercent`, `qsvPercent`, `tempCelsius`, `tempBand`, `powerWatts`). A decoupled host exporter template is provided in [`docs/recipes/host-ops/export-telemetry-extra.sh`](../../docs/recipes/host-ops/export-telemetry-extra.sh); raw live-server schemas remain **`TBD`** until confirmed against real server exports.

### 3.3 OpenMeteo Forecast Response (`GET /v1/forecast?...&current=temperature_2m,relative_humidity_2m,is_day,weather_code,wind_speed_10m`)

```json
{
  "latitude": 40.7128,
  "longitude": -74.006,
  "timezone": "America/New_York",
  "current": {
    "time": "2026-12-28T16:30",
    "interval": 900,
    "temperature_2m": 4.2,
    "relative_humidity_2m": 62,
    "is_day": 0,
    "weather_code": 2,
    "wind_speed_10m": 14.8
  }
}
```

## 4. Stale, Missing & Error Behavior

- **Missing optional mounts (`/mnt/storage`, `/sys/class/thermal`, `/sys/class/hwmon`, `/host/net-stats`):** Never fail the `/api/v1/telemetry` response. Mark unavailable individual metrics cleanly (`null`) and record human-safe strings in `degradedReasons` (with `sourceState` from `SourceState`: `ok | stale | missing | error`) so the UI hides or shows `N/A` gracefully without layout shift (Invariant #10).
- **Weather API unreachable, unconfigured lat/lon, or malformed JSON:** Return `200 OK` with a graceful degraded `WeatherResponse` (`sourceState` from `SourceState`: `"error"` or `"missing"`, `degradedReason` populated) without affecting dashboard load; retain last cached weather briefly or omit forecast values safely (`null`).
- **Stale threshold:** Weather cache older than `CLOCKTOWER_WEATHER_CACHE_TTL` (`15m`) triggers a background/on-demand refresh; if refresh fails, mark `sourceState: "stale"` or `"error"` gracefully.

## 5. Offsite Local Mock Fixture

- **Missing, stale, oversized, or malformed `telemetry-extra.json`:** Silently omit `smartDisks` and `gpu` (`null`) without degrading core Host Vitals `sourceState` or adding `degradedReasons`.
- **Fixture paths:**
  - `fixtures/weather/openmeteo-forecast.json`
  - `fixtures/telemetry/host-metrics.json`
  - `fixtures/telemetry/host-metrics-extra.json`
- **How to exercise locally:** Set `CLOCKTOWER_TELEMETRY_JSON_PATH=fixtures/telemetry/host-metrics.json` (or mount local sysfs/proc samples) and run `backend/cmd/mockserver` serving `fixtures/weather/openmeteo-forecast.json` with `CLOCKTOWER_WEATHER_URL` pointed to the mock server.
