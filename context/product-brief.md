# Product Brief — Clocktower

Clocktower is a lightweight, config-driven, self-hosted server homepage web application replacing `gethomepage/homepage`, deployed as a single Docker container with provider-agnostic authentication (native OIDC or generic reverse-proxy Forward Auth).

---

## 1. Authentication, Identity & Access Control

- **Provider-Agnostic Pluggable Auth (`ADR-003`):**
  - **Native OIDC (`CLOCKTOWER_AUTH_MODE=oidc`):** Built-in OpenID Connect Authorization Code + PKCE relying party supporting any standard OIDC identity provider (Keycloak, Authentik, Authelia, Pocket ID, Okta, Auth0, Entra ID, Google, Kanidm, Zitadel, etc.) with configurable claim mapping, optional UserInfo enrichment, and encrypted `HttpOnly` session cookies.
  - **Generic Forward Auth (`CLOCKTOWER_AUTH_MODE=forward_auth`):** Stateless reverse-proxy header authentication with configurable header names (`Remote-User`, `Remote-Groups`, `Remote-Name`, `Remote-Email`, `Remote-Avatar` by default) compatible with any auth proxy or gateway.
- **Profile & Avatar Fallback:** Uses standard OIDC `picture`/UserInfo claims or the configured Forward Auth avatar header, falling back cleanly to server-computed initials/SVG badges when unavailable.
- **Server-Side RBAC:**
  - Admin privileges are determined exclusively on the backend using configured admin group (`CLOCKTOWER_ADMIN_GROUP`, default `admins`) or a designated admin username (`CLOCKTOWER_ADMIN_USER`).
  - Service cards and sections support optional group/role-based visibility filtered on the server so users only receive and see items they are permitted to access.
- **Account Actions:** Consolidated Radix **Avatar Account Menu** (`ADR-008`) containing Refresh, Privacy Mode, Customize Widgets, Default Landing preference (`Auto` / `Home` / `Apps`), configurable external profile link (`CLOCKTOWER_AUTH_PROFILE_URL`), and sign-out action (`CLOCKTOWER_AUTH_SIGNOUT_URL`, defaulting to `/auth/logout` in OIDC mode or `/logout` in Forward Auth mode).

## 2. Core User Interface & Features

- **Default Theme & Runtime CSS Override:**
  - Ships with the built-in **Clocktower Default** dark graphite theme (`data-ct-theme="default"`), powered by `--ct-*` CSS custom properties and semantic `data-ct-*` DOM hooks (`context/design-system.md`).
  - Supports zero-rebuild runtime theme overrides via a **single optional read-only `custom.css` file** (`CLOCKTOWER_CUSTOM_CSS_PATH`, served at `GET /custom.css` with a 512 KiB / `524,288` B cap and safe `200 OK` empty comment fallback when unmounted).
- **Personalized Hero / Header:**
  - Time-of-day greeting, user avatar with online indicator, live local clock/date, and dynamic page title.
- **Categorized Service Launcher (`services.yaml`):**
  - Config-driven **YAML (`services.yaml`)** groups and service cards containing: `id`, `name`, `description`, `url`, `icon`, optional Docker `container` name, optional `allowed_groups`, `collapsed`, and `open_in_new_tab`.
  - Initial catalog scale: 25 services across 3 groups (*Media*, *Cloud & Storage*, and a collapsible 16-app *ArtCraft Creative Suite*).
  - **Live Container Health:** Backend queries a read-only `docker-socket-proxy` (`http://docker-proxy:2375`) to display live container health (`running`, `healthy`, `unhealthy`, `exited`, `unknown`, `none`) on each linked service card.
  - **Scalable UX & Per-User Personalization (`ADR-006`):** Handles large groups gracefully with collapsible/filterable sections (collapse overrides persisted per user in `localStorage`), pinned **Quick Launch** favorites (4–8 services dynamically pruned against the server-side RBAC catalog), global **Privacy Mode** eye toggle blurring sensitive metrics (`data-ct-privacy-mode` / `data-ct-sensitive`), instant search, and a ranked fuzzy `Cmd/Ctrl+K` command palette with an extensible hook for future pluggable widgets.
  - **Smart Polling (`ADR-006`):** Pauses background polling when `document.hidden === true` and suspends 5-second `/api/v1/telemetry` + high-frequency admin panel polling outside **System & Ops** (retaining a lightweight initial fetch for the masthead Ops status dot).
- **Hybrid `Home` / `Apps` / `System & Ops` Shell with Auto-Fallback (`ADR-008`):**
  - Slim persistent Left Tower rail (`~248px` on desktop, compact sticky top bar on mobile) with primary navigation (`Home` / `Apps` / RBAC-gated `System & Ops`).
  - **`Home` (`/`):** Pinned **Quick Launch** favorites plus a responsive multi-column **Widget Canvas** consolidating Weather, Personal Media, and enabled pluggable widgets (with progressive disclosure for multi-bar `progress` widgets and per-user customize/reorder modal).
  - **Auto-Fallback Rule:** When a user has zero enabled, visible Home widgets (excluding quietly collapsed `missing`/`unconfigured` widgets), `/` renders the **Apps** catalog directly and hides the empty `Home` nav item so users never land on a blank screen.
  - **`Apps` (`/apps`):** Distraction-free categorized service catalog with group filter tabs, inline `/` search, density switch, contextual `Expand all` / `Collapse all` toggle, quiet healthy cards, desktop hover/focus actions, and touch `⋮` menus.
  - **Smart Polling (`ADR-006`):** Pauses background polling when `document.hidden === true` and suspends 5-second `/api/v1/telemetry` + high-frequency admin panel polling outside **System & Ops**.
- **Pluggable Two-Tier Widget Engine (`ADR-005`):**
  - Declarative, zero-rebuild widgets configured in `services.yaml` (`type: file` zero-credential default under `/status/widgets` or `type: http` server-side cached with `${ENV_VAR}` interpolation, TTL/`singleflight`, and safe redirect guards) plus a hardened raster-only media proxy (`/api/v1/widgets/{id}/media?ref=...`).
  - Ships 5 tokenized (`--ct-*`, `data-ct-*`) built-in templates (`stat-badges`, `progress`, `kv`, `list`, `media-row`), IEC/locale value formatters (`number`, `bytes`, `currency`, `percent`, `duration`, `text`), 5 placements (`sidebar`, `top`, `above-groups`, `below-groups`, `service-card` micro-badges in `standard` and `compact` densities), and graceful non-fatal states (`stale`, `missing`, `unconfigured`, `error`).
  - **Strict RBAC & Privacy Mode Reveal:** Server-side filtering enforces `admin_only`, `allowed_groups`, and stricter parent intersection on `service.widget`. Widgets marked `sensitive: true` blur by default with a per-widget eye-icon reveal toggle (`data-ct-widget-reveal`), re-blur immediately when global **Privacy Mode** is enabled, omit blurred items from `Cmd/Ctrl+K`, and never leak unmasked values via `title`, `aria-label`, or tooltip attributes while blurred.
  - Non-sensitive widget `items[]` register automatically in `Cmd/Ctrl+K` ranked fuzzy search via the extensible item provider hook.
- **Unified System & Ops View (`ADR-004`, `ADR-008`):**
  - Server-side RBAC restricts Host Vitals (`GET /api/v1/telemetry`) to admins by default plus optional `CLOCKTOWER_TELEMETRY_GROUPS`, while keeping Security/IPS, Backup/DR, Updates, and admin shortcuts strictly admin-only.
  - Single-row sticky Ops bar with far-left back anchor, scrollable tabs on mobile, and external shortcuts inline (`>=1400px`) or grouped under `"Tools ▾"` (`<1400px`).

## 3. Admin-Only Operations & Observability

> Strictly enforced on the backend (`401`/`403`); completely absent from API responses and UI for non-admin users. Raw host-exported JSON schemas remain explicitly marked **`TBD`** behind pluggable Go adapters, exposing normalized status responses with `sourceState` (`ok | stale | missing | error`).

- **Security & IPS Monitor:**
  - Summary status pill + inline detail panel inside the unified System & Ops view backed by a mounted `:ro` JSON file.
  - Surfaces Fail2Ban jails, active bans, ban history, flagged probes, CrowdSec collaborative IPS status/decisions, and GeoIP2 edge filter drops.
- **Backup & DR Monitor:**
  - Summary status pill (`ok` / `stale` / `error`) + inline detail panel inside the unified System & Ops view backed by a mounted `:ro` JSON file.
  - Surfaces nightly cross-drive Restic backup status, repository sizes (HDD & NVMe tiers), weekly verify drill status, and errors.
- **Service Update Monitor:**
  - Summary status pill (pending update count) + inline detail panel inside the unified System & Ops view backed by a mounted `:ro` JSON file.
  - Lists outdated/unpinned services with release links and notes.
  - Includes an **on-demand refresh trigger** (atomically writing a debounced trigger file to a scoped `:rw` mount watched by systemd on the host) and **generalized config-driven admin actions** (`services.yaml` top-level `actions:`, strictly `admin_only: true`, per-action cooldown, optional confirmation dialog, post-trigger burst-polling per `ADR-007`), plus optional **Drive S.M.A.R.T. and iGPU/QSV telemetry** merged from `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`.
- **Admin Tool Shortcuts & Templated Container Log Links (`ADR-006`):**
  - Quick-launch links to external admin tools (metrics dashboard and live container logs).
  - Optional generic URL template (`CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` with `{container}` placeholder, supporting tools such as Dozzle, Portainer, or Grafana/Loki) exposed strictly to admins (`me.isAdmin === true`) on service cards with a `container` field, visually highlighted on `unhealthy`/`exited` status.

## 4. Extensibility Goal

- Adding or editing services (`services.yaml`), groups, custom icons (`CLOCKTOWER_ICONS_DIR`), or theme overrides (`CLOCKTOWER_CUSTOM_CSS_PATH`) is purely config/asset-driven via mounted `:ro` paths—never requiring a Docker image rebuild.
