# Integration Contract: Service Update Monitor & Refresh Trigger

> **Status:** Active (Raw Host Input Schema `TBD` behind `UpdatesAdapter`)
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Displays pending/outdated/unpinned container or service updates via an admin summary pill and detail modal, and enables admins to trigger an on-demand host update check.
- **Visibility / RBAC:** **Admin-Only** (`GET /api/v1/admin/updates` and `POST /api/v1/admin/updates/refresh`). Enforced server-side: returns `401 Unauthorized` when unauthenticated and `403 Forbidden` for authenticated non-admin users.

## 2. Source, Transport & Configuration

- **Transport:**
  - **Status Read:** Read-only (`:ro`) mounted JSON status file parsed via Clocktower's pluggable Go `UpdatesAdapter` interface.
  - **Refresh Trigger:** Scoped read-write (`:rw`) trigger file path watched by a systemd path unit on the host.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_UPDATES_STATUS_PATH` — Path to mounted update report JSON (default: `/status/updates.json`).
  - `CLOCKTOWER_UPDATES_STALE_AFTER` — Duration after which the report timestamp is classified as `stale` (default: `24h`).
  - `CLOCKTOWER_UPDATES_TRIGGER_PATH` — Scoped `:rw` trigger file path written on admin refresh (default: `/triggers/updates-refresh.trigger`).
  - `CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN` — Minimum server-side debounce cooldown between trigger writes (default: `60s`).
  - BFF Endpoints: `GET /api/v1/admin/updates`, `POST /api/v1/admin/updates/refresh`
- **Refresh / Caching Strategy:** Status JSON is read on demand (or short `mtime` cache). Trigger writes are rate-limited in memory by `CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN` (`60s`) to prevent duplicate host systemd activations.
- **Write Side-Effects:** `POST /api/v1/admin/updates/refresh` performs an **atomic write** (write `0600` temp file in the same trigger directory + `fsync` + `rename` onto `CLOCKTOWER_UPDATES_TRIGGER_PATH`, refusing symlink/non-regular targets, containing UTC timestamp and requesting admin username) strictly after admin RBAC and debounce checks pass. For additional config-driven admin trigger actions sharing `/triggers`, see [`admin-actions.md`](./admin-actions.md) (`ADR-007`).

## 3. Input / Payload Schema

### 3.1 Raw Host-Exported Input Schema (`TBD` — Invariant #12)

> [!NOTE]
> Per **Invariant #12**, Clocktower never invents undocumented keys for host-exported update report JSON files. The raw Ubuntu host export format sits behind the pluggable Go `UpdatesAdapter` interface and remains **`TBD`** until sanitized server samples are supplied.

```json
{
  "_note": "TBD — raw host-exported service update report JSON schema behind pluggable Go UpdatesAdapter"
}
```

### 3.2 Clocktower Normalized BFF Model (`GET /api/v1/admin/updates`)

The `UpdatesAdapter` normalizes raw host update reports into Clocktower's canonical `UpdatesStatusResponse` BFF contract (`additionalProperties: false`):

```json
{
  "sourceState": "ok",
  "lastUpdated": "2026-12-28T20:00:00Z",
  "pendingCount": 0,
  "items": [],
  "degradedReason": null
}
```

- Each element in `items` (`UpdateItem`, `additionalProperties: false`) has fields: `name`, `currentVersion`, `latestVersion`, `pinned`, `releaseUrl` (nullable), and `notes` (nullable).

### 3.3 Refresh Trigger Response (`POST /api/v1/admin/updates/refresh`)

- `202 Accepted` (`UpdateRefreshResponse`, `additionalProperties: false`) when the trigger file is written atomically:
  ```json
  {
    "status": "accepted",
    "requestedAt": "2026-12-28T21:30:00Z",
    "message": "Update check trigger written"
  }
  ```
  - `status`: enum `"accepted" | "queued"`
- `429 Too Many Requests` (`ErrorResponse`) when invoked within `CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN` (`60s`) of the previous successful trigger.
- `401 Unauthorized` / `403 Forbidden` (`ErrorResponse`) for unauthenticated or non-admin callers.
- `500 Internal Server Error` (`ErrorResponse`) if writing the `:rw` trigger file fails.

## 4. Stale, Missing & Error Behavior

- **Stale threshold:** If `lastUpdated` exceeds `CLOCKTOWER_UPDATES_STALE_AFTER` (`24h`), return `200 OK` with `sourceState: "stale"` and `degradedReason` populated.
- **Missing status file:** Return `200 OK` with `sourceState: "missing"` and `degradedReason` populated without failing the admin view (Invariant #10).
- **Malformed JSON:** Log parse failure server-side and return `200 OK` with `sourceState: "error"` and a safe `degradedReason`.
- **Unwritable / missing `:rw` trigger directory (`POST /api/v1/admin/updates/refresh`):** Return `500 Internal Server Error` (`ErrorResponse`) without panicking or leaking sensitive host paths (other status codes on this endpoint are `202`, `401`, `403`, and `429`).
- **Non-admin / unauthenticated callers:** Strictly fail closed (`403` / `401`) on both `GET` and `POST` endpoints.

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/status/updates-ok.json` (zero pending updates)
  - `fixtures/status/degraded/updates-pending.json` (pending & unpinned updates scenario)
- **How to exercise locally:** Set `CLOCKTOWER_UPDATES_STATUS_PATH` to a fixture path and `CLOCKTOWER_UPDATES_TRIGGER_PATH` to a disposable temp path (e.g., inside `mktemp -d`) to test atomic trigger creation and 60s cooldown enforcement locally.
