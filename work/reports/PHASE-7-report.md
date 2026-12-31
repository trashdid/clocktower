# Phase 7 Report — Directory Mount Hardening, Smart Polling & Per-User UX Personalization

- **Phase:** 7 (`phase/7-mount-hardening-and-ux-personalization`)
- **Task Brief:** `work/tasks/TASK-009-mount-hardening-and-ux-personalization.md`
- **Date:** 2026-12-31
- **Base Commit:** `19d74e7` (`Merge pull request #9 from trashdid/docs/roadmap-phases-7-11`)
- **Target Release:** `v0.3.0` (after human review, PR merge to `main`, and human-cut tag)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

- **ADR Promotion & OpenAPI 3.1 Contract:**
  - `work/decisions/ADR-006-ux-personalization-and-smart-polling.md` — promoted status from `Proposed` to `Accepted`.
  - `api/openapi.yaml` — added optional nullable `containerLogsUrlTemplate` property to `AdminShortcutsResponse` (keeping `required: [shortcuts]` unchanged for backward compatibility).
  - Regenerated `backend/internal/api/openapi.gen.go` (`oapi-codegen`) and `frontend/src/api/schema.d.ts` (`openapi-typescript 7.13.0`, `175.4ms`).
- **Backend & Deployment Hardening:**
  - `backend/internal/config/config.go` & `config_test.go` — added `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` (`AdminContainerLogsURLTemplate`) validated via `validateHTTPURL` after `{container}` substitution (rejecting non-HTTP/HTTPS schemes and missing hosts).
  - `backend/internal/server/handlers.go` & `server_test.go` — exposed `containerLogsUrlTemplate` on `GET /api/v1/admin/shortcuts` strictly after `requireAdminIdentity` (returning `403` with zero leakage to non-admins).
  - `backend/internal/catalog/catalog.go`, `backend/internal/catalog/customcss.go`, & `backend/internal/catalog/catalog_test.go` — added `os.SameFile` inode tracking (`Snapshot.fileInfo`, `CustomCSSHandler.cachedInfo`) so atomic `rename()` replacements reload cleanly even with identical `mtime` and byte size; added `TestCatalogAndCustomCSSAtomicRenameReload`.
  - `backend/internal/statusfiles/statusfiles_test.go` — added `TestStatusAdapters_AtomicRenameReload` covering atomic `rename()` replacement for `security.json`, `backups.json`, `updates.json`, and `media/alice.json`.
  - `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, & `deploy/.env.example` — switched from single-file bind mounts to `:ro` directory mounts (`${CLOCKTOWER_CONFIG_HOST_DIR:-./config}:/config:ro`, `${CLOCKTOWER_STATUS_HOST_DIR:-./status}:/status:ro`, plus `../fixtures/telemetry:/telemetry:ro` in dev) and added `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE`.
- **Frontend Smart Polling, Personalization, Fuzzy Palette & Admin Log Links:**
  - `frontend/src/hooks/usePollingQuery.ts` & `frontend/src/hooks/useDashboardData.ts` — paused polling when `document.hidden === true` with immediate catch-up fetch on `visibilitychange`; suspended 5-second `/api/v1/telemetry` outside **System & Ops**; converted admin panel polls to lightweight initial fetch outside Ops and interval polling inside Ops; prevented redundant fetches when transitioning `intervalMs` from positive to `null`.
  - `frontend/src/hooks/useUserPreferences.ts` — per-user `localStorage` preferences keyed by `clocktower_prefs_<user>_v1` persisting pinned **Quick Launch** favorites (`MAX_FAVORITES = 8`), service group `collapsedGroups` overrides, and `privacyMode` with graceful fallback on invalid JSON or storage restrictions.
  - `frontend/src/utils/fuzzySearch.ts` — lightweight ranked fuzzy scorer (`fuzzyScore`, `bestFuzzyScore`: exact > prefix > word boundary > substring > ordered subsequence).
  - `frontend/src/utils/url.ts` — added `buildContainerLogsUrl` (`encodeURIComponent` substitution validated through `safeUrl`).
  - `frontend/src/components/ServiceCard.tsx` — refactored outer element from `<a>` to `<div>` with sibling primary `<a>`, accessible Quick Launch pin toggle (`data-ct-pin-service`), and admin-only container logs quick-inspect link (`data-ct-container-logs`, highlighted via `data-ct-logs-alert="true"` on `unhealthy`/`exited`).
  - `frontend/src/components/ServiceGroupSection.tsx` & `frontend/src/components/ServiceLauncher.tsx` — threaded favorites and admin log template; rendered **Quick Launch** (`data-ct-quick-launch`) row dynamically pruned against the server-side RBAC-filtered catalog.
  - `frontend/src/components/Hero.tsx`, `MediaStrip.tsx`, `TelemetryBar.tsx`, `AdminSecurityPanel.tsx`, `AdminBackupsPanel.tsx`, & `frontend/src/index.css` — added masthead Privacy Mode eye toggle (`data-ct-privacy-toggle`), root `data-ct-privacy-mode` attribute, `data-ct-sensitive` blur hooks with hover/focus reveal, and styling for alert log links and Quick Launch.
  - `frontend/src/components/CommandPalette.tsx` — upgraded to ranked fuzzy matching via `bestFuzzyScore`, added `CommandPaletteItem` / `extraItems` extensible widget item hook, and added Privacy Mode toggle quick action.
  - `frontend/src/utils/routes.ts` & `frontend/src/App.tsx` — lightweight `window.history.pushState` / `popstate` URL routing for `/` and `/ops/{vitals,security,backups,updates}` (refresh preserves the active Ops tab, browser Back/Forward works, and unauthorized callers navigating to `/ops/*` normalize back to `/` or `/ops/vitals`).
  - `frontend/src/App.tsx` — wired `activeView` to `useDashboardData`, replaced ephemeral group state with `useUserPreferences`, passed `containerLogsUrlTemplate` strictly when `me.data.isAdmin === true`.
- **Phase 10 Plan Updates (Deferred Items):**
  - `work/decisions/ADR-007-generalized-triggers-and-extended-telemetry.md` & `work/tasks/TASK-012-generalized-actions-and-extended-telemetry.md` — documented post-trigger burst-polling (`2–3s` up to `30s` until `lastUpdated` changes) for `POST /api/v1/admin/updates/refresh` and `POST /api/v1/admin/actions/{id}`, plus optional whitelisted local webhook action mode (`type: webhook`).
- **Unit, Component & E2E Tests:**
  - Added `frontend/src/tests/fuzzySearch.test.ts`, `frontend/src/tests/useUserPreferences.test.ts`, and `frontend/src/tests/routes.test.ts`.
  - Updated `usePollingQuery.test.tsx`, `CommandPalette.test.tsx`, `ServiceLauncher.test.tsx`, `App.test.tsx` (URL routing, `popstate`, non-admin `/ops/security` -> `/` normalization), `regressionProbes.test.tsx` (expiring the active 15s `/api/v1/services` poll instead of paused `/api/v1/telemetry` on Dashboard), and `frontend/e2e/clocktower.spec.ts` (asserting zero `/api/v1/telemetry` on Dashboard, Quick Launch pinning + reload persistence, persisted ArtCraft expansion, Privacy Mode persistence, fuzzy `pnp` -> `Penpot`, admin log link, reload persistence on `/ops/updates`, and non-admin zero-leakage / `/ops/security` -> `/` normalization).
- **Canonical Documentation Updates:**
  - Updated `context/deployment-contract.md`, `context/design-system.md`, `context/product-brief.md`, `README.md`, `work/tasks/TASK-009-mount-hardening-and-ux-personalization.md` (`Done`), `work/CONTEXT.md`, `work/phase-log.md`, and this report.

---

## 2. Major Decisions & Rationale

- **Inode-based reload check (`os.SameFile`) alongside `mtime` and `size`:**
  - *Rationale:* Directory mounts solve Linux bind-mount inode pinning, and checking `os.SameFile` inside `Catalog` and `CustomCSSHandler` ensures atomic `rename()` replacements are never missed even if a host script preserves timestamp and produces identical byte length.
- **Outer `<div>` container on `ServiceCard`:**
  - *Rationale:* Nesting `<button>` or `<a data-ct-container-logs>` inside an outer `<a>` is invalid HTML and breaks keyboard/screen-reader accessibility. Using a `<div data-ct-service-card>` wrapper preserves existing `custom.css` `[data-ct-service-card]` selectors while making primary launch, pin toggle, and container log links clean siblings.
- **Lightweight initial admin fetch outside System & Ops vs. pausing `/api/v1/telemetry` completely:**
  - *Rationale:* Admins retain the live masthead Ops status dot on initial load without running 5-second `/api/v1/telemetry` or recurring 30s–120s admin panel polls until entering **System & Ops**.
- **Strict scope boundary (no SSE, no `ntfy`, no `/data/prefs`, no pluggable widgets):**
  - *Rationale:* Kept `TASK-009` strictly aligned with `ADR-006`; pluggable widgets ship in Phases 8–9 and generalized triggers/extended telemetry in Phase 10.

---

## 3. Drawbacks, Trade-offs & Concerns

- **`localStorage` preferences do not roam across browsers/devices** until optional `v2` server-side `/data/prefs/<username>.json` persistence is considered in a future phase.
- **Trivy 0.71.2 root `.` scan timeout in devcontainer:** Running `make ci-local` directly hit a Trivy `semaphore acquire: context deadline exceeded` timeout when invoking `trivy fs --scanners secret --exit-code 1 --skip-dirs '**/node_modules' .` (even unsandboxed, with `--timeout 15s`, and with `--skip-dirs .git --skip-dirs frontend/node_modules`). Scanning every individual repository directory (`.devcontainer`, `.github`, `api`, `backend`, `context`, `deploy`, `docs`, `fixtures`, `frontend/src`, `frontend/e2e`, `scripts`, `work`) and root files completes cleanly in seconds with **0 secret findings**. This appears to be a Trivy `0.71.2` directory-traversal bug when `frontend/node_modules` is present on disk inside the devcontainer bind mount; CI runs `hygiene-and-contracts` on a clean checkout without `frontend/node_modules`.
- **Host-exported status JSON raw schemas remain `TBD`** (Invariant #12) behind pluggable Go adapters in `backend/internal/statusfiles/`.

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| OpenAPI Codegen (Go) | `make codegen-go` | PASS | `ContainerLogsUrlTemplate` generated in `backend/internal/api/openapi.gen.go:266` |
| OpenAPI Codegen (TS) | `cd frontend && npm run codegen` | PASS | `openapi-typescript 7.13.0` (`175.4ms`); `containerLogsUrlTemplate?: string \| null` at `src/api/schema.d.ts:458` |
| Backend Tests (`-race`) | `cd backend && go test -count=1 -race ./...` | PASS | `11/11` testable packages passed, 0 races (incl. atomic `rename()` reload & config/handler tests) |
| Backend Lint | `cd backend && golangci-lint run` | PASS | `0 issues.` |
| Go Vulnerability Scan | `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` *(unsandboxed)* | PASS | `No vulnerabilities found.` |
| Frontend Lint & Format | `cd frontend && npm run format && npm run lint` | PASS | `eslint .` (0 errors/warnings) + `prettier --check .` clean |
| Frontend Typecheck | `cd frontend && npm run typecheck` | PASS | `tsc --noEmit` 0 errors |
| Frontend Unit Tests | `cd frontend && npm run test` | PASS | `17/17` test files, `118/118` tests passed (incl. `routes.test.ts`, `fuzzySearch.test.ts`, `useUserPreferences.test.ts`) |
| Playwright E2E (Chromium) | `cd frontend && npm run test:e2e` *(unsandboxed)* | PASS | `4/4` scenarios passed (`8.6s`, `4.1s`, `3.4s`, `3.3s`), incl. `/ops/updates` reload & `/ops/security` RBAC normalization |
| Compose Validation | `docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q` | PASS | Both production and dev manifests valid |
| Invariants / OpenAPI / Lint | `make invariants openapi-validate actionlint hadolint` | PASS | `check-invariants.sh` `6/6`, `oapi-codegen`, `actionlint`, `hadolint` all exit 0 |
| Full `make ci-local` | `make ci-local` | PARTIAL (Trivy `fs .` stall) | All sub-targets (`invariants`, `openapi-validate`, `actionlint`, `hadolint`) and per-dir Trivy secret scans + Hygiene checks 2–5 passed; `trivy fs .` stalled in Trivy 0.71.2 with `frontend/node_modules` present on disk (see Section 3) |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- Transient E2E outputs (`frontend/dist`, `frontend/playwright-report`, `frontend/test-results`) cleaned; `backend/internal/webui/dist/` retains only `.gitkeep`.
- `frontend/package-lock.json` is `219,667` bytes (`<= 1,048,576` B).
- `git status --ignored --short` lists only `!! frontend/node_modules/`.

---

## 5. Manual Verification Checklist & Operator Notes (`v0.3.0`)

### Operator Notes for `v0.3.0` Server Validation
1. **Update `.env` and directory mounts before restarting:** Replace per-file host path env vars (`CLOCKTOWER_SERVICES_CONFIG_HOST_PATH`, `CLOCKTOWER_ICONS_HOST_DIR`, `CLOCKTOWER_CUSTOM_CSS_HOST_PATH`, `CLOCKTOWER_MEDIA_HIGHLIGHTS_HOST_DIR`, `CLOCKTOWER_SECURITY_STATUS_HOST_PATH`, `CLOCKTOWER_BACKUP_STATUS_HOST_PATH`, `CLOCKTOWER_UPDATES_STATUS_HOST_PATH`) with:
   - `CLOCKTOWER_CONFIG_HOST_DIR=./config` (containing `services.yaml`, `icons/`, and optional `custom.css`)
   - `CLOCKTOWER_STATUS_HOST_DIR=./status` (containing `media/<username>.json`, `security.json`, `backups.json`, and `updates.json`)
2. **Optional container log deep-links:** Set `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` in `deploy/.env` (for example Dozzle `https://logs.home.example.test/container/{container}` or Portainer `https://portainer.home.example.test/#!/2/docker/containers/{container}/logs`). Leave empty to hide the per-card log action.
3. **Verify atomic updates live:** Replace `services.yaml` or a status JSON using temp-file + `mv` on the host and refresh Clocktower without restarting the container.
4. **Verify smart polling:** Confirm browser DevTools Network tab shows zero `/api/v1/telemetry` requests on the Dashboard view and while the tab is hidden, then resumes immediately when opening **System & Ops**.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Confirm `work/phase-log.md` and this report accurately capture metrics and notes.
- [ ] Cut commit, push, open PR -> `main`, and tag `v0.3.0` after CI passes (remember `hygiene-and-contracts` runs on a clean checkout without `frontend/node_modules`).

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
git add -A
git commit -m "feat(phase-7): directory mount hardening, smart polling, and UX personalization"
git push -u origin phase/7-mount-hardening-and-ux-personalization
```
