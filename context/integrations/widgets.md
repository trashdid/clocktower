# Integration Contract: Pluggable Widget Engine & Media Proxy

> **Status:** Active (`ADR-005`)
> **Last Updated:** 2026-12-31

## 1. Purpose & Visibility Scope

- **Purpose:** Delivers zero-rebuild, declarative dashboard and service-card widgets (`file` and `http` tiers) plus a hardened raster-only media proxy for thumbnails without compiling app-specific Go adapters into Clocktower.
- **Visibility / RBAC:** Authenticated User with strict server-side RBAC derived from `auth.Identity` (`ADR-003`, working identically across `oidc` and `forward_auth`).
  - Top-level `widgets:` enforce `admin_only` and `allowed_groups` before fetching upstream data or serializing responses.
  - `service.widget` entries enforce the **stricter intersection** of parent group `allowed_groups`, parent service `allowed_groups`, and widget `allowed_groups` (plus `admin_only`). A widget can never widen access beyond its parent service or group.
  - `GET /api/v1/widgets/{id}/media` enforces the same RBAC check plus AEAD binding to `(widgetID, username)` for `per_user` widgets.

## 2. Source, Transport & Configuration

- **Tier 1 (`type: file`, zero-credential default):**
  - Read-only (`:ro`) JSON files under `CLOCKTOWER_WIDGETS_DIR` (default: `/status/widgets`).
  - Global widget: `<CLOCKTOWER_WIDGETS_DIR>/<widget-id>.json`.
  - Per-user widget (`per_user: true`): `<CLOCKTOWER_WIDGETS_DIR>/<widget-id>/<username>.json`.
  - Both `<widget-id>` and `<username>` must match `^[a-zA-Z0-9._-]+$` (rejecting `.`, `..`, `..` substrings, `/`, `\`, NUL bytes). Reads enforce `filepath.EvalSymlinks` containment, regular-file checks, a `1 MiB` file cap, and `os.OpenInRoot`.
- **Tier 2 (`type: http`, server-side cached):**
  - Configured declaratively under `http:` in `services.yaml` with `${ENV_VAR}` interpolation at catalog parse/reload time.
  - Missing/empty `${ENV_VAR}` marks the widget `sourceState: "unconfigured"` gracefully without failing catalog reload. Resolved URLs and header values are never logged or returned to clients.
  - Enforces TTL caching with per-key `singleflight` coalescing, short negative-cache backoff (`min(ttl, 2s)`), `CLOCKTOWER_WIDGET_HTTP_TIMEOUT` (`3s` default), `CLOCKTOWER_WIDGET_MAX_BODY_BYTES` (`512 KiB` default), max 3 redirects, blocked cross-host redirects and HTTPS→HTTP downgrades, and stripped sensitive headers (`Authorization`, `Proxy-Authorization`, `Cookie`, and configured `http.headers`) on redirects.
- **Hardened Media Proxy (`GET /api/v1/widgets/{id}/media?ref=...`):**
  - Resolves only opaque AES-256-GCM server-issued `ref` tokens cryptographically bound to `(widgetID, username)` with a 1-hour expiry and re-checked against `media_proxy.allowed_origins` on every request. Arbitrary client URLs are rejected.
  - Allowlists raster MIME types only: `image/png`, `image/jpeg`, `image/webp`, `image/gif`, `image/avif`. **Explicitly blocks `image/svg+xml`** (and SVG/XML/HTML byte signatures even if disguised with a raster `Content-Type`).
  - Always emits `X-Content-Type-Options: nosniff`, `Cache-Control: private, max-age=300`, and `Content-Security-Policy: default-src 'none'; sandbox`.
  - Enforces `CLOCKTOWER_WIDGET_MEDIA_MAX_BYTES` (`2 MiB` default per image) and a byte-bounded in-memory LRU cache (`CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES`, `16 MiB` default, 5m entry TTL).
- **Environment Variables:**
  - `CLOCKTOWER_WIDGETS_DIR` (default: `/status/widgets`)
  - `CLOCKTOWER_WIDGET_DEFAULT_STALE_AFTER` (default: `24h`)
  - `CLOCKTOWER_WIDGET_DEFAULT_TTL` (default: `60s`)
  - `CLOCKTOWER_WIDGET_HTTP_TIMEOUT` (default: `3s`)
  - `CLOCKTOWER_WIDGET_MAX_BODY_BYTES` (default: `524288` / `512 KiB`)
  - `CLOCKTOWER_WIDGET_MEDIA_MAX_BYTES` (default: `2097152` / `2 MiB`)
  - `CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES` (default: `16777216` / `16 MiB`)
- **BFF Endpoints (`api/openapi.yaml`):**
  - `GET /api/v1/widgets`
  - `GET /api/v1/widgets/{id}`
  - `GET /api/v1/widgets/{id}/media?ref=...`
- **Write Side-Effects:** None (strictly read-only).

## 3. Input / Payload Schema

### 3.1 File-Backed Widget JSON (`type: file`)

Normalized `camelCase` payload with RFC3339 `updatedAt`:

```json
{
  "username": "alice",
  "updatedAt": "2026-12-31T05:00:00Z",
  "sourceState": "ok",
  "badge": {
    "label": "Continue",
    "value": "2",
    "numericValue": 2,
    "format": "number",
    "tone": "ok"
  },
  "metrics": [],
  "progress": [],
  "items": [
    {
      "id": "item-1",
      "title": "Andor",
      "subtitle": "S01E06 · The Eye",
      "meta": "24m left",
      "url": "https://jellyfin.home.example.test/web/index.html#!/details?id=item-1",
      "imageUrl": "http://mockserver:18080/mock/widgets/poster-andor.png",
      "progressPercent": 58,
      "tone": "ok"
    }
  ]
}
```

- For `per_user: true`, if `username` is present and does not match the authenticated caller, Clocktower rejects the payload with `sourceState: "error"`.
- `imageUrl` is rewritten to `/api/v1/widgets/{id}/media?ref=<opaque>` only when its origin matches `media_proxy.allowed_origins`; otherwise it is omitted (`null`).

### 3.2 Normalized BFF Model (`WidgetData`)

Returned by `GET /api/v1/widgets` (wrapped in `{ widgets, updatedAt }`) and `GET /api/v1/widgets/{id}`:

- `type`: `"file" | "http"`
- `template`: `"stat-badges" | "progress" | "kv" | "list" | "media-row"`
- `placement`: `"sidebar" | "top" | "above-groups" | "below-groups" | "service-card"`
  - **UI mapping (`ADR-008`):** With zero breaking changes to `services.yaml` or `/api/v1/widgets`, standalone placements (`sidebar`, `top`, `above-groups`, `below-groups`) all consolidate onto the responsive **Home Widget Canvas** (`/`), ordered and toggled per user in **Customize Widgets**. `service-card` micro-badges render directly on `/apps` (and pinned **Quick Launch** cards on `/`). `media-row` widgets span the full canvas width and render a dark-industrial fallback poster if artwork fails or returns 404.
- `sourceState`: `"ok" | "stale" | "missing" | "error" | "unconfigured"`
- `sensitive`: `boolean`
- `updatedAt`: RFC3339 nullable timestamp
- `degradedReason`: nullable safe diagnostic (never contains host paths, upstream URLs, or secrets)
- `badge`: nullable `{ label, value, numericValue, format, currency, tone }`
- `metrics[]`, `progress[]`, `items[]` (always arrays, never `null`)

## 4. Stale, Missing & Error Behavior

- **Unconfigured (`type: http` missing `${ENV_VAR}`):** `200 OK` with `sourceState: "unconfigured"` and zero upstream requests.
- **Stale (`updatedAt` older than `stale_after` / `CLOCKTOWER_WIDGET_DEFAULT_STALE_AFTER`):** `200 OK` with `sourceState: "stale"` and safe `degradedReason` while keeping payload values visible.
- **Missing (`type: file` file or directory absent):** `200 OK` with `sourceState: "missing"`.
- **Malformed JSON, symlink escape, username mismatch, upstream timeout, oversized response, HTTP error:** `200 OK` with `sourceState: "error"` and safe `degradedReason` (never crashing the dashboard or leaking secrets/paths).
- **RBAC denial on direct endpoint:** `401 Unauthorized` (unauthenticated) or `403 Forbidden` (authenticated without access).
- **Media proxy errors:** `400` (malformed/expired `ref`), `403` (RBAC denied, user mismatch, or disallowed origin), `404` (widget or upstream image not found), `415` (blocked SVG or non-raster MIME type), `502` (upstream failure or >2 MiB image cap).

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/status/widgets/homelab-storage.json` (`progress`, global)
  - `fixtures/status/widgets/jellyfin-continue/alice.json` (`media-row`, `per_user: true`; `bob.json` intentionally omitted)
  - `fixtures/status/widgets/finance-snapshot/alice.json` (`kv`, `per_user: true`, `sensitive: true`)
  - `fixtures/status/widgets/admin-ops-queue.json` (`list`, `admin_only: true`)
  - `fixtures/status/widgets/restic-summary.json` (`service.widget` on admin-only `restic-browser`)
  - `fixtures/status/widgets/stale-sample.json` (intentionally stale `updatedAt`)
  - `fixtures/services.yaml` (top-level `widgets:` and `service.widget` examples)
  - `backend/cmd/mockserver` (`/mock/widgets/paperless-inbox.json`, `/mock/widgets/poster-*.png`, `/mock/widgets/unsafe.svg`)
- **How to exercise locally:** Set `CLOCKTOWER_WIDGETS_DIR=fixtures/status/widgets` (plus optional `CLOCKTOWER_MOCK_WIDGET_BASE_URL` and `CLOCKTOWER_MOCK_WIDGET_TOKEN` for the `paperless` HTTP widget) alongside `mockserver`.
