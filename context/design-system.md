# Design System — Clocktower Default Theme & CSS Contract

Visual, token, and DOM hook contract for Clocktower. Defines the built-in default dark glassmorphic theme (**Clocktower Default**) and the zero-rebuild runtime CSS override contract.

---

## 1. Visual Identity & Default Theme

- **Default Theme Name:** **Clocktower Default** (`data-ct-theme="default"`).
- **Surface Language:** Deep dark slate canvas paired with translucent frosted-glass cards, subtle luminous borders, crisp typography, and restrained purple/cyan glow accents.
- **Token-First Architecture:** All component styles, layouts, status indicators, and modals consume `--ct-*` CSS custom properties and target semantic `data-ct-*` DOM attributes so operators can re-theme Clocktower at runtime without modifying or rebuilding the application.

## 2. CSS Custom Properties (`:root`)

Clocktower ships **Clocktower Default** tokens on `:root`:

```css
:root {
  /* Surfaces & Glass */
  --ct-bg-canvas: #09090f;
  --ct-bg-surface: rgba(17, 17, 27, 0.72);
  --ct-bg-surface-elevated: rgba(24, 24, 38, 0.85);
  --ct-bg-glass: rgba(19, 19, 32, 0.60);
  --ct-border-subtle: rgba(148, 163, 184, 0.14);
  --ct-border-accent: rgba(168, 85, 247, 0.35);
  --ct-backdrop-blur: 16px;

  /* Typography */
  --ct-text-primary: #f8fafc;
  --ct-text-secondary: #cbd5e1;
  --ct-text-muted: #94a3b8;
  --ct-font-sans: Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  --ct-font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;

  /* Brand & Semantic Colors */
  --ct-accent-primary: #a855f7;
  --ct-accent-secondary: #38bdf8;
  --ct-accent-tertiary: #6366f1;
  --ct-status-ok: #10b981;
  --ct-status-warn: #f59e0b;
  --ct-status-error: #f43f5e;
  --ct-glow-primary: 0 0 24px rgba(168, 85, 247, 0.25);

  /* Radii */
  --ct-radius-sm: 0.5rem;
  --ct-radius-md: 0.75rem;
  --ct-radius-lg: 1rem;
  --ct-radius-pill: 9999px;
}
```

### Semantic Color Guidance

| Token | Value | Usage Guidance |
| :--- | :--- | :--- |
| `--ct-bg-canvas` | `#09090f` | Root page canvas background |
| `--ct-bg-surface` | `rgba(17, 17, 27, 0.72)` | Primary card & panel glass fill |
| `--ct-bg-surface-elevated` | `rgba(24, 24, 38, 0.85)` | Hover states, modals, command palette |
| `--ct-bg-glass` | `rgba(19, 19, 32, 0.60)` | Telemetry bar, hero strip, subtle containers |
| `--ct-accent-primary` | `#a855f7` | Brand identity, primary highlights, focus rings, active states |
| `--ct-accent-secondary` | `#38bdf8` | Informational metrics, links, cool telemetry states |
| `--ct-accent-tertiary` | `#6366f1` | Gradient pairings with purple, subtle interactive accents |
| `--ct-status-ok` | `#10b981` | Online indicators, healthy containers, `ok` backup/security states |
| `--ct-status-warn` | `#f59e0b` | Warning, `stale` data, warm CPU temp band, pending updates |
| `--ct-status-error` | `#f43f5e` | Error, `unhealthy` containers, hot CPU temp band, active threat/bans |

## 3. Semantic `data-ct-*` DOM Hooks

Components expose stable `data-ct-*` attributes so custom CSS overrides remain durable across frontend releases:

| Attribute | Element / Region |
| :--- | :--- |
| `data-ct-theme="default"` | Root application wrapper (`<html>` or top-level shell) |
| `data-ct-shell` | Main page layout container |
| `data-ct-hero` | Personalized greeting, avatar, clock, and account actions |
| `data-ct-telemetry-bar` | Host CPU, RAM, disk, network, temperature, and uptime strip |
| `data-ct-weather-widget` | Cached OpenMeteo weather summary inside telemetry bar |
| `data-ct-media-strip` | Per-user Streamystats/Jellyfin highlights strip |
| `data-ct-admin-bar` | Admin-only observability pills and shortcut bar |
| `data-ct-admin-pill="security\|backups\|updates"` | Individual admin summary pill trigger |
| `data-ct-admin-modal="security\|backups\|updates"` | Accessible detail dialog for each admin monitor |
| `data-ct-service-groups` | Container holding all authorized service groups |
| `data-ct-group="<group-id>"` | Individual service group section (e.g., `media`, `artcraft-creative-suite`) |
| `data-ct-service-card="<service-id>"` | Individual service launcher card |
| `data-ct-status="<state>"` | Status indicator / badge reflecting normalized state (`ok`, `stale`, `missing`, `error`, `healthy`, `unhealthy`, `running`, `exited`, `unknown`, `none`) |
| `data-ct-command-palette` | Keyboard-driven `Cmd/Ctrl+K` quick-launch overlay |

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

- **Scannable at a Glance:** The hero, telemetry/weather bar, and admin summary pills communicate system health immediately without opening modals.
- **Progressive Disclosure for Admin Details:** Admin monitors surface compact status pills (`data-ct-admin-pill`) in the main view and open dedicated detail modals (`data-ct-admin-modal`) on demand.
- **Large Group Ergonomics:** Groups like the 16-app *ArtCraft Creative Suite* default to `collapsed: true` in `services.yaml` and support instant search plus a `Cmd/Ctrl+K` command palette (`data-ct-command-palette`).
- **Graceful Fallbacks:** Missing user avatars fall back cleanly to initials/SVG badges; missing icons, unmounted `custom.css`, or degraded/stale/missing host status feeds render neat fallback states without layout shift.
