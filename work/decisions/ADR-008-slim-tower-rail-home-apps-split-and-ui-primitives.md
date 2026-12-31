# ADR-008: Slim Left Tower Rail, Hybrid Home/Apps Split & Shared UI Primitives

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

A live UI/UX audit of Clocktower `v0.4.0` across `1440×900`, `1256×900`, and `390×844` identified several structural and ergonomic gaps under the current unified Tower & Courtyard layout (`ADR-004`):

1. **Mobile above-the-fold burial (`390×844`):** The `aside` sidebar (`~771px` tall) stacks completely above `main`, pushing `Up Next` to `y ≈ 978px` and the first service card to `y ≈ 1271px` (`4289px` total height).
2. **Undersized interactive targets & cramped mobile header:** `54` of the first `80` interactive elements on mobile are `<40×40px` (e.g., `°F` toggle `21×15px`, location refresh `20×20px`, `Customize` `73×16px`, `Stats`/`Wrapped` `16.5px` tall, card `Logs`/`Pin` `24×24px`, density toggles `26×24px`, tabs `27px` tall, sidebar header icons `28×28px`), and the mobile masthead crowds brand text, 5 icons, and avatar onto one `375px` row.
3. **Operations sub-navigation wrapping:** The sticky `/ops/*` control bar wraps into 2 rows at `1440px` and 4 stacked rows at `390px`.
4. **Repetitive service card chrome:** All 25 cards permanently display `• running ↗` plus `Logs` and `Pin` icons even when group headers already summarize healthy status.
5. **Intermediate desktop breakpoint breakage (`1024px–1280px`, observed at `1256px`):** Narrowing the sidebar from `340px` to `312px` causes header icon collisions, wraps the main toolbar onto 2 rows, and forces 3-column card truncation (`Streamy...`, `Vaultwar...`, `PhotoCr...`, `VectorC...`).
6. **Inverted typographic scale & tiny muted labels:** `h1` (`13px`) is smaller than `h2` (`15px`), `h3` section headers drop to `10px`, and muted `#839089` captions drop to `9.5px–11px`.
7. **Toolbar overload, search clutter & tall `Monthly Budget` widget:** Separate `Expand All`/`Collapse All` buttons crowd the toolbar; `Up Next` and `Photo Highlights` stay visible around `"No services match"` empty states; and `Monthly Budget` renders 6 progress bars plus 4 pills by default (~40% of sidebar height).
8. **Polish & state accuracy issues (P2):** Stark white native scrollbars (missing `color-scheme: dark`), internal copy (`"Pluggable progress widget"`), initial `"MISSING"` flash + partial sparkline stub on `/ops/vitals`, unclear `Up to date: 54` vs. `Total checked: 57` discrepancy on `/ops/updates`, blank dark fallback squares on Jellyfin 404 thumbnails, and stale `"— Dashboard"` `document.title` across `/ops/*` routes.

In addition, Phase 12 (`TASK-013`) will introduce copy-paste recipes for multiple new app widgets (Immich, Jellyfin Now Playing, Dispatcharr, RomM, Firefly III, Seafile, custom apps). Placing both a growing personal widget suite and a 25+ item service catalog on one single view creates avoidable contention on both desktop and mobile.

## Decision

1. **Slim Persistent Left Tower Rail (`~248px` at `>=1024px`, compact sticky top bar on `<1024px`):**
   - Preserve Clocktower's horological silhouette with a narrower Left Tower rail holding the brand mark, compact chronometer dial + tabular clock + full-width `18–19px` `h1` greeting, primary navigation (`Home` / `Apps` / `System & Ops` [RBAC-gated]), recessed `⌘K` trigger, and a consolidated Radix **Avatar Account Menu** (`Refresh`, `Profile`, `Sign out`, plus `Privacy Mode` on mobile while keeping a 1-click `Privacy Mode` button in the desktop masthead).
   - Reclaim `+64–100px` of horizontal Courtyard width across `1024px–1440px`.

2. **Hybrid `Home` / `Apps` / `System & Ops` Information Architecture with Smart Auto-Fallback:**
   - **`Home` (`/`):** Renders **Quick Launch** (user's 4–8 pinned favorite services for 0-extra-click access to daily apps) plus a responsive multi-column **Widget Canvas** consolidating Weather, Personal Media, and all enabled pluggable widgets (`sidebar`, `top`, `above-groups`, and `below-groups` placements mapped seamlessly into Home zones with zero breaking changes to `services.yaml` or `/api/v1/widgets`). Includes the `"Customize Widgets"` dialog and progressive disclosure for multi-bar `progress` widgets (e.g., `Monthly Budget` collapses subcategories behind `"Show categories"` by default, preserving privacy blur in both states).
   - **Auto-Fallback Rule:** When a user has zero enabled, visible Home widgets (excluding quietly collapsed `missing`/`unconfigured` widgets), `/` automatically renders the **Apps** catalog directly and hides the empty `Home` nav item so users never land on a blank page. Support an optional per-user `localStorage` landing preference (`auto | home | apps`).
   - **`Apps` (`/apps`):** Distraction-free full service catalog with group filter tabs, inline `/` search, Standard/Compact density toggle, a single contextual `Expand all` / `Collapse all` toggle (keeping both explicit commands in `⌘K`), `service-card` micro-badges, a 2-column grid below `~1320px` (`minmax(300px, 1fr)` / `minmax(290px, 1fr)` compact) expanding to 3 columns at `>=1328px`, suppressed `• running`/`• healthy` status labels on healthy cards (showing badges only for degraded/abnormal states), hover/focus reveal for `Logs`/`Pin`/`↗` on desktop (keeping `data-ct-logs-alert="true"` visible at rest), and a compact `⋮` touch menu (`≥44×44px`) on coarse pointers.
   - **`System & Ops` (`/ops/{vitals,security,backups,updates}`):** Preserves strict `ADR-004` server-side RBAC isolation. Uses a single-row sticky Ops bar with a far-left back anchor, `flex-nowrap overflow-x-auto` tabs (single row on desktop, horizontally scrollable on mobile), and external shortcuts inline at `>=1400px` / grouped into a compact `"Tools ▾"` Radix dropdown below `1400px`.

3. **Lightweight Owned UI Primitives (`frontend/src/components/ui/`) — No Heavyweight Component Libraries:**
   - Continue using Tailwind CSS v4 plus existing headless `@radix-ui/react-dialog` and `@radix-ui/react-dropdown-menu` primitives (do **not** introduce MUI, Ant Design, Chakra, or Mantine, which fight `--ct-*` tokens, `data-ct-*` hooks, `/custom.css` overrides, `themeContract.test.ts`, and add unnecessary dependency/CVE surface).
   - Standardize minimal owned primitives (`Button`, `IconButton`, `Menu`, `SectionHeading`, `Skeleton`) enforcing real `≥44×44px` mobile / `≥36×36px` desktop DOM hit targets, the normalized type ramp (`h1` `18–19px`, `h2` `15–16px`, `h3` `11.5–12px`, `≥11px` minimum caption/badge floor), and token-only dark scrollbars (`color-scheme: dark` + `var(--ct-*)` / `color-mix()` in `index.css` without touching `tokens.css`'s 23 canonical tokens).

4. **State Accuracy & Polish Standards (P2s):**
   - Replace internal `"Pluggable <template> widget"` copy with user-facing descriptions per template.
   - Fix `usePollingQuery` 1-frame `enabled` transition and render a neutral loading skeleton + `"LOADING"` status + full-width baseline sparkline trace on sample 1 inside `TelemetryBar` (eliminating the `"MISSING"` flash on `/ops/vitals`).
   - Clarify `/ops/updates` summary counts with an explicit `Unpinned / skipped` breakdown whenever `upToDateCount + pendingCount < totalChecked` (without inventing undocumented backend schema fields per Invariant #12).
   - Upgrade `MediaPosterCard` (`media-row`) with a loading skeleton and a dark-industrial styled fallback poster for 404/error/`naturalWidth === 0` thumbnails.
   - Sync `document.title` per route across `/`, `/apps`, and `/ops/{vitals,security,backups,updates}`.

## Alternatives Considered

- **Option A — Keep Unified Tower & Courtyard (`ADR-004`) with a mobile widget accordion:** Lower initial refactor scope, but leaves `Home` briefing widgets and 25+ apps contending for space on one screen as Phase 12 widget recipes grow, and relies on breakpoint-specific accordions rather than clean separation of concerns.
- **Option B — Full-width top-bar shell removing the Left Tower rail entirely:** Maximizes horizontal width even further, but departs sharply from Clocktower's horological Tower & Courtyard identity (`context/design-system.md`).
- **Option C — Adopt a full styled component library (MUI / AntD / Chakra / Mantine):** Fast for generic SaaS CRUD tables, but introduces theme/CSS-in-JS conflicts with `--ct-*` tokens, `data-ct-*` hooks, runtime `/custom.css` overrides, and `themeContract.test.ts`, plus heavier supply-chain/Trivy maintenance for minimal ergonomics gain over 5 small owned Radix/Tailwind wrappers.

## Consequences & Contract Updates

- **Positive:** Resolves all P0–P2 audit findings structurally; separates glanceable widgets from the full app catalog while keeping pinned Quick Launch and `⌘K` zero-extra-click; reclaims width at `1024px–1440px`; keeps `services.yaml` and `/api/v1/widgets` 100% backwards compatible; creates shared UI primitives ahead of Phase 11 (`TASK-012`) Ops/Telemetry additions so new controls do not inherit layout or hit-target debt.
- **Trade-offs / Risks:** Evolves the `ADR-004` single-view layout into a 3-destination (`Home` / `Apps` / `System & Ops`) shell with updated Playwright E2E and Vitest selectors; requires waiting for initial widget hydration (or cached last-known `hasHomeWidgets` per user in `localStorage`) to avoid flashing `/apps` before snapping to `/`.
- **Files in `context/` and `README.md` to update during Phase 10 (`TASK-014`):**
  - `context/design-system.md` (slim Left Tower rail, Home/Apps/Ops hooks, owned UI primitives, type ramp, dark scrollbars, fallback posters)
  - `context/product-brief.md` (Hybrid Home/Apps split, auto-fallback rule, avatar menu)
  - `context/integrations/widgets.md` (note `sidebar`/`top`/`above-groups`/`below-groups` map onto Home Widget Canvas; `service-card` stays on `/apps`)
  - `README.md` (updated navigation & feature summary)
