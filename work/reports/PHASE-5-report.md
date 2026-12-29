# Phase 5 Report — Admin Observability UI & Playwright E2E + RBAC + Theme Override Suite

- **Phase:** 5 (`phase/5-admin-ui-and-e2e`)
- **Task Brief:** `work/tasks/TASK-007-admin-ui-and-e2e.md`
- **Date:** 2026-12-29
- **Base Commit:** `cb2eff9` (`HEAD -> phase/5-admin-ui-and-e2e, origin/phase/5-admin-ui-and-e2e, origin/main, origin/HEAD, main` — `Merge pull request #4 from trashdid/phase/4-frontend-core-ui`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Phase 5 implemented admin observability, refactored the Left Tower into a customizable **Personal Widget Rail**, merged **Host Vitals + Admin Operations** into a unified tabular **System & Ops** workspace switched via a Clocktower masthead dropdown (`ADR-004`), enforced server-side telemetry + admin RBAC (`CLOCKTOWER_TELEMETRY_GROUPS`, `canViewTelemetry`, `403` on `/api/v1/telemetry` and `/api/v1/admin/*`), added `93` Vitest unit/isolation tests, and built a real-Chromium Playwright E2E harness exercising the compiled Go binary with embedded SPA assets + `mockserver` across all 4 required operational personas:

- **Backend Telemetry RBAC & OpenAPI Contract (`ADR-004`, `backend/`, `api/openapi.yaml`):**
  - Added `CLOCKTOWER_TELEMETRY_GROUPS` in `backend/internal/config/config.go` (default empty = admins only; optional comma/pipe-delimited groups or `*`), `Identity.CanViewTelemetry` + `ComputeCanViewTelemetry` + `RequireTelemetry()` in `backend/internal/auth/`, `canViewTelemetry` on `GET /api/v1/me` and `403` enforcement on `GET /api/v1/telemetry` in `backend/internal/server/`, and regenerated `openapi.gen.go` + `schema.d.ts`.
  - Recorded `work/decisions/ADR-004-widget-sidebar-and-ops-view.md` and updated `context/{deployment-contract,design-system,product-brief}.md` and `scripts/smoke-phase3.sh`.
- **Admin API Client & Gated Polling Hooks (`frontend/src/api/`, `frontend/src/hooks/`, `frontend/src/utils/`):**
  - `frontend/src/api/types.ts` & `frontend/src/api/client.ts` — Exported all admin OpenAPI schema types, refactored `apiGet` + added `apiPost` over a shared `apiRequest` helper, and implemented `getAdminSecurity`, `getAdminBackups`, `getAdminUpdates`, `triggerAdminUpdatesRefresh` (`POST /api/v1/admin/updates/refresh`), and `getAdminShortcuts`.
  - `frontend/src/hooks/useDashboardData.ts` — Gated `telemetry` polling strictly on `authStatus === 'authenticated' && (me.data?.canViewTelemetry || me.data?.isAdmin)`, gated `adminSecurity`, `adminBackups`, `adminUpdates`, and `adminShortcuts` strictly on `me.data?.isAdmin === true`, and added `triggerUpdatesRefresh` with defense-in-depth `403` guard + `onUnauthorized` propagation.
  - `frontend/src/hooks/useWidgetPreferences.ts`, `frontend/src/utils/adminStatus.ts`, `frontend/src/utils/formatters.ts` — Added per-user `localStorage` widget order/visibility + pinned-services preferences, pure status normalizers (`deriveOverallOpsStatus`, etc.), and `formatDateTime`.
- **Masthead View Switcher Dropdown, Merged System & Ops Hub & Personal Widget Rail (`frontend/src/components/`, `App.tsx`, `index.css`):**
  - Installed `@radix-ui/react-dialog`, `@radix-ui/react-dropdown-menu`, and `@playwright/test@1.52.0` (`frontend/package-lock.json` is `220,235` bytes `<= 1,048,576` B).
  - `frontend/src/components/ViewSwitcher.tsx` & `Hero.tsx` — Added an accessible Radix dropdown (`data-ct-view-switcher`) on the `CLOCKTOWER` masthead rendered strictly for `me.canViewTelemetry || me.isAdmin`, switching the main Courtyard workspace between **Dashboard** and **System & Ops** (with direct tab jumps and aggregate alert dot for admins).
  - `frontend/src/components/OpsWorkspace.tsx`, `AdminSecurityPanel.tsx`, `AdminBackupsPanel.tsx`, `AdminUpdatesPanel.tsx` — Merged Host Vitals (`TelemetryBar` in `workspace` layout) and Admin Operations into one spacious tabular workspace (`data-ct-ops-view`) with horizontal tabs (`Host Vitals`, plus admin-only `Security & IPS`, `Backup & DR`, `Service Updates`), admin summary pills (`data-ct-admin-bar`, `data-ct-admin-pill="security|backups|updates"` with normalized `data-ct-status`), `safeUrl`-filtered external shortcuts (`data-ct-admin-shortcut`), and on-demand **Refresh Now** (`202` / `429` cooldown / error feedback). Styled exclusively with `--ct-*` tokens inside `@layer components` (zero `!important`, zero hardcoded hex/rgb literals).
  - `frontend/src/components/WidgetRail.tsx` & `frontend/src/hooks/useWidgetPreferences.ts` — Refactored the Left Tower sidebar into a modular **Personal Widget Rail** (`data-ct-widget-rail`, `data-ct-widget="weather|media"`) housing Weather and Personal Media Insights (extensible for future app-backed insight widgets) plus an accessible Radix **Customize Sidebar Widgets** dialog (show/hide, reorder, reset defaults).
  - `frontend/src/components/CommandPalette.tsx` & `frontend/src/App.tsx` — Wired view/tab switching and admin shortcuts strictly according to `canViewTelemetry` / `isAdmin`, guaranteeing zero switcher/ops/admin DOM hooks and zero `/api/v1/telemetry` or `/api/v1/admin/*` network calls for standard users.
- **Unit, Component & Non-Admin Isolation Tests (`frontend/src/tests/`):**
  - Updated `AdminUI.test.tsx`, `App.test.tsx`, `apiClient.test.ts`, `CommandPalette.test.tsx`, `usePollingQuery.test.tsx`, `Hero.test.tsx`, and `regressionProbes.test.tsx` (`13` test files / `92` tests), verifying Ops tabs, **Refresh Now** (`202`/`429`/`500`), degraded states, widget customization, telemetry-group-only scoping, and strict non-admin isolation.
- **Playwright E2E Suite (`frontend/playwright.config.ts`, `frontend/e2e/`):**
  - Configured `frontend/playwright.config.ts` (`PLAYWRIGHT_BROWSERS_PATH ??= '/ms-playwright'`) and built `frontend/e2e/harness.ts` + `frontend/e2e/clocktower.spec.ts` covering all 4 required scenarios in real Chromium:
    1. **Admin Persona (`alice`):** Personal Widget Rail (Weather, Personal Media `42.5h`, Customize dialog toggle/reset), unified cards + density toggle + 16-app *ArtCraft* Studio Bay, `Ctrl+K` palette, masthead `ViewSwitcher` dropdown -> merged **System & Ops** tabs (`Host Vitals`, `Security & IPS`, `Backup & DR`, `Service Updates`, external shortcuts), and **Refresh Now** (`202` trigger file + `429` cooldown).
    2. **Standard (`bob`) & Telemetry-Group (`carol` in `ops`) RBAC:** `bob` sees 8 authorized cards, clean widget sidebar, collapsed media, zero switcher/ops/telemetry/admin DOM & zero `/api/v1/telemetry` or `/api/v1/admin/*` browser traffic, and direct `403` on `/api/v1/telemetry` + all 5 `/api/v1/admin/*` endpoints; `carol` sees `Host Vitals` only with zero admin tabs/requests and direct `403` on `/api/v1/admin/security`.
    3. **Degraded State Persona:** Unreachable closed-port Docker proxy & weather API, missing per-user media JSON, stale backup JSON (`stale`), active Fail2Ban bans (`warn`, 3 bans, CrowdSec decisions, GeoIP2 drops), and live overwrite to `security-malformed.json` (`error`) with zero uncaught errors.
    4. **Zero-Rebuild Extensibility & Runtime Custom CSS Override:** Live edit of mounted `services.yaml` + new SVG icon + mounting `fixtures/custom.css` (`--ct-accent-primary` `#7eb39a` -> `#2dd4bf`) + 512 KiB safety cap verification (`530 KiB` file safely reverting to fallback comment & `#7eb39a`).

---

## 2. Major Decisions & Rationale

- **Pinning `@playwright/test@1.52.0` to Match Preinstalled Devcontainer Chromium:**
  - **Rationale:** `.devcontainer/Dockerfile` preinstalls Playwright `1.52.0` (`chromium-1169`) under `/ms-playwright`. Pinning `@playwright/test@1.52.0` and setting `process.env.PLAYWRIGHT_BROWSERS_PATH ??= '/ms-playwright'` lets `npm run test:e2e` run offline against the preinstalled browser without downloading extra binaries.
- **Immediate `backend/internal/webui/dist/` Restore Inside `buildEmbeddedBinaries`:**
  - **Rationale:** Once `go build` embeds `backend/internal/webui/dist/` into the temporary `clocktower` binary, the directory contents are no longer needed on disk. Restoring `backend/internal/webui/dist/` to `.gitkeep`-only in a `finally` block right after `go build` guarantees the repo stays hygiene-clean even if a test fails or is interrupted.
- **Pure Admin Status Helpers in `src/utils/adminStatus.ts`:**
  - **Rationale:** Separating `deriveSecurityPillStatus`, `deriveBackupsPillStatus`, and `deriveUpdatesPillStatus` from `AdminBar.tsx` keeps React Fast Refresh clean (`eslint .` passes with `0 errors, 0 warnings`) while sharing deterministic status normalization across pills and modals.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Sandbox Boundary for `/ms-playwright`:** Because `/ms-playwright` sits outside the workspace sandbox mount, local Playwright E2E runs require `BypassSandbox: true` (or CI execution where `/ms-playwright` is directly mounted).
- **Forward Auth E2E Header Injection:** The Playwright suite exercises `CLOCKTOWER_AUTH_MODE=forward_auth` via `extraHTTPHeaders` to verify both `alice` and `bob` cleanly against the real embedded Go binary; native OIDC PKCE end-to-end login remains covered by `backend/internal/auth` tests and `scripts/smoke-phase3.sh`.
- **Provisional `TBD` Host JSON Shapes (Invariant #12):** Admin Security, Backup, and Updates modals consume the stable normalized OpenAPI 3.1 contract (`api/openapi.yaml`), keeping raw host-exported JSON shapes decoupled behind Phase 3's pluggable Go adapters until real server exports are supplied.

---

## 4. Verification Results & Metrics

All Phase 5 verification gates were executed on `phase/5-admin-ui-and-e2e` (`cb2eff9`):

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Backend Go Race Tests | `cd backend && go test -race ./...` | **PASS (exit 0)** | All 11 testable Go packages passed with zero races |
| Frontend Lint & Format | `cd frontend && npm run lint` | **PASS (exit 0)** | `eslint .` (`0` errors, `0` warnings) + `prettier --check .` clean |
| Frontend Typecheck | `cd frontend && npm run typecheck` | **PASS (exit 0)** | `tsc --noEmit` strict mode (`tsconfig.app.json` + `tsconfig.node.json` incl. `e2e/`): `0` errors |
| Frontend Unit & Isolation Tests | `cd frontend && npm run test` | **PASS (exit 0)** | **13 test files, 92/92 tests passed** (Vitest `3.2.7` + jsdom, incl. `OpsWorkspace`, `WidgetRail`, telemetry-group scoping & non-admin zero-DOM/zero-fetch probes) |
| Playwright E2E Suite | `cd frontend && npm run test:e2e` *(outside sandbox)* | **PASS (exit 0)** | **4/4 Chromium scenarios passed** (`alice` Admin + widgets/Ops `4.8s`, `bob` + `carol` RBAC `4.1s`, Degraded `3.0s`, Zero-Rebuild + Custom CSS `3.2s`) |
| Full Repo Build | `make build` | **PASS (exit 0)** | Vite production bundle + Go `go build ./...` |
| Local CI & Hygiene Suite | `make ci-local` | **PASS (exit 0)** | `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint` all passed |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- Verified via `git check-ignore -v` that `playwright-report/` and `test-results/` (both repo-root and `frontend/`-scoped) match `.gitignore` lines 40–41.
- Cleaned transient `frontend/dist`, `frontend/.vite`, `frontend/coverage`, `frontend/playwright-report`, `frontend/test-results`, `playwright-report`, and `test-results`; `backend/internal/webui/dist/` contains only 0-byte `.gitkeep`.
- `frontend/package-lock.json` is `220,235` bytes (`<= 1,048,576` B), zero hardcoded `fixtures/` paths exist in non-test source (`check-invariants.sh` Check `[6/6]`), and all Linux-targeted text files use LF line endings.

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Confirm `work/tasks/TASK-007-admin-ui-and-e2e.md`, `work/phase-log.md`, and this report accurately capture Phase 5 outcomes.
- [ ] Optionally run `cd frontend && npm run test:e2e` locally to watch all 4 Chromium E2E scenarios execute against the compiled embedded server.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
make ci-local
git add frontend work/tasks/TASK-007-admin-ui-and-e2e.md work/reports/PHASE-5-report.md work/phase-log.md
git commit -m "feat(phase-5): add admin observability UI, Radix modals, and Playwright E2E suite"
git push -u origin phase/5-admin-ui-and-e2e

# When ready to begin Phase 6:
git checkout -b phase/6-packaging-release-hardening
```
