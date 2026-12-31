# TASK-014: Slim Left Tower Rail, Home/Apps Split, Shared UI Primitives & UI/UX Cleanup (Phase 10)

- **Status:** Planned
- **Owner:** Human / AI Agent
- **Related ADRs:** ADR-004, ADR-005, ADR-006, ADR-008
- **Branch & Release Target:** `phase/10-home-apps-shell-and-ui-ux-cleanup` (off `main` after `v0.4.0`; PR -> `main`; human tags **`v0.5.0`** before Phase 11 `TASK-012`)

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `work/decisions/ADR-008-slim-tower-rail-home-apps-split-and-ui-primitives.md`
- `work/decisions/ADR-004-widget-sidebar-and-ops-view.md`
- `context/invariants.md`
- `context/design-system.md`
- `context/product-brief.md`
- `frontend/src/styles/tokens.css`
- `frontend/src/index.css`
- `frontend/src/App.tsx`
- `frontend/src/utils/routes.ts`
- `frontend/src/components/{Hero,ViewSwitcher,WidgetRail,OpsWorkspace,ServiceLauncher,ServiceCard,ServiceGroupSection,StatusBadge,WeatherWidget,MediaStrip,TelemetryBar,AdminUpdatesPanel,CommandPalette}.tsx`
- `frontend/src/components/widgets/{WidgetCard,WidgetRegion,WidgetTemplates}.tsx`
- `frontend/src/hooks/{usePollingQuery,useUserPreferences,useWidgetPreferences}.ts`
- `frontend/src/tests/themeContract.test.ts`

## Scope

- **In scope (branch `phase/10-home-apps-shell-and-ui-ux-cleanup`, organized into 3 testable sub-phases):**

  ### Sub-phase 10A (P0 — Shell, Slim Tower Rail, Home/Apps Split, UI Primitives & Ops Nav)
  - Promote `work/decisions/ADR-008-slim-tower-rail-home-apps-split-and-ui-primitives.md` from `Proposed` to `Accepted`.
  - Add lightweight owned UI primitives under `frontend/src/components/ui/` (`Button`, `IconButton`, `Menu`, `SectionHeading`, `Skeleton`) built strictly on Tailwind v4 + existing `@radix-ui/react-dialog` / `@radix-ui/react-dropdown-menu`, enforcing real `≥44×44px` mobile / `≥36×36px` desktop DOM hit targets with zero hex/rgb/`!important` in `index.css` (passing `themeContract.test.ts`).
  - Refactor `Hero.tsx` and `.ct-tower` into the slim Left Tower rail (`~248px` at `>=1024px`, compact sticky top bar on `<1024px`), consolidating `Refresh`, `Profile`, and `Sign out` (plus mobile `Privacy Mode`) into a Radix **Avatar Account Menu**, keeping 1-click `Privacy Mode` in the desktop masthead, and exposing primary navigation (`Home` / `Apps` / `System & Ops` [RBAC-gated]).
  - Update `frontend/src/utils/routes.ts` and `frontend/src/App.tsx` for `/`, `/apps`, and `/ops/{vitals,security,backups,updates}`.
  - Implement `HomeWorkspace` (`/`): **Quick Launch** (pinned favorite services) + responsive multi-column **Widget Canvas** mapping Weather, Personal Media, and existing pluggable `sidebar`/`top`/`above-groups`/`below-groups` placements with zero breaking changes to `services.yaml` or `/api/v1/widgets`, plus `"Customize Widgets"` modal.
  - Implement the **Auto-Fallback Rule**: when a user has zero enabled, visible Home widgets (excluding quietly collapsed `missing`/`unconfigured` widgets), `/` renders the **Apps** catalog directly and hides the empty `Home` nav item (caching last-known `hasHomeWidgets` per user or using a clean skeleton to prevent cold-load flash), plus optional per-user `localStorage` landing preference (`auto | home | apps`).
  - Refactor `OpsWorkspace.tsx` sticky bar to remain single-row at `1440px` and `1256px` (far-left back anchor, `flex-nowrap overflow-x-auto` tabs on mobile, external shortcuts inline at `>=1400px` and grouped into a `"Tools ▾"` Radix dropdown below `1400px`).

  ### Sub-phase 10B (P1 — Service Card Density, Breakpoints, Type Ramp & Collapsible Progress Widgets)
  - Update `ServiceCard.tsx` and `index.css`: suppress `• running` / `• healthy` status badges on healthy cards (keeping badges visible for degraded/abnormal states only), reveal `Logs`/`Pin`/`↗` on hover/focus on desktop (keeping `data-ct-logs-alert="true"` visible at rest), and use a compact `⋮` touch menu (`≥44×44px`) on coarse pointers.
  - Tune `.ct-grid-standard` (`minmax(300px, 1fr)`) and `.ct-grid-compact` (`minmax(290px, 1fr)`) so intermediate desktop (`1024px–1320px`, incl. `1256px`) renders 2 wide columns with zero card title truncation and `>=1328px` renders 3 columns; keep the Apps toolbar single-row at `>=1024px` (`lg:flex-row`) with a single contextual `Expand all` / `Collapse all` toggle (both explicit commands retained in `CommandPalette`).
  - Normalize the typographic ramp across all components (`h1` `18–19px` full-width below dial/clock, `h2` `15–16px`, `h3` `11.5–12px`, `≥11px` minimum caption/badge floor).
  - Update `ProgressTemplate` in `WidgetTemplates.tsx` to display only the primary bar (`Overall`) plus summary metrics (`Spent` / `Remaining`) by default when `progress.length > 1`, with a `"Show categories"` / `"Hide categories"` toggle preserving privacy blur (`SensitiveValue`, omitted `aria-valuenow`) in both states.

  ### Sub-phase 10C (P2 — Dark Scrollbars, Copy, Telemetry Loading, Updates Breakdown, Poster Fallback & Route Titles)
  - Add `color-scheme: dark` on `:root` inside `index.css` `@layer base` plus token-only dark scrollbar styling (`var(--ct-*)` / `color-mix()`) across the main viewport, tower rail, `media-row`, `CommandPalette`, and Ops tabs (leaving `tokens.css`'s 23 canonical tokens untouched).
  - Replace internal `"Pluggable <template> widget"` copy in `App.tsx` with user-facing descriptions per template.
  - Fix `usePollingQuery.ts` 1-frame `enabled` transition (`isLoading || (enabled && data === null && error === null)`) and update `TelemetryBar.tsx` to show a neutral `"LOADING"` badge/skeleton (eliminating the `"MISSING"` flash) plus a full-width baseline sparkline trace on sample 1.
  - Clarify `AdminUpdatesPanel.tsx` summary bar with explicit `Unpinned / skipped` count whenever `upToDateCount + pendingCount < totalChecked` (strictly derived client-side — zero fabricated backend schema fields per Invariant #12).
  - Upgrade `MediaPosterCard` in `WidgetTemplates.tsx` with a loading skeleton and a dark-industrial styled fallback poster on 404/error/`naturalWidth === 0`.
  - Add `formatDocumentTitle()` in `routes.ts` and sync `document.title` per route across `/`, `/apps`, and `/ops/{vitals,security,backups,updates}` from `App.tsx`.

- **Out of scope:**
  - Backend Go / OpenAPI schema changes (`services.yaml` and `/api/v1/widgets` remain 100% compatible).
  - Heavyweight styled component libraries (MUI, Ant Design, Chakra, Mantine).
  - Generalized admin trigger actions & extended S.M.A.R.T./iGPU telemetry (`TASK-012`, Phase 11).
  - `docs/recipes/` presets, companion exporters, and final `v0.6.0` container release hardening audit (`TASK-013`, Phase 12).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Documentation & Contract Updates

- [ ] Update `work/decisions/ADR-008-slim-tower-rail-home-apps-split-and-ui-primitives.md` status to `Accepted`.
- [ ] Update `context/design-system.md` (slim Left Tower rail, Home/Apps/Ops hooks, owned UI primitives, type ramp, dark scrollbars, fallback posters).
- [ ] Update `context/product-brief.md` (Hybrid Home/Apps split, auto-fallback rule, avatar menu).
- [ ] Update `context/integrations/widgets.md` (document Home Widget Canvas mapping for `sidebar`/`top`/`above-groups`/`below-groups`).
- [ ] Update `README.md`, `work/CONTEXT.md`, `work/phase-log.md`, and write `work/reports/PHASE-10-report.md`.

## Definition of Done

- [ ] Slim Left Tower rail (`~248px` desktop, compact sticky top bar `<1024px`) with consolidated Avatar Account Menu and primary `Home` / `Apps` / `Ops` nav renders with `0px` horizontal overflow across `1440×900`, `1256×900`, and `390×844`.
- [ ] Users with enabled widgets land on `/` (`Home`: Quick Launch + responsive Widget Canvas); users with zero enabled/visible widgets auto-fallback directly to `/apps` with empty `Home` nav hidden.
- [ ] All visible interactive controls measure `≥44×44px` on mobile (`390×844`) and `≥36×36px` on desktop (`1256×900`, `1440×900`).
- [ ] Ops bar stays single-row at `1440px` and `1256px` (`"Tools ▾"` dropdown below `1400px`) and horizontally scrolls (`flex-nowrap overflow-x-auto`) on `390×844`.
- [ ] Healthy service cards omit `• running`/`• healthy` labels; desktop reveals `Logs`/`Pin`/`↗` on hover/focus (keeping alert log links visible); touch devices use a `⋮` menu; `1256px` renders 2 wide columns with zero title truncation.
- [ ] Type ramp (`h1` `18–19px`, `h2` `15–16px`, `h3` `11.5–12px`, floor `≥11px`), collapsible `ProgressTemplate`, dark scrollbars, user-facing widget descriptions, neutral `/ops/vitals` loading state + baseline sparkline, `/ops/updates` count breakdown, `media-row` fallback posters, and per-route `document.title` all pass verification.
- [ ] `themeContract.test.ts` passes with zero hex/rgb/`!important` violations in `index.css` and all 23 canonical tokens preserved in `tokens.css`.
- [ ] Updated Vitest unit tests (`Hero`, `App`, `ServiceLauncher`, `Widgets`, `TelemetryAndWeather`, `AdminUI`, `routes`) and Playwright E2E scenarios (`1440×900`, `1256×900`, `390×844`, RBAC isolation for `bob`/`carol`/`alice`, zero-widget auto-fallback) pass alongside `make ci-local`.

## Verification Check (Quality Gate)

- **Check type:** Automated Frontend Unit, Build, Playwright E2E & Hygiene Gate
- **How to verify:** Run `cd frontend && npm run lint && npm run typecheck && npm run test && npm run build && npm run test:e2e` (verifying `1440×900`, `1256×900`, `390×844`, and all `/ops/*` routes) and `make ci-local`.
