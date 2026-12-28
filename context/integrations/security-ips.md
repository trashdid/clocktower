# Integration Contract: Security & IPS Monitor (Fail2Ban / CrowdSec / GeoIP2)

> **Status:** Active (Raw Host Input Schema `TBD` behind `SecurityAdapter`)
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Surfaces host intrusion prevention and edge filtering telemetry (Fail2Ban jails, active bans, ban history, flagged probes, CrowdSec status/decisions, and GeoIP2 filter drops) via an admin summary pill and detail modal.
- **Visibility / RBAC:** **Admin-Only** (`GET /api/v1/admin/security`). Enforced server-side: returns `401 Unauthorized` when unauthenticated and `403 Forbidden` for authenticated non-admin users.

## 2. Source, Transport & Configuration

- **Transport:** Read-only (`:ro`) mounted JSON status file parsed via Clocktower's pluggable Go `SecurityAdapter` interface.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_SECURITY_STATUS_PATH` — Path to the mounted security status JSON file (default: `/status/security.json`).
  - `CLOCKTOWER_SECURITY_STALE_AFTER` — Duration after which the status timestamp is classified as `stale` (default: `2h`).
  - BFF Endpoint: `GET /api/v1/admin/security`
- **Refresh / Caching Strategy:** Read from disk on demand (with optional short `mtime` cache) only after admin RBAC passes.
- **Write Side-Effects:** None (read-only).

## 3. Input / Payload Schema

### 3.1 Raw Host-Exported Input Schema (`TBD` — Invariant #12)

> [!NOTE]
> Per **Invariant #12**, Clocktower never invents undocumented keys for host-exported Fail2Ban/CrowdSec/GeoIP2 JSON files. The raw Ubuntu host export format sits behind the pluggable Go `SecurityAdapter` interface and remains **`TBD`** until sanitized server samples are supplied.

```json
{
  "_note": "TBD — raw host-exported Fail2Ban/CrowdSec/GeoIP2 JSON schema behind pluggable Go SecurityAdapter"
}
```

### 3.2 Clocktower Normalized BFF Model (`GET /api/v1/admin/security`)

The `SecurityAdapter` normalizes raw host inputs into Clocktower's canonical `SecurityStatusResponse` BFF contract (`additionalProperties: false`):

```json
{
  "sourceState": "ok",
  "lastUpdated": "2026-12-28T21:25:00Z",
  "threatLevel": "low",
  "activeBans": 0,
  "totalBans24h": 20,
  "flaggedProbes24h": 0,
  "geoIpDrops24h": 118,
  "jails": [
    {
      "name": "sshd",
      "activeBans": 0,
      "totalBans": 14,
      "status": "ok"
    }
  ],
  "recentEvents": [
    {
      "timestamp": "2026-12-28T16:10:00Z",
      "source": "fail2ban",
      "action": "unban",
      "summary": "sshd unbanned 198.51.100.42"
    }
  ],
  "crowdsecStatus": "connected",
  "crowdsecDecisions": 0,
  "degradedReason": null
}
```

- `sourceState`: enum `"ok" | "stale" | "missing" | "error"`
- `threatLevel`: enum `"low" | "elevated" | "high" | "unknown"`
- `degradedReason`: nullable safe diagnostic message when `sourceState != "ok"`.

## 4. Stale, Missing & Error Behavior

- **Stale threshold:** If the export timestamp is older than `CLOCKTOWER_SECURITY_STALE_AFTER` (`2h`), return `200 OK` (for authorized admins) with `sourceState: "stale"` and `degradedReason` populated so the admin pill signals stale data.
- **Missing file:** Return `200 OK` with `sourceState: "missing"` and `degradedReason` populated without failing the dashboard (Invariant #10).
- **Malformed JSON or parse failure:** Log server-side error and return `200 OK` with `sourceState: "error"` and `degradedReason` populated; never leak raw filesystem paths or fail closed as a 500 crash.
- **Non-admin / unauthenticated callers:** Strictly fail closed (`403` / `401`) before reading or returning any security state.

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/status/security-ok.json` (healthy baseline with zero active bans)
  - `fixtures/status/degraded/security-active-bans.json` (active bans / elevated alerts scenario)
  - `fixtures/status/degraded/security-malformed.json` (corrupt JSON exercising `sourceState: "error"` graceful fallback)
- **How to exercise locally:** Set `CLOCKTOWER_SECURITY_STATUS_PATH` to any of the fixture files above while authenticated as an admin user (`alice`).
