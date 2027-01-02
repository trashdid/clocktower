# Integration Contract: Generalized Admin Trigger Actions

> **Status:** Active (`ADR-007`)
> **Last Updated:** 2027-01-02

## 1. Purpose & Visibility Scope

- **Purpose:** Allows operators to declare additional one-click host automation actions in `services.yaml` (e.g., backup verification drills, media library rescans) using the same hardened trigger-file pattern as `service-updates.md`, without granting Clocktower Docker write access, extra capabilities, or shell execution.
- **Visibility / RBAC:** **Admin-Only** (`GET /api/v1/admin/actions` and `POST /api/v1/admin/actions/{id}`). Strictly enforced server-side: returns `401 Unauthorized` when unauthenticated and `403 Forbidden` for authenticated non-admin callers. Actions in `services.yaml` must have `admin_only: true` (setting `admin_only: false` fails catalog validation).

## 2. Source, Transport & Configuration

- **Transport:** Scoped read-write (`:rw`) trigger directory watched by host systemd `.path` units. Trigger filenames are never exposed in API responses.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_TRIGGERS_DIR` — Scoped `:rw` directory where action trigger files are written (default: `/triggers`, writable by UID/GID `65532` `nonroot`).
  - `services.yaml` top-level `actions:` list (`id`, `label`, optional `description`, safe single-segment `trigger_file` matching `^[a-zA-Z0-9._-]+$`, optional `cooldown` defaulting to `60s`, optional `confirm` boolean, `admin_only: true`).
  - BFF Endpoints: `GET /api/v1/admin/actions`, `POST /api/v1/admin/actions/{id}`
  - Backwards compatibility: `POST /api/v1/admin/updates/refresh` (`CLOCKTOWER_UPDATES_TRIGGER_PATH`) remains fully supported.
- **Refresh / Caching Strategy:** Action definitions hot-reload with `services.yaml`. Each action enforces an independent in-memory cooldown debounce (`429 Too Many Requests`). After `202 Accepted`, the frontend runs bounded burst-polling (`2.5s` interval, max `30s`, stopping as soon as status `lastUpdated` advances).
- **Write Side-Effects:** Writes JSON `{"actionId","requestedAt","requestedBy"}\n` using the same hardened atomic pattern as `backend/internal/prefs/store.go`: `filepath.EvalSymlinks` base directory resolution, `filepath.Rel` containment check, `os.Lstat` symlink/non-regular target rejection, `0600` temp file + `fsync` + `close` + `rename`.
- **Webhook Mode Decision:** Optional `type: webhook` mode was evaluated during Phase 11 and deferred to avoid introducing outbound SSRF/credential surface; `trigger_file` actions plus post-trigger burst-polling satisfy the operational goal.

## 3. Input / Payload Schema

### 3.1 `services.yaml` Action Definition

```yaml
actions:
  - id: "verify-backups"
    label: "Verify Backups"
    description: "Ask the host to run a backup verification drill."
    trigger_file: "backup-verify.trigger"
    cooldown: "30s"
    confirm: true
    admin_only: true
```

### 3.2 Normalized BFF Responses

- `GET /api/v1/admin/actions` -> `AdminActionsResponse` (`actions[]` with `id`, `label`, `description`, `cooldownSeconds`, `confirm`, `adminOnly`, `lastTriggeredAt`). Never includes `trigger_file`.
- `POST /api/v1/admin/actions/{id}` ->
  - `202 Accepted` (`AdminActionTriggerResponse`: `actionId`, `status`, `requestedAt`, `cooldownSeconds`, `message`)
  - `400 Bad Request` (invalid path ID)
  - `401 Unauthorized` / `403 Forbidden`
  - `404 Not Found` (unknown action ID)
  - `429 Too Many Requests` (`cooldown_active`)
  - `500 Internal Server Error` (`trigger_write_failed` / unwritable dir / symlink target)

## 4. Stale, Missing & Error Behavior

- **No `actions:` declared:** Returns `200 OK` with `{"actions": []}`; UI hides the Host Actions panel cleanly.
- **Invalid `trigger_file` or `admin_only: false`:** Fails `services.yaml` validation; during live reload Clocktower logs a warning and retains the last valid snapshot.
- **Unwritable directory / symlink escape:** Logs safely server-side and returns `500 Internal Server Error` without leaking host paths.
- **Non-admin / unauthenticated callers:** Fail closed (`403` / `401`) on both endpoints; zero DOM and zero network requests for non-admins.

## 5. Offsite Local Mock Fixture

- **Fixture path:** `fixtures/services.yaml` (top-level `actions:` defines `verify-backups` and `rescan-media`).
- **How to exercise locally:** Run `deploy/docker-compose.dev.yml` (mounts writable `/triggers` tmpfs) or point `CLOCKTOWER_TRIGGERS_DIR` at a disposable `mktemp -d` directory.
