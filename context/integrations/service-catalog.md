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
    allowed_groups: []          # optional list of Authentik groups; empty/omitted = visible to all authenticated users
    services:
      - id: "jellyfin"          # required unique kebab-case service slug
        name: "Jellyfin"        # required display name
        description: "..."      # required short description
        url: "https://..."      # required launch URL (http/https)
        icon: "jellyfin.svg"    # required icon filename under CLOCKTOWER_ICONS_DIR -> served at /icons/{filename}
        container: "jellyfin"   # optional Docker container name matched against docker-socket-proxy
        allowed_groups: []      # optional per-service Authentik group allowlist
        open_in_new_tab: true   # optional bool (default: true)
```

### 3.2 Server-Side RBAC Filtering Rules

- Evaluated on the backend before serializing `/api/v1/services`:
  1. If `group.allowed_groups` is non-empty, the caller must have `isAdmin == true` **or** share at least one group with `group.allowed_groups`. Otherwise, the entire group and all its services are stripped.
  2. For each remaining service, if `service.allowed_groups` is non-empty, the caller must have `isAdmin == true` **or** share at least one group with `service.allowed_groups`. Unauthorized service cards are stripped before serialization.
  3. Any group left with zero visible services after per-service filtering is also stripped.
  4. Never return `allowed_groups` enforcement logic as client-side-only hiding (Invariant #1).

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
