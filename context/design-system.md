# Design System — Clocktower Default Theme & CSS Contract

Visual, token, and DOM hook contract for Clocktower. Defines the built-in default **Horological Tower & Courtyard** dark graphite theme (**Clocktower Default**) and the zero-rebuild runtime CSS override contract.

---

## 1. Visual Identity & Default Theme

- **Default Theme Name:** **Clocktower Default** (`data-ct-theme="default"`).
- **Spatial Architecture:** **The Slim Horological Tower & Courtyard (`ADR-008`)** — a slim persistent Left Tower navigation rail (`~248px` at `>=1024px`, compact sticky top bar on `<1024px`) holding the brand mark, chronometer dial + tabular clock + full-width `18.5px` `h1` greeting, primary navigation (`Home` / `Apps` / `System & Ops` [RBAC-gated]), recessed `⌘K` trigger, and consolidated Radix **Avatar Account Menu** (plus 1-click desktop **Privacy Mode** toggle). The fluid right workspace splits cleanly between **Home** (`/` — Quick Launch + responsive multi-column **Widget Canvas** with zero-widget auto-fallback), **Apps** (`/apps` — distraction-free categorized service catalog with 2-col layout below `1328px` and 3-col at `>=1328px`), and the single-row unified **System & Ops** hub (`/ops/*`, RBAC-gated per `ADR-004`).
- **Surface Language:** Anodized Basalt Graphite layers (`#0D0F10` → `#131617` → `#1A1E20`), `1px` structural hairlines, whisper-subtle Tower dot registration texture, self-hosted `Instrument Sans Variable` + `IBM Plex Mono` typography with tabular numerals, and a restrained horological accent triad (**Mineral Sage** `#7EB39A`, **Burnished Brass** `#C9A86A`, **Barometric Slate** `#7FA6BF`).
- **Token-First Architecture:** All component styles, layouts, status indicators, and modals consume `--ct-*` CSS custom properties and target semantic `data-ct-*` DOM attributes so operators can re-theme Clocktower at runtime without modifying or rebuilding the application.

## 2. CSS Custom Properties (`:root`)

Clocktower ships **Clocktower Default** tokens on `:root` (23 canonical contract tokens + derived `color-mix()`/layout helpers):

```css
:root {
  /* Surfaces — Anodized Basalt Graphite */
  --ct-bg-canvas: #0D0F10;
  --ct-bg-surface: #131617;
  --ct-bg-surface-elevated: #1A1E20;
  --ct-bg-glass: rgba(19, 22, 23, 0.84);

  /* Structural Hairlines & Diffusion */
  --ct-border-subtle: rgba(226, 232, 228, 0.085);
  --ct-border-accent: rgba(126, 179, 154, 0.36);
  --ct-backdrop-blur: 14px;

  /* Ink Hierarchy */
  --ct-text-primary: #EDF1EE;
  --ct-text-secondary: #B0BBB5;
  --ct-text-muted: #839089;

  /* Self-Hosted Typography */
  --ct-font-sans: 'Instrument Sans Variable', 'Instrument Sans', ui-sans-serif, system-ui, sans-serif;
  --ct-font-mono: 'IBM Plex Mono', ui-monospace, SFMono-Regular, Menlo, monospace;

  /* Horological Accent Triad */
  --ct-accent-primary: #7EB39A;
  --ct-accent-secondary: #C9A86A;
  --ct-accent-tertiary: #7FA6BF;

  /* Semantic Telemetry & Container Status */
  --ct-status-ok: #6EBD94;
  --ct-status-warn: #D4A75A;
  --ct-status-error: #E07676;

  /* Subtle Hairline Focus Halo */
  --ct-glow-primary: rgba(126, 179, 154, 0.14);

  /* Precision-Machined Radii */
  --ct-radius-sm: 4px;
  --ct-radius-md: 8px;
  --ct-radius-lg: 12px;
  --ct-radius-pill: 9999px;
}
```

### Semantic Color Guidance

| Token | Value | Usage Guidance |
| :--- | :--- | :--- |
| `--ct-bg-canvas` | `#0D0F10` | Root Courtyard basalt graphite canvas background |
| `--ct-bg-surface` | `#131617` | Left Tower surface, featured service tiles, studio shelf, media ledger |
| `--ct-bg-surface-elevated` | `#1A1E20` | Hover states, icon pedestals, disk tracks, elevated overlays |
| `--ct-bg-glass` | `rgba(19, 22, 23, 0.84)` | Sticky Courtyard control bar, frosted Command Palette |
| `--ct-accent-primary` | `#7EB39A` | Mineral Sage primary accent — active tabs, CPU sparkline, tower crown, primary CTAs |
| `--ct-accent-secondary` | `#C9A86A` | Burnished Brass secondary accent — chronometer second hand, seconds readout, media ledger rule |
| `--ct-accent-tertiary` | `#7FA6BF` | Barometric Slate tertiary accent — memory sparkline, cool thermal band, weather micro-icons |
| `--ct-status-ok` | `#6EBD94` | Online indicator, healthy/running containers, live host vitals |
| `--ct-status-warn` | `#D4A75A` | Warning, `stale` data, warm CPU temp band, high disk usage |
| `--ct-status-error` | `#E07676` | Error, `unhealthy`/`exited` containers, hot CPU temp band, critical disk usage |

## 3. Semantic `data-ct-*` DOM Hooks

Components expose stable `data-ct-*` attributes so custom CSS overrides remain durable across frontend releases:

| Attribute | Element / Region |
| :--- | :--- |
| `data-ct-theme="default"` | Root application wrapper (`<html>` or top-level shell) |
| `data-ct-shell` | Main two-zone Tower & Courtyard layout container |
| `data-ct-hero` | Masthead, SVG chronometer dial, tabular clock, greeting, and account actions |
| `data-ct-telemetry-bar` | Host CPU/RAM oscilloscopes, vernier disk bars, network flux, temperature, uptime, and optional S.M.A.R.T./GPU panels |
| `data-ct-telemetry-smart` | Optional Drive S.M.A.R.T. health/temperature panel (`CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`, `ADR-007`) |
| `data-ct-telemetry-gpu` | Optional iGPU / QSV load, temperature, and wattage panel (`CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`, `ADR-007`) |
| `data-ct-weather-widget` | Cached OpenMeteo atmospheric widget inside the Personal Widget Rail |
| `data-ct-media-strip` | Per-user Streamystats/Jellyfin Personal Screening Ledger widget |
| `data-ct-widget-rail` | Customizable Left Tower widget container (`ADR-004`) |
| `data-ct-widget="<id>"` | Individual sidebar widget card (`weather`, `media`, and pluggable `placement: "sidebar"` widgets) |
| `data-ct-widget-region="top\|above-groups\|below-groups"` | Courtyard standalone pluggable widget region container (`ADR-005`) |
| `data-ct-widget-card="<widget-id>"` | Standalone pluggable widget card rendered in sidebar or Courtyard regions (`ADR-005`) |
| `data-ct-widget-template="stat-badges\|progress\|kv\|list\|media-row"` | Active built-in template variant on `data-ct-widget-card` (`ADR-005`) |
| `data-ct-widget-placement="sidebar\|top\|above-groups\|below-groups\|service-card"` | Configured placement on `data-ct-widget-card` (`ADR-005`) |
| `data-ct-widget-sensitive="true"` | Marks pluggable widgets containing `sensitive: true` values (`ADR-005`) |
| `data-ct-widget-blurred="true\|false"` | Tracks current blur state on sensitive widget cards and service micro-widgets (`ADR-005`) |
| `data-ct-widget-reveal="<widget-id>"` | Per-widget eye-icon toggle button revealing or re-blurring sensitive widget values (`ADR-005`) |
| `data-ct-service-widget="<widget-id>"` | Service-card micro-widget badge strip attached to `ServiceCard` in both `standard` and `compact` densities (`ADR-005`) |
| `data-ct-tone="neutral\|ok\|warn\|error"` | Semantic tone hook driving `--ct-tone-*` pill, dot, and progress bar colors (`ADR-005`) |
| `data-ct-media-card="<item-id>"` | Poster/thumbnail card inside `media-row` widget shelves using proxied raster images (`ADR-005`) |
| `data-ct-nav` / `data-ct-nav-item="home\|apps\|ops"` | Primary Left Tower navigation rail (`Home` hidden when user has zero visible widgets; `ops` RBAC-gated) (`ADR-008`) |
| `data-ct-account-menu` | Consolidated Radix Avatar Account Menu trigger (`Refresh`, `Privacy Mode`, `Customize Widgets`, `Default Landing`, `Profile`, `Sign out`) (`ADR-008`) |
| `data-ct-home-view` / `data-ct-widget-canvas` | Home workspace container and responsive multi-column Widget Canvas consolidating Weather, Personal Media, and standalone pluggable widgets (`ADR-008`) |
| `data-ct-apps-view` | Distraction-free Apps service catalog view (`/apps`, or `/` during zero-widget auto-fallback) (`ADR-008`) |
| `data-ct-card-menu="<service-id>"` | Touch/mobile `⋮` card action menu (`≥44×44px`) (`ADR-008`) |
| `data-ct-progress-toggle="<widget-id>"` | Progressive-disclosure toggle collapsing multi-bar `progress` widgets behind `"Show categories"` (`ADR-008`) |
| `data-ct-media-fallback` | Dark-industrial fallback poster rendered when `media-row` artwork is missing, 404, or `naturalWidth === 0` (`ADR-008`) |
| `data-ct-ops-tools-menu` | Compact `"Tools ▾"` Radix dropdown grouping external admin shortcuts below `1400px` (`ADR-008`) |
| `data-ct-view-switcher` | Legacy masthead view switcher hook retained for compatibility (`ADR-004`) |
| `data-ct-ops-view` | Unified tabular System & Ops Courtyard workspace merging Host Vitals and Admin Operations (`ADR-004`) |
| `data-ct-admin-actions` | Config-driven admin-only Host Actions panel below Ops tabs (`ADR-007`, hidden for non-admins) |
| `data-ct-admin-action` | Per-action trigger button (`data-ct-admin-action="<id>"`) with confirm dialog and burst-poll state |
| `data-ct-widget-customize-modal` | Accessible Radix dialog for customizing Personal Widget Rail order and visibility (`ADR-004`) |
| `data-ct-admin-bar` | Admin observability summary strip and external tool shortcuts |
| `data-ct-admin-pill="security\|backups\|updates"` | Individual admin summary pill / tab trigger |
| `data-ct-admin-panel="security\|backups\|updates"` | Inline detail panel for each admin monitor inside System & Ops (`ADR-004`) |
| `data-ct-admin-shortcut="<id>"` | External admin tool shortcut link (`metrics`, `logs`) |
| `data-ct-service-groups` | Container holding all authorized service groups |
| `data-ct-quick-launch` | Pinned Quick Launch favorites row (up to 8 services, RBAC-pruned) above service groups (`ADR-006`) |
| `data-ct-group="<group-id>"` | Individual service group section (e.g., `media`, `artcraft-creative-suite`) |
| `data-ct-service-card="<service-id>"` | Individual service launcher card container (featured tile or compact studio cartridge) |
| `data-ct-pin-service="<service-id>"` | Per-card pin/unpin button for Quick Launch favorites (`ADR-006`) |
| `data-ct-container-logs="<container>"` | Admin-only quick-inspect container log link rendered strictly when `me.isAdmin === true` (`ADR-006`) |
| `data-ct-logs-alert="true"` | Alert highlight attribute on `data-ct-container-logs` when container status is `unhealthy` or `exited` |
| `data-ct-privacy-mode="true\|false"` | Root shell attribute toggling global blur for sensitive values (`ADR-006`) |
| `data-ct-privacy-toggle` | Masthead Privacy Mode eye toggle button (`ADR-006`) |
| `data-ct-sensitive` | Sensitive personal or operational metric element blurred when `data-ct-privacy-mode="true"` (reveals on hover/focus for bare attribute; `data-ct-sensitive="hidden"` stays strictly blurred with zero attribute/a11y leakage until toggled, `data-ct-sensitive="revealed"` displays unblurred) |
| `data-ct-status="<state>"` | Status indicator / badge reflecting normalized state (`ok`, `stale`, `missing`, `unconfigured`, `error`, `healthy`, `unhealthy`, `running`, `exited`, `unknown`, `none`) |
| `data-ct-command-palette` | Keyboard-driven `Cmd/Ctrl+K` quick-launch overlay with ranked fuzzy search and extensible widget items (`ADR-006`) |

## 4. Runtime CSS Override Contract (`custom.css`)

Operators can customize tokens or target `data-ct-*` hooks at runtime with **zero container rebuild**:

- **Configuration:** Single optional read-only file mounted via `CLOCKTOWER_CUSTOM_CSS_PATH` (for example `/config/custom.css`).
- **HTTP Endpoint:** `GET /custom.css` (unauthenticated static asset, `security: []`).
- **Cascade Order:** `<link rel="stylesheet" href="/custom.css" />` is loaded in `index.html` **after** the bundled Vite application stylesheet so `:root` overrides and `data-ct-*` rules win cleanly.
- **Size Cap:** **512 KiB (`524,288` bytes)** maximum. If the mounted file exceeds `524,288` bytes, the backend logs a warning and serves the safe empty CSS comment fallback instead.
- **Response Headers & Caching:**
  - `Content-Type: text/css; charset=utf-8`
  - `X-Content-Type-Options: nosniff`
  - `Cache-Control: no-cache`
  - Live `mtime` check + `ETag` so edits take effect on browser reload without restarting the container.
- **Unmounted / Missing Fallback:** Returns `200 OK` with `/* clocktower: no custom.css mounted */\n` so browsers produce zero 404 console errors and **Clocktower Default** renders cleanly.

## 5. UX & Scalability Principles

- **Scannable at a Glance & Owned UI Primitives (`ADR-008`):** Built strictly with Tailwind CSS v4 + existing Radix primitives and lightweight owned wrappers (`frontend/src/components/ui/`: `Button`, `IconButton`, `Menu`, `SectionHeading`, `Skeleton`) — no heavy styled component libraries. Enforces `≥44×44px` mobile / `≥36×36px` desktop hit targets, normalized type ramp (`h1` `18.5px`, `h2` `15.5px`, `h3` `11.5px`, `≥11px` floor), and token-only dark scrollbars (`color-scheme: dark`).
- **Progressive Disclosure for System & Ops:** Authorized admins and optional `CLOCKTOWER_TELEMETRY_GROUPS` members access `System & Ops` from the primary rail (`data-ct-nav-item="ops"`), toggling into the single-row sticky **System & Ops** bar (`data-ct-ops-view`, `data-ct-admin-bar`, `data-ct-admin-pill`, `data-ct-admin-panel`, `data-ct-admin-shortcut`, inline shortcuts at `>=1400px` / `"Tools ▾"` below `1400px`), leaving zero ops/admin DOM or network requests for unauthorized users.
- **Unified Card Geometry, Healthy Quietude & Large Group Ergonomics:** Healthy/running service cards omit `• running` / `• healthy` labels (badges appear for abnormal states only); desktop reveals `Logs`/`Pin`/`↗` on hover/focus (alert logs stay visible at rest); touch devices use a `⋮` menu. Grids render 1 col (`<640px`), 2 wide cols (`640–1327px`, incl. `1256px`), and 3+ cols (`>=1328px`). Multi-bar `progress` widgets collapse subcategories behind `"Show categories"`.
- **Graceful Fallbacks:** Missing user avatars fall back cleanly to monospace initials; missing icons fall back to Swiss architectural monogram SVGs; missing personal media stats collapse quietly without leaving awkward holes or noisy error boxes.
