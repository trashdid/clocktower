# Integration Contract: Backup & DR Monitor (Restic)

> **Status:** Active (Raw Host Input Schema `TBD` behind `BackupAdapter`)
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Surfaces nightly cross-drive Restic backup execution status, repository storage sizes (HDD & NVMe tiers), weekly verification drill results, and backup errors via an admin summary pill and detail modal.
- **Visibility / RBAC:** **Admin-Only** (`GET /api/v1/admin/backups`). Enforced server-side: returns `401 Unauthorized` when unauthenticated and `403 Forbidden` for authenticated non-admin users.

## 2. Source, Transport & Configuration

- **Transport:** Read-only (`:ro`) mounted JSON status file parsed via Clocktower's pluggable Go `BackupAdapter` interface.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_BACKUP_STATUS_PATH` — Path to the mounted backup/DR status JSON file (default: `/status/backups.json`).
  - `CLOCKTOWER_BACKUP_STALE_AFTER` — Duration after which the latest backup/status timestamp is classified as `stale` (default: `26h`, allowing margin over a 24h nightly schedule).
  - BFF Endpoint: `GET /api/v1/admin/backups`
- **Refresh / Caching Strategy:** Read from disk on demand (or short `mtime` cache) only after admin RBAC authorization succeeds.
- **Write Side-Effects:** None (read-only).

## 3. Input / Payload Schema

### 3.1 Raw Host-Exported Input Schema (`TBD` — Invariant #12)

> [!NOTE]
> Per **Invariant #12**, Clocktower never invents undocumented keys for host-exported Restic backup/DR JSON files. The raw Ubuntu host export format sits behind the pluggable Go `BackupAdapter` interface and remains **`TBD`** until sanitized server samples are supplied.

```json
{
  "_note": "TBD — raw host-exported Restic nightly backup + weekly verify JSON schema behind pluggable Go BackupAdapter"
}
```

### 3.2 Clocktower Normalized BFF Model (`GET /api/v1/admin/backups`)

The `BackupAdapter` normalizes raw host backup exports into Clocktower's canonical `BackupStatusResponse` BFF contract (`additionalProperties: false`):

```json
{
  "sourceState": "ok",
  "overallStatus": "ok",
  "lastUpdated": "2026-12-28T04:15:00Z",
  "lastRunAt": "2026-12-28T03:42:18Z",
  "lastVerifyAt": "2026-12-27T05:10:00Z",
  "verifyStatus": "ok",
  "repositories": [
    {
      "name": "hdd-archive",
      "tier": "HDD",
      "sizeBytes": 4294967296000,
      "snapshotCount": 42,
      "lastSnapshotAt": "2026-12-28T03:42:18Z",
      "status": "ok"
    }
  ],
  "errors": [],
  "degradedReason": null
}
```

- `sourceState`: enum `"ok" | "stale" | "missing" | "error"`
- `overallStatus`: enum `"ok" | "stale" | "error" | "missing"`
- `verifyStatus`: enum `"ok" | "failed" | "stale" | "unknown"`
- `repositories[].status`: enum `"ok" | "stale" | "error" | "unknown"`
- `degradedReason`: nullable safe diagnostic message when `sourceState != "ok"`.

## 4. Stale, Missing & Error Behavior

- **Stale threshold:** If `lastUpdated` (or last successful backup timestamp) exceeds `CLOCKTOWER_BACKUP_STALE_AFTER` (`26h`), return `200 OK` with `sourceState: "stale"`, `overallStatus: "stale"`, and `degradedReason` populated so the admin pill switches to a warning/stale indicator.
- **Missing file:** Return `200 OK` with `sourceState: "missing"`, `overallStatus: "missing"`, and `degradedReason` populated without breaking the admin dashboard (Invariant #10).
- **Malformed JSON or backup failure payload:** Log parsing issues server-side and return `200 OK` with `sourceState: "error"` (or `overallStatus: "error"` for reported Restic failures) and a safe `degradedReason`.
- **Non-admin / unauthenticated callers:** Strictly fail closed (`403` / `401`) before reading or returning any backup data.

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/status/backups-ok.json` (healthy nightly backup & weekly verify pass)
  - `fixtures/status/degraded/backups-stale.json` (timestamp older than `26h` triggering `sourceState: "stale"`)
  - `fixtures/status/degraded/backups-error.json` (reported backup/verify error scenario)
- **How to exercise locally:** Set `CLOCKTOWER_BACKUP_STATUS_PATH` to any of the fixture files above while authenticated as an admin user (`alice`).
