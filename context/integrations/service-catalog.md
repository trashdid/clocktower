# Integration Contract: Service Catalog & Custom Icons (`services.yaml`)

> **Status:** Active
> **Last Updated:** 2026-12-28

## 1. Purpose & Visibility Scope

- **Purpose:** Provides the runtime-configurable catalog of service groups, service cards, Docker container links, and custom icon assets without requiring a container image rebuild.
- **Visibility / RBAC:** Authenticated User (server-side RBAC-filtered by `allowed_groups` before serialization); `GET /icons/{filename}` serves static icon assets safely for authenticated/UI rendering.

## 2. Source, Transport & Configuration

- **Transport:** Read-only (`:ro`) mounted YAML file and read-only (`:ro`) mounted icons directory read directly from the container filesystem.
- **Endpoint / Mount Path & Environment Variables:**
  - `CLOCKTOWER_SERVICES_CONFIG_PATH` — Path to the mounted service catalog YAML file (default: `/config/services.yaml`).
  - `CLOCKTOWER_ICONS_DIR` — Directory containing custom icon files served at `GET /icons/{filename}` (default: `/config/icons`).
- **Refresh / Caching Strategy:**
  - `services.yaml` uses file `mtime` (modification timestamp) detection on read/request so edits to the mounted config take effect automatically at runtime without restarting or rebuilding the container.
  - Icons are read directly from `CLOCKTOWER_ICONS_DIR` at request time (zero restart/rebuild when adding new icons).
- **Write Side-Effects:** None (strictly `:ro` filesystem reads).

## 3. Input / Payload Schema

### 3.1 Canonical `services.yaml` v1 Schema

Standardized on **YAML (`services.yaml`)**:

```yaml
version: 1
title: "Clocktower" # optional page title override
groups:
  - id: "media"                 # required unique kebab-case group slug
    name: "Media"               # required display title
    description: "..."          # optional
    icon: "media.svg"           # optional icon filename served via /icons/{filename}
    collapsed: false            # optional default UI collapsed state (default: false; true for 16-app ArtCraft)
    allowed_groups: []          # optional list of identity groups; empty/omitted = visible to all authenticated users
    services:
      - id: "jellyfin"          # required unique kebab-case service slug
        name: "Jellyfin"        # required display name
        description: "..."      # required short description
        url: "https://..."      # required launch URL (http/https)
        icon: "jellyfin.svg"    # required icon filename under CLOCKTOWER_ICONS_DIR -> served at /icons/{filename}
        container: "jellyfin"   # optional Docker container name matched against docker-socket-proxy
        allowed_groups: []      # optional per-service identity group allowlist
        open_in_new_tab: true   # optional bool (default: true)
        widget:                 # optional service-card micro-widget (see context/integrations/widgets.md)
          id: "service-jellyfin" # optional (defaults to "service-<service.id>")
          title: "Jellyfin"      # optional (defaults to service.name)
          type: "file"           # "file" | "http"
          template: "stat-badges" # "stat-badges" | "progress" | "kv" | "list" | "media-row"
          per_user: false        # allowed only when type: file
          stale_after: "24h"     # optional positive Go duration
          allowed_groups: []     # intersected with parent group & parent service allowed_groups
          admin_only: false      # optional bool (default: false)
          sensitive: false       # optional bool (default: false)

widgets:                        # optional top-level standalone widgets
  - id: "homelab-storage"       # required globally unique safe slug (^[a-zA-Z0-9._-]+$)
    title: "Storage Overview"   # required display title
    type: "file"                # "file" | "http"
    template: "progress"        # "stat-badges" | "progress" | "kv" | "list" | "media-row"
    placement: "sidebar"        # "sidebar" | "top" | "above-groups" | "below-groups"
    per_user: false             # allowed only when type: file
    stale_after: "24h"          # optional positive Go duration (file widgets)
    ttl: "60s"                  # optional positive Go duration (http widgets)
    allowed_groups: []          # optional group allowlist
    admin_only: false           # optional bool (default: false)
    sensitive: false            # optional bool (default: false)
    http:                       # required for type: http; disallowed for type: file
      url: "https://api.internal.example.test/stats" # supports ${ENV_VAR} interpolation
      headers:
        Authorization: "Bearer ${WIDGET_API_TOKEN}"  # never logged or serialized
      fields:
        - label: "Inbox"
          path: "$.count"       # JSONPath / gjson expression
          format: "number"      # optional: number | bytes | currency | percent | duration | text
          tone: "warning-if-gt-0" # optional: neutral | ok | warn | error | warning-if-gt-0
      items:                    # optional array mapping for list / media-row
        path: "$.items"
        title: "name"
        subtitle: "subtitle"
        meta: "meta"
        url: "url"
        image_url: "thumb"
        progress_percent: "progress"
        limit: 20               # default 20, max 100
    media_proxy:                # optional thumbnail proxy allowlist (no arbitrary client URLs)
      allowed_origins:
        - "https://api.internal.example.test"
      headers: {}
```

### 3.2 Server-Side RBAC Filtering Rules

- Evaluated on the backend before serializing `/api/v1/services` and `/api/v1/widgets*`:
  1. If `group.allowed_groups` is non-empty, the caller must have `isAdmin == true` **or** share at least one group with `group.allowed_groups`. Otherwise, the entire group and all its services are stripped.
  2. For each remaining service, if `service.allowed_groups` is non-empty, the caller must have `isAdmin == true` **or** share at least one group with `service.allowed_groups`. Unauthorized service cards are stripped before serialization.
  3. Any group left with zero visible services after per-service filtering is also stripped.
  4. **Widget RBAC intersection (`ADR-005`):**
     - If `widget.admin_only == true`, only callers with `isAdmin == true` may access the widget.
     - For `service.widget`, non-admin visibility is the **stricter intersection** of parent group `allowed_groups`, parent service `allowed_groups`, and widget `allowed_groups`. A widget can never widen access beyond its parent service or group.
     - `ServiceItem.widgetId` is omitted (`null`) whenever the caller is not authorized to view that service's widget.
  5. Never return `allowed_groups` enforcement logic as client-side-only hiding (Invariant #1).

- **Widget `${ENV_VAR}` interpolation:** Missing or empty referenced env vars in `http.url` or `http.headers` mark that widget `unconfigured` gracefully without failing `services.yaml` reload; resolved values are never logged or returned to clients. See [`widgets.md`](./widgets.md).

### 3.3 Icon Serving Safety Rules (`GET /icons/{filename}`)

- `filename` must be a single clean basename: reject any path containing `/`, `\`, `..`, NUL bytes, or empty segments with `400 Bad Request` or `404 Not Found`.
- Resolve `filepath.Join(iconsDir, cleanName)` and verify via `filepath.EvalSymlinks` (or `os.Root` / clean prefix check) that the target remains strictly inside `CLOCKTOWER_ICONS_DIR`.
- Allow only safe static raster/vector icon extensions:
  - `.svg` -> `Content-Type: image/svg+xml`
  - `.png` -> `Content-Type: image/png`
  - `.webp` -> `Content-Type: image/webp`
- Always set `X-Content-Type-Options: nosniff` on icon responses. Reject unsupported extensions or non-regular files.

## 4. Stale, Missing & Error Behavior

- **Missing `services.yaml` or unreadable path:** Return a graceful degraded state or `503 Service Unavailable` / empty catalog error without crashing the server process; log full filesystem error server-side only.
- **Malformed YAML or failed reload (`mtime` changed to invalid YAML):** Log parse error and either retain the last valid parsed snapshot (if one exists) with a degraded warning, or fail safely without panicking.
- **Missing icon file at `GET /icons/{filename}`:** Return `404 Not Found`; the UI falls back cleanly to a generic service monogram/SVG icon without layout shift.
- **Traversal attempt (`../`, `%2e%2e`, backslash, symlink escape):** Reject immediately (`400`/`404`) without reading outside `CLOCKTOWER_ICONS_DIR`.

## 5. Offsite Local Mock Fixture

- **Fixture paths:**
  - `fixtures/services.yaml` (25-service catalog across *Media*, *Cloud & Storage*, and the 16-app *ArtCraft Creative Suite* with RBAC group examples)
  - `fixtures/icons/*.svg` (sample sanitized SVG icons)
- **How to exercise locally:** Set `CLOCKTOWER_SERVICES_CONFIG_PATH=fixtures/services.yaml` and `CLOCKTOWER_ICONS_DIR=fixtures/icons` in local dev or automated tests.
