# Phase 10 Report — Slim Left Tower Rail, Home/Apps Split, Shared UI Primitives & UI/UX Cleanup

- **Phase:** 10 (`phase/10-home-apps-shell-and-ui-ux-cleanup`)
- **Task Brief:** `work/tasks/TASK-014-home-apps-shell-and-ui-ux-cleanup.md`
- **Date:** 2026-12-31
- **Base Commit:** `87bf256` (`Merge pull request #13 from trashdid/docs/roadmap-phase-10-ui-redesign`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Executed `TASK-014` sequentially across Sub-phases 10A (P0 shell, rail, Home/Apps split, owned UI primitives, single-row Ops bar), 10B (P1 card density, touch `⋮` menu, breakpoints, type ramp, collapsible `ProgressTemplate`), and 10C (P2 dark scrollbars, copy, telemetry loading/baseline, updates breakdown, fallback posters, route titles) with zero backend Go or OpenAPI breaking changes:

- **Sub-phase 10A (P0 — Shell, Primitives, Routing & Ops Bar):**
  - Promoted `work/decisions/ADR-008-slim-tower-rail-home-apps-split-and-ui-primitives.md` to `Accepted`.
  - Added owned UI primitives under `frontend/src/components/ui/`: `Button.tsx`, `IconButton.tsx`, `Menu.tsx`, `SectionHeading.tsx`, `Skeleton.tsx`, and `index.ts` (Tailwind CSS v4 + existing Radix primitives, enforcing `≥44×44px` mobile / `≥36×36px` desktop hit targets).
  - Updated `frontend/src/utils/routes.ts` (`home` `/`, `apps` `/apps`, `ops` `/ops/{vitals,security,backups,updates}`, `LandingPreference`, `formatDocumentTitle`), `frontend/src/hooks/useUserPreferences.ts` (`landingPreference`, `lastKnownHasHomeWidgets`), `frontend/src/hooks/useDashboardData.ts`, and `frontend/src/hooks/usePollingQuery.ts` (fixed 1-frame `enabled: false -> true` `isLoading` gap).
  - Refactored `frontend/src/components/Hero.tsx` and `.ct-tower` (`--ct-tower-width: 248px` in `tokens.css`) into the slim Left Tower rail (`>=1024px`) and compact sticky mobile top bar (`<1024px`), with consolidated Radix **Avatar Account Menu** (`Refresh`, `Privacy Mode`, `Customize Widgets`, `Default Landing`, `Profile`, `Sign out`), desktop 1-click Privacy toggle, and RBAC-gated primary nav (`Home` / `Apps` / `System & Ops`).
  - Added `frontend/src/components/HomeWorkspace.tsx` (pinned **Quick Launch** + responsive multi-column **Widget Canvas** consolidating Weather, Personal Media, and all standalone pluggable widget placements) and extracted `frontend/src/components/WidgetCustomizeModal.tsx`. Implemented **zero-widget auto-fallback** in `App.tsx` rendering Apps directly on `/` with empty `Home` nav hidden.
  - Refactored `frontend/src/components/OpsWorkspace.tsx` into a single-row sticky bar (`<=64px` at `1256px` and `1440px`, far-left back anchor, scrollable tabs on `390×844`, inline shortcuts at `>=1400px` and `"Tools ▾"` Radix dropdown below `1400px`).
  - Updated `frontend/src/components/CommandPalette.tsx` (`Switch to Home` / `Switch to Apps`, navigating to `/apps` on expand/collapse all) and `frontend/src/components/ViewSwitcher.tsx` (route type re-exports).
- **Sub-phase 10B (P1 — Density, Breakpoints, Type Ramp & Collapsible Progress):**
  - Updated `frontend/src/components/ServiceCard.tsx`: suppressed `• running`/`• healthy` badges on healthy cards (abnormal statuses remain visible), revealed desktop `Logs`/`Pin`/`↗` on hover/focus (keeping `data-ct-logs-alert="true"` visible at rest), and added a `44×44px` touch `⋮` menu on mobile/coarse pointers.
  - Tuned `.ct-grid-standard` (`minmax(300px, 1fr)`) and `.ct-grid-compact` (`minmax(290px, 1fr)`) in `frontend/src/index.css` so `640px–1327px` (incl. `1256×900`) renders 2 wide columns with zero title truncation and `>=1328px` (incl. `1440×900`) renders 3+ columns.
  - Updated `frontend/src/components/ServiceLauncher.tsx` with `data-ct-apps-view`, single-row `>=1024px` toolbar, contextual `Expand all` / `Collapse all` toggle, and `showQuickLaunch` prop.
  - Normalized typographic ramp across all components (`h1` `18.5px`, `h2` `15.5px`, `h3` `11.5px`, `≥11px` floor) and fixed hit-target floors (`Button` `min-w-11 lg:min-w-9`, `.ct-density-btn` `44×44px` / `36×36px`, weather controls, `Stats`/`Wrapped`, `Release` links, widget links).
  - Updated `ProgressTemplate` in `frontend/src/components/widgets/WidgetTemplates.tsx` to collapse multi-bar progress widgets behind `"Show categories"` / `"Hide categories"` while preserving sensitive blur and omitted `aria-valuenow`.
- **Sub-phase 10C (P2 — Scrollbars, Copy, Telemetry Loading, Updates Breakdown, Poster Fallback & Titles):**
  - Added `color-scheme: dark` and token-only dark scrollbars in `frontend/src/index.css` `@layer base` (zero hex/rgb/`!important`; all 23 canonical tokens in `tokens.css` untouched).
  - Replaced internal `"Pluggable <template> widget"` copy with user-facing descriptions in `frontend/src/App.tsx`.
  - Updated `frontend/src/components/TelemetryBar.tsx` with neutral `LOADING` state (eliminating the `MISSING` flash) and full-width single-sample baseline sparkline trace.
  - Added strictly client-side `Unpinned / skipped` count derivation in `frontend/src/components/AdminUpdatesPanel.tsx` when `totalChecked > upToDateCount + pendingCount`.
  - Upgraded `MediaPosterCard` in `frontend/src/components/widgets/WidgetTemplates.tsx` with loading skeleton, `naturalWidth === 0` detection, and dark-industrial fallback poster (`[data-ct-media-fallback]`).
  - Synced `document.title` per route across `/`, `/apps`, and `/ops/{vitals,security,backups,updates}`.
- **Tests & Documentation:**
  - Updated Vitest unit tests (`routes`, `useUserPreferences`, `usePollingQuery`, `Hero`, `ServiceLauncher`, `Widgets`, `TelemetryAndWeather`, `AdminUI`, `App`, `CommandPalette`) — `18/18` files, `143/143` tests passing.
  - Updated Playwright E2E Scenarios 1–6 and added Scenario 7 (`1440×900`, `1256×900`, `390×844` overflow, hit-target audit, 2/3-col grid, `0` title truncation, single-row Ops bar height, `Tools ▾`, zero-widget auto-fallback, and P2 checks) — `7/7` passing.
  - Updated `context/design-system.md`, `context/product-brief.md`, `context/integrations/widgets.md`, `README.md`, `work/CONTEXT.md`, `work/tasks/TASK-014-home-apps-shell-and-ui-ux-cleanup.md` (`Done`), and `work/phase-log.md`.

---

## 2. Major Decisions & Rationale

- **Owned UI primitives (`frontend/src/components/ui/`) over heavyweight libraries:** Reused Tailwind CSS v4 + existing `@radix-ui/react-dialog` / `@radix-ui/react-dropdown-menu` instead of MUI/AntD/Chakra/Mantine to preserve `--ct-*` tokens, `data-ct-*` hooks, runtime `/custom.css` overrides, and minimal supply-chain surface.
- **Zero-migration Home Widget Canvas mapping:** Consolidated `sidebar`, `top`, `above-groups`, and `below-groups` widget placements onto the Home Widget Canvas strictly in the frontend so existing `services.yaml` configs and `/api/v1/widgets` responses remain 100% backwards compatible.
- **Mobile `.ct-courtyard-bar` static positioning:** Scoped sticky positioning on `.ct-courtyard-bar` to `>=1024px` so mobile control bars never overlap beneath the sticky `.ct-tower` top rail.
- **Global `Button` `min-w-11 lg:min-w-9` floor:** Ensures icon-only responsive buttons (such as `Expand all` on `<640px`) reliably meet the `44×44px` mobile / `36×36px` desktop touch target floor caught by Playwright's automated hit-target audit.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Bundled JS size (`515.61 kB` raw / `152.18 kB` gzip):** Slightly above Vite's `500 kB` chunk-size advisory due to Radix primitives and expanded UI shell (still single fast local self-hosted chunk with `fontsource` woff2 assets). Code splitting can be considered later if needed.
- **Mobile `h1` greeting visually `sr-only`:** Keeps the sticky mobile top bar compact (`homeTopY < 260px` at `390×844`) while preserving a single accessible `<h1>` landmark on all viewports; desktop renders the full `18.5px` greeting lockup below the chronometer dial.
- **Bind-mount `trivy fs .` timeout:** Same devcontainer limitation noted in Phases 7–9 when `frontend/node_modules` is present. Per-directory Trivy secret scans across every tracked directory and `README.md` passed with `0` findings; CI runs cleanly without `node_modules`.

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Frontend Lint & Format | `cd frontend && npm run lint` | PASS | ESLint `0` errors / `0` warnings; Prettier clean |
| Frontend Typecheck | `cd frontend && npm run typecheck` | PASS | `tsc --noEmit` `0` errors |
| Frontend Unit Tests | `cd frontend && npm run test` | PASS | `18/18` files, `143/143` tests (incl. `themeContract.test.ts` `8/8`) |
| Theme Contract (post-CSS fix) | `cd frontend && npm test -- src/tests/themeContract.test.ts` | PASS | `8/8` tests (23 tokens intact, 0 hex/rgb/`!important` in `index.css`) |
| Frontend Production Build | `cd frontend && npm run build` | PASS | CSS `65.81 kB` (`14.33 kB` gz), JS `515.61 kB` (`152.18 kB` gz); `/custom.css` strictly after bundled CSS |
| Playwright E2E Suite | `cd frontend && npm run test:e2e` *(unsandboxed)* | PASS | `7/7` scenarios (`10.7s`, `4.9s`, `4.0s`, `4.4s`, `7.1s`, `3.6s`, `9.0s`); `1440×900`, `1256×900`, `390×844` overflow, hit targets, 2/3-col grid, 0 truncation, Ops bar `<=64px`, `Tools ▾`, auto-fallback, P2 checks |
| Go Tests | `make test-go` | PASS | `12/12` testable Go packages pass |
| Full Build & Cleanup | `make build` + artifact cleanup | PASS | `backend/internal/webui/dist/` retains only `.gitkeep` |
| Invariants & Static Checks | `make invariants openapi-validate actionlint hadolint` | PASS | `6/6` invariants (`9/9` contracts, `28` icons, `19` valid JSON fixtures, `0` hardcoded `fixtures/`), `oapi-codegen`, `actionlint`, `hadolint` clean |
| Repo Hygiene | Per-dir `trivy fs -q --scanners secret` + checks 2–5 | PASS* | `0` secrets, `0` forbidden paths, `0` files `>1 MiB`, `0` unexpected CRLF |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- Transient `frontend/dist/`, `frontend/test-results/`, and `frontend/playwright-report/` were removed after verification; `backend/internal/webui/dist/` contains only `.gitkeep`.
- No new npm dependencies or lockfile changes were introduced.

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Visually preview `/`, `/apps`, and `/ops/{vitals,security,backups,updates}` at `1440×900`, `1256×900`, and `390×844` if desired.
- [ ] Confirm `work/phase-log.md` and this report accurately capture Phase 10 metrics.
- [ ] Open PR `phase/10-home-apps-shell-and-ui-ux-cleanup` -> `main`, merge, and cut **`v0.5.0`** tag before starting Phase 11 (`TASK-012`).

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
git add -A
git commit -m "feat(ui): slim left tower rail, Home/Apps split, shared UI primitives & P0-P2 cleanup (Phase 10)"
git push -u origin phase/10-home-apps-shell-and-ui-ux-cleanup
```
