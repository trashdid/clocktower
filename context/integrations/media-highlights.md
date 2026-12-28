# Integration Contract: Per-User Media Highlights (Streamystats / Jellyfin)

> **Status:** Active (Raw Host Input Schema `TBD` behind `MediaHighlightsAdapter`)
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Displays personalized streaming statistics and recent/top watched highlights for the currently signed-in user from host-exported Streamystats/Jellyfin JSON files.
- **Visibility / RBAC:** Per-User (strictly matched server-side by the authenticated `X-authentik-username`; users can never access another user's highlights file).

## 2. Source, Transport & Configuration

- **Transport:** Read-only (`:ro`) mounted per-user JSON files parsed via Clocktower's pluggable Go `MediaHighlightsAdapter` interface.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR` — Directory containing per-user JSON exports (default: `/status/media`).
  - `CLOCKTOWER_MEDIA_STALE_AFTER` — Duration after which `lastUpdated` is classified as `stale` (default: `24h`).
  - `CLOCKTOWER_MEDIA_STATS_URL` — Optional base URL to full Streamystats / Jellyfin stats UI.
  - `CLOCKTOWER_MEDIA_WRAPPED_URL` — Optional URL to annual / seasonal Wrapped view.
  - BFF Endpoint: `GET /api/v1/media/highlights`
- **Refresh / Caching Strategy:** On-demand file read per authenticated request (or short stat/`mtime` check); resolves `<CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR>/<sanitized-username>.json`.
- **Username Path Sanitization:** Reject or strip any username containing `/`, `\`, `..`, or NUL bytes before constructing the filename, and verify the resolved path stays strictly inside `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR`.
- **Write Side-Effects:** None (read-only).

## 3. Input / Payload Schema

### 3.1 Raw Host-Exported Input Schema (`TBD` — Invariant #12)

> [!NOTE]
> Per **Invariant #12**, Clocktower does not invent undocumented host-exported JSON keys. The raw file produced by the Ubuntu host Streamystats/Jellyfin export cron job sits behind the pluggable Go `MediaHighlightsAdapter` interface and remains **`TBD`** until sanitized server samples are provided.

```json
{
  "_note": "TBD — raw host-exported Streamystats/Jellyfin JSON schema behind pluggable Go MediaHighlightsAdapter"
}
```

### 3.2 Clocktower Normalized BFF Model (`GET /api/v1/media/highlights`)

The `MediaHighlightsAdapter` maps raw host files into Clocktower's canonical BFF response shape:

```json
{
  "sourceState": "ok",
  "username": "alice",
  "lastUpdated": "2026-12-28T18:00:00Z",
  "hoursWatched": 42.5,
  "totalPlays": 68,
  "moviesCompleted": 11,
  "episodesCompleted": 57,
  "topTitle": "Andor",
  "lastWatchedTitle": "Severance",
  "statsUrl": "https://stats.example.invalid",
  "wrappedUrl": "https://stats.example.invalid/wrapped",
  "degradedReason": null
}
```

- `sourceState`: enum `"ok" | "stale" | "missing" | "error"`
- `degradedReason`: nullable human-safe diagnostic string (never leaks host filesystem paths or raw stack traces).

## 4. Stale, Missing & Error Behavior

- **Stale threshold:** If `lastUpdated` is older than `CLOCKTOWER_MEDIA_STALE_AFTER` (`24h`), return `200 OK` with `sourceState: "stale"` and a `degradedReason` note while keeping available summary metrics visible.
- **Missing per-user file (e.g., `bob.json` does not exist):** Return `200 OK` with `sourceState: "missing"`, `username` set to the caller's username, `degradedReason` populated, and zeroed/null metrics so the UI renders an unobtrusive empty/unavailable strip without errors (Invariant #10).
- **Malformed JSON or unreadable file:** Log warning server-side, return `200 OK` with `sourceState: "error"` and a safe `degradedReason`, never crashing the dashboard.
- **Invalid/traversal username:** Fail safely without reading outside `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR` by returning `200 OK` with `sourceState: "error"` and a safe `degradedReason` (matching `api/openapi.yaml` `/api/v1/media/highlights` `200`/`401` responses).

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/status/media/alice.json` (happy-path sample consumed by `MediaHighlightsAdapter` for user `alice`)
  - Missing `fixtures/status/media/bob.json` (intentionally absent to exercise `sourceState: "missing"` for user `bob`)
- **How to exercise locally:** Set `CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR=fixtures/status/media` and authenticate as `alice` (happy path) or `bob` (missing-file graceful degradation).
