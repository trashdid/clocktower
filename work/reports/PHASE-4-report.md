# Phase 4 Report — Frontend Core UI, Clocktower Default Theme & OpenAPI Client

- **Phase:** 4 (`phase/4-frontend-core-ui`)
- **Task Brief:** `work/tasks/TASK-006-frontend-core-ui.md`
- **Date:** 2026-12-29
- **Base Commit:** `255c4d8` (`HEAD -> phase/4-frontend-core-ui, origin/phase/4-frontend-core-ui, origin/main, origin/HEAD, main` — `Merge pull request #3 from trashdid/phase/3-backend-integrations`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Phase 4 initialized `frontend/` (`47` non-ignored files, `6,166` lines under `frontend/src/`), wired OpenAPI TypeScript codegen and Vite dev proxying, implemented the tokenized **Clocktower Default** theme with runtime `/custom.css` override cascade, built the core user dashboard and provider-agnostic `ADR-003` authentication session handler, and verified everything with 76 Vitest + Testing Library tests, Gate 2 Challenger regression probes, Go backend tests, and local CI hygiene/invariant checks:

- **Milestone 1 — Toolchain, Dev Proxy & Theme Foundation (`frontend/`):**
  - `frontend/package.json` & `frontend/package-lock.json` — React `19.3.1`, React DOM `19.3.1`, `lucide-react` `0.511.0`, self-hosted `@fontsource-variable/instrument-sans` & `@fontsource/ibm-plex-mono`, Vite `7.3.8`, TypeScript `5.9.3`, Tailwind CSS v4 (`tailwindcss` & `@tailwindcss/vite` `4.3.5`), ESLint `9.39.5` + `typescript-eslint` + `eslint-plugin-react-hooks` + `eslint-plugin-react-refresh` + `eslint-config-prettier`, Prettier `3.10.3`, Vitest `3.2.7` + `jsdom` + `@testing-library/{react,jest-dom,user-event}`, and `openapi-typescript` `7.13.0`.
  - `frontend/tsconfig.json`, `tsconfig.app.json`, `tsconfig.node.json` — Strict TypeScript (`strict`, `noUncheckedIndexedAccess`, `noUnusedLocals`, `noUnusedParameters`, `noFallthroughCasesInSwitch`, `isolatedModules`, `jsx: "react-jsx"`).
  - `frontend/vite.config.ts` & `vitest.config.ts` — Dev proxy rules for `/api`, `/auth`, `/icons`, `/custom.css`, and `/healthz` (`CLOCKTOWER_DEV_BACKEND_URL` defaulting to `http://127.0.0.1:3000`), `build.outDir: 'dist'`, and exported `ensureCustomCssLast` / `customCssLastPlugin()` (`enforce: 'post'`) guaranteeing `<link rel="stylesheet" href="/custom.css" />` appears strictly after all Vite-bundled stylesheet links inside `<head>`.
  - `frontend/eslint.config.js`, `.prettierrc`, `.prettierignore`, `frontend/index.html` (`<html lang="en" data-ct-theme="default">`), `src/vite-env.d.ts`, `src/tests/setup.ts`.
  - `frontend/src/styles/tokens.css` & `frontend/src/index.css` — All 23 canonical `--ct-*` CSS custom properties + derived `color-mix()`/layout helpers on `:root` per `context/design-system.md` (**The Horological Tower & Courtyard**: Anodized Basalt Graphite surfaces, Mineral Sage `#7EB39A` / Burnished Brass `#C9A86A` / Barometric Slate `#7FA6BF` triad, self-hosted `Instrument Sans Variable` & `IBM Plex Mono`, tabular numerals, `prefers-reduced-motion`), and low-specificity `@layer base` / `@layer components` `[data-ct-*]` styles compatible with `fixtures/custom.css` ("Midnight Teal").
- **Milestone 2 — OpenAPI Codegen, Typed API Client, Auth & Polling (`frontend/src/{api,auth,hooks,utils}/`):**
  - `frontend/src/api/schema.d.ts` (`794` lines, `24,364` bytes) — Generated deterministically from `api/openapi.yaml` via `make codegen-ts`.
  - `frontend/src/api/types.ts` & `client.ts` — `ApiError`, `apiGet` (`credentials: 'same-origin'`, `ErrorResponse` JSON parsing, `onUnauthorized` hook), and typed `getMe`, `getServices`, `getTelemetry`, `getWeather`, `getMediaHighlights`.
  - `frontend/src/auth/authSession.ts` — Provider-agnostic `401` resolution (`ADR-003`) using concurrent-deduplicated `HEAD /auth/login` (`redirect: 'manual'`), `10_000` ms `sessionStorage` redirect loop guard cleared on `200 /api/v1/me` (`clearAuthLoopGuard`), and `?return_to=` preservation across `oidc_redirecting`, `oidc_loop_blocked`, `oidc_unavailable` (`503`), and `forward_auth_expired` (`404`/proxy fallback).
  - `frontend/src/hooks/usePollingQuery.ts` & `useDashboardData.ts` — `AbortController` cleanup, `activeControllerRef`-scoped `inFlightRef` overlap prevention, stale-while-revalidate refresh error handling, and dependent polling (`services` `15s`, `telemetry` `5s`, `weather` `300s`, `mediaHighlights` `60s`) strictly gated on `authStatus === 'authenticated'` with immediate halt on `401` and `unauthorizedHandledRef` single-fire protection.
  - `frontend/src/utils/url.ts` & `formatters.ts` — `safeUrl` allowing only `http:`, `https:`, or single-slash `/` paths (blocking `//`, `/\`, control characters, `javascript:`, `data:`, `vbscript:`), plus byte, throughput, uptime, temperature band (`cool -> ok`, `warm -> warn`, `hot -> error`), greeting, and clock/date formatters.
- **Milestone 3 — Core User Dashboard UI (`frontend/src/components/`, `App.tsx`, `main.tsx`):**
  - `ClocktowerDial.tsx` & `Hero.tsx` (`data-ct-hero`) — Tower Masthead (`CLOCKTOWER` + geometric emblem + avatar with `onError` -> `me.initials` + `data-ct-status="ok"` dot + compact Refresh/Profile/Sign out controls) and Horological Timepiece Lockup (76×76px bespoke SVG chronometer dial with 60 perimeter ticks & Burnished Brass second hand + monumental tabular `<time>` readout, date, greeting, and dynamic `document.title`).
  - `useTelemetryHistory.ts`, `TelemetryBar.tsx`, & `WeatherWidget.tsx` (`data-ct-telemetry-bar`, `data-ct-weather-widget`) — Hairline atmospheric weather strip inside the Tower Crown + Host Vitals Instrument Bay with in-memory 30-sample rolling CPU/MEM SVG oscilloscopes, thermal `data-ct-temp-band` badge, vernier storage bars (`/` and `/mnt/storage` with 25/50/75% ticks), network `↓`/`↑` flux & uptime footer, collapsible mobile vitals drawer, and reserved empty Phase 5 Admin Ops Plinth slot (`ct-tower-ops-slot`).
  - `MediaStrip.tsx` (`data-ct-media-strip`) — Compact hairline-separated Personal Media instrument block inside the Left Tower (Burnished Brass kicker rule, last/top watched title, 4-column tabular micro-grid, `Stats`/`Wrapped` links, and zero-void quiet `hidden` collapse when `sourceState: "missing"`).
  - `ServiceLauncher.tsx`, `ServiceGroupSection.tsx`, `ServiceCard.tsx`, `ServiceIconFallback.tsx`, `StatusBadge.tsx` (`data-ct-service-groups`, `data-ct-group`, `data-ct-service-card`, `data-ct-status`) — Pure searchable Courtyard application launcher with sticky Workspace Control Bar (`All` showing total service count + per-group zero-padded tabs with 2px Mineral Sage underline, inline `/` instant filter, persisted global Standard / Compact card density toggle, Expand/Collapse All), unified card geometry across all expanded groups, collapsible Studio Bay Preview Shelf (miniature icon tray + `+N` overflow + `Open Studio`) for large/collapsed suites like the 16-app *ArtCraft Creative Suite*, Swiss 4-corner monogram SVG fallback, and `503` Retry banner.
  - `CommandPalette.tsx` (`data-ct-command-palette`), `AuthExpiredView.tsx`, `App.tsx` (`data-ct-shell`), `main.tsx` — Frosted obsidian `Cmd/Ctrl+K` Command Palette (`>` prompt, `ESC` cap, sectioned `SERVICES` / `QUICK ACTIONS`, active `↵` indicator, `scrollIntoView`, focus save/restore), Horological Lockplate `AuthExpiredView`, two-zone Tower & Courtyard shell with dimension-matched skeletons, strict `authStatus === 'authenticated' && me.data` dashboard gate, and zero admin DOM hooks or `/api/v1/admin/*` calls.
- **Milestones 4 & 5 — Tests, Gate 2 Hardening & Phase Documentation:**
  - `frontend/src/tests/` (`12` test files, `79` tests + `setup.ts`): `themeContract.test.ts` (8), `apiClient.test.ts` (24), `authSession.test.ts` (10), `usePollingQuery.test.tsx` (6), `useTelemetryHistory.test.ts` (3), `Hero.test.tsx` (5), `TelemetryAndWeather.test.tsx` (6), `MediaStrip.test.tsx` (4), `ServiceLauncher.test.tsx` (5), `CommandPalette.test.tsx` (3), `App.test.tsx` (3), and Gate 2 `regressionProbes.test.tsx` (2).
  - Updated `work/tasks/TASK-006-frontend-core-ui.md` (`ADR-003` Hero auth alignment, `Status: Done`), wrote `work/reports/PHASE-4-report.md`, and updated `work/phase-log.md`.

---

## 2. Major Decisions & Rationale

- **Tailwind CSS v4 (`@tailwindcss/vite`) with `@layer` Base/Components + Unlayered `/custom.css`:**
  - **Rationale:** Tailwind v4 removes `tailwind.config.*` and `postcss.config.*` boilerplate while placing `@layer base` / `@layer components` `[data-ct-*]` rules below unlayered CSS in cascade priority. Combined with Vite's `customCssLastPlugin()` post-transform moving `<link rel="stylesheet" href="/custom.css" />` strictly to the end of `<head>`, runtime operator overrides (`fixtures/custom.css`) win cleanly with zero container rebuild.
- **Provider-Agnostic `401` Capability Probe (`HEAD /auth/login`) Without Changing `api/openapi.yaml`:**
  - **Rationale:** `MeResponse` does not expose an auth mode field on `401`, and `api/openapi.yaml` stays frozen in Phase 4. Probing `HEAD /auth/login` with `redirect: 'manual'` cleanly distinguishes OIDC (`3xx`/`opaqueredirect` -> `/auth/login?return_to=...`, `503` -> IdP unavailable) from Forward Auth (`404`/proxy fallback -> `AuthExpiredView`), while a `10s` `sessionStorage` loop guard cleared on `200 /api/v1/me` prevents infinite IdP redirect loops.
- **Stale-While-Revalidate Polling & `activeControllerRef`-Scoped `inFlightRef` Cleanup:**
  - **Rationale:** Transient background poll failures preserve already-loaded telemetry/services (`isStale: true`, `refreshError`) instead of blanking the dashboard, while scoping `inFlightRef.current = false` to `activeControllerRef.current === controller` in `usePollingQuery` prevents an aborted earlier request's cleanup from clearing in-flight deduplication for a newly started request.
- **Strict `authStatus === 'authenticated' && me.data` Gate in `App.tsx`:**
  - **Rationale:** Because `me.data` remains cached across a mid-session `401`, Gate 2 testing showed that clicking Retry while `/api/v1/me` returned `500` could briefly fall through to stale dashboard UI. Gating all dashboard rendering strictly on `authStatus === 'authenticated' && me.data` and surfacing `me.error ?? me.refreshError` guarantees deterministic error/retry recovery.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Deferred Admin UI & Playwright E2E (`TASK-007`, Phase 5):** Phase 4 intentionally omits admin summary pills (`data-ct-admin-bar`, `data-ct-admin-pill`), admin detail modals (`data-ct-admin-modal`), `/api/v1/admin/*` API calls, and Playwright E2E tests; these will be layered onto the existing `Hero` / `TelemetryBar` / `ServiceLauncher` shell in Phase 5.
- **Embedded `backend/internal/webui/dist/` Remains Stubbed Until Phase 5/6:** `vite build` outputs only to `frontend/dist/` (`gitignored`), and transient `frontend/dist/`, `.vite/`, and `coverage/` folders were cleaned before final hygiene checks so `backend/internal/webui/dist/` retains only `.gitkeep`. Copying `frontend/dist/` into `backend/internal/webui/dist/` for full-stack Go embedding and Docker packaging occurs in Phase 5/6 (`TASK-007` / `TASK-008`).
- **Offline / Proxy Behavior of `HEAD /auth/login`:** If a reverse proxy intercepts `HEAD /auth/login` directly with `401`/`403` rather than letting Clocktower redirect, `authSession.ts` treats it as `forward_auth_expired` and surfaces a "Reload Page" prompt, which safely triggers top-level proxy re-authentication.
- **Provisional `TBD` Host-JSON Adapters (Invariant #12):** Frontend Media Highlights consumes normalized `api/openapi.yaml` schemas (`sourceState`, nullable counts, optional URLs) while underlying host-exported JSON formats remain decoupled behind Phase 3's pluggable backend adapters.

---

## 4. Verification Results & Metrics

All Phase 4 verification gates were executed on `phase/4-frontend-core-ui` (`255c4d8`):

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| OpenAPI TS Codegen | `make codegen-ts` | **PASS (exit 0)** | `openapi-typescript 7.13.0` -> `frontend/src/api/schema.d.ts` (`794` lines, `24,364` B) |
| Deterministic Install | `cd frontend && npm ci --offline` | **PASS (exit 0)** | `317` packages installed from `package-lock.json` (`190,667` B <= 1 MiB) |
| Frontend Lint & Format | `cd frontend && npm run lint` | **PASS (exit 0)** | `eslint .` (0 errors/warnings) + `prettier --check .` (all matched files formatted) |
| Frontend Typecheck | `cd frontend && npm run typecheck` | **PASS (exit 0)** | `tsc --noEmit` strict mode: `0` errors across all source & test files |
| Frontend Unit/Component Tests | `cd frontend && npm run test` | **PASS (exit 0)** | **12 test files, 79/79 tests passed** (Vitest `3.2.7` + jsdom) |
| Frontend Production Build | `cd frontend && npm run build` | **PASS (exit 0)** | `dist/index.html` `0.47 kB` (gzip `0.29 kB`); CSS `45.72 kB` (gzip `11.43 kB`); JS `295.69 kB` (gzip `87.15 kB`); bundled `Instrument Sans Variable` + `IBM Plex Mono` WOFF2 assets |
| Backend Go Tests | `make test-go` | **PASS (exit 0)** | All 11 testable Go packages passed (`80.0%`–`100.0%` statement coverage) |
| Full Repo Build | `make build` | **PASS (exit 0)** | Frontend Vite build + Go `go build ./...` succeeded |
| Local CI Suite | `make ci-local` | **PASS (exit 0)** | `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint` all passed |

### Frontend Test Breakdown (`cd frontend && npm run test`)

| Test File | Passed / Total | Duration |
| :--- | :---: | :---: |
| `src/tests/themeContract.test.ts` | `8 / 8` | `10ms` |
| `src/tests/apiClient.test.ts` | `24 / 24` | `19ms` |
| `src/tests/authSession.test.ts` | `10 / 10` | `17ms` |
| `src/tests/usePollingQuery.test.tsx` | `6 / 6` | `62ms` |
| `src/tests/Hero.test.tsx` | `5 / 5` | `196ms` |
| `src/tests/TelemetryAndWeather.test.tsx` | `6 / 6` | `217ms` |
| `src/tests/MediaStrip.test.tsx` | `4 / 4` | `81ms` |
| `src/tests/ServiceLauncher.test.tsx` | `5 / 5` | `282ms` |
| `src/tests/CommandPalette.test.tsx` | `3 / 3` | `271ms` |
| `src/tests/App.test.tsx` | `3 / 3` | `312ms` |
| `src/tests/regressionProbes.test.tsx` | `2 / 2` | `173ms` |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- Transient `frontend/dist/`, `frontend/.vite/`, and `frontend/coverage/` were removed after build verification (`rm -rf frontend/dist frontend/.vite frontend/coverage`); `backend/internal/webui/dist/` retains only `.gitkeep` (0 bytes).
- `git status --ignored --short` shows only `!! frontend/node_modules/` (properly ignored via `.gitignore` and excluded in `.dockerignore`).
- `frontend/package-lock.json` (`190,667` bytes) and `frontend/src/api/schema.d.ts` (`24,364` bytes) are both well under the `1,048,576`-byte cap, use strict LF line endings, and contain zero hardcoded `fixtures/` paths in non-test source (`check-invariants.sh` Check `[6/6]`).

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff work/`).
- [ ] Optionally launch local dev smoke verification (`backend` + `mockserver` + `cd frontend && npm run dev`) to inspect Clocktower Default vs. `fixtures/custom.css` ("Midnight Teal"), OIDC/Forward Auth flows, and *ArtCraft Creative Suite* collapse/search/`Cmd+K` ergonomics in a browser.
- [ ] Confirm `work/phase-log.md`, `work/tasks/TASK-006-frontend-core-ui.md`, and this report accurately capture Phase 4 outcomes.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
make ci-local
git add frontend work/tasks/TASK-006-frontend-core-ui.md work/reports/PHASE-4-report.md work/phase-log.md
git commit -m "feat(phase-4): initialize frontend, Clocktower Default theme, OpenAPI client, and core user UI"
git push -u origin phase/4-frontend-core-ui

# When ready to begin Phase 5:
git checkout -b phase/5-admin-ui-and-e2e
```
