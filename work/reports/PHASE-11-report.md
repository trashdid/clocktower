# Phase 11 Report — Generalized Admin Trigger Actions & Extended Host Telemetry

- **Phase:** 11 (`phase/11-generalized-actions-and-extended-telemetry`)
- **Task Brief:** `work/tasks/TASK-012-generalized-actions-and-extended-telemetry.md`
- **Date:** 2027-01-02
- **Base Commit:** `9c78bd6`
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

- **Reconciliation & ADR Promotion:**
  - Reconciled `TASK-012` with `v0.5.1` (`backend/internal/prefs/store.go`, `CLOCKTOWER_PREFS_DIR`, optional `/data:rw` mount) without duplicating or altering the prefs store; documented deviations directly in `TASK-012`.
  - Promoted `work/decisions/ADR-007-generalized-triggers-and-extended-telemetry.md` from `Proposed` to `Accepted` and recorded that optional `type: webhook` mode was evaluated and deferred in favor of strictly file-based triggers + burst-polling.
- **OpenAPI 3.1 Contract & Codegen:**
  - Extended `api/openapi.yaml` with `GET /api/v1/admin/actions`, `POST /api/v1/admin/actions/{id}` (`202`/`400`/`401`/`403`/`404`/`429`/`500`), `AdminAction`, `AdminActionsResponse`, `AdminActionTriggerResponse`, `SmartDiskHealth`, `SmartDisk`, `GpuTelemetry`, and optional nullable `smartDisks` / `gpu` fields on `TelemetryResponse`.
  - Preserved `POST /api/v1/admin/updates/refresh` for full backwards compatibility.
  - Regenerated Go (`backend/internal/api/openapi.gen.go`) and TypeScript (`frontend/src/api/schema.d.ts`) bindings via `make codegen-go && make codegen-ts`.
- **Backend Implementation:**
  - `backend/internal/config/config.go` & `config_test.go`: Added `CLOCKTOWER_TRIGGERS_DIR` (default `/triggers`), `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH` (default `/status/telemetry-extra.json`), and `CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER` (default `10m`).
  - `backend/internal/catalog/{actions,actions_test,catalog}.go`: Added top-level `actions:` validation (`id`, `label`, optional `description`, single-segment `trigger_file` matching `^[a-zA-Z0-9._-]+$`, `cooldown` defaulting to `60s`, `confirm`, strictly `admin_only: true`).
  - `backend/internal/adapters/adapters.go`: Added dependency-free `AdminActionsAdapter` interface and stub.
  - `backend/internal/statusfiles/{actions,actions_test,updates}.go`: Implemented hardened generalized trigger writer reusing the `prefs` store pattern (`filepath.EvalSymlinks`, `filepath.Rel` containment, `os.Lstat` symlink/non-regular target rejection, `0600` temp file + `fsync` + `rename`, per-action mutex cooldown debounce). Hardened `UpdatesAdapter.TriggerRefresh` with `0600` chmod and symlink-target rejection.
  - `backend/internal/telemetry/{extra,extra_test,telemetry}.go`: Implemented optional `telemetry-extra.json` merge alongside both direct `/proc`/sysfs/`statvfs` reads and `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback mode (plus inline fields in fallback JSON). Gracefully omits `smartDisks`/`gpu` when absent, stale, oversized, or malformed without degrading core Host Vitals.
  - `backend/internal/server/{server,handlers,actions_test}.go` & `backend/cmd/clocktower/main.go`: Wired `GetAdminActions` (never exposes `triggerFile`) and `PostAdminActionTrigger` with strict fail-closed `401`/`403`/`404`/`429`/`202`/`500` handling.
- **Fixtures & Deploy Configs:**
  - Created sanitized `fixtures/telemetry/host-metrics-extra.json`.
  - Added `verify-backups` (`confirm: true`, `30s`) and `rescan-media` (`confirm: false`, `15s`) to `fixtures/services.yaml`.
  - Updated `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, and `deploy/.env.example`.
- **Frontend UI & Tests:**
  - `frontend/src/api/{types,client}.ts`: Added `AdminAction*`, `SmartDisk*`, `GpuTelemetry` types and `getAdminActions` / `triggerAdminAction`.
  - `frontend/src/hooks/useDashboardData.ts`: Added admin-gated `adminActions` query and bounded post-trigger burst-polling (`2.5s` interval, `30s` max, stopping immediately when `lastUpdated` advances).
  - `frontend/src/components/AdminActionsPanel.tsx`: Built with owned `SectionHeading`/`Button` primitives and Radix Dialog confirmation when `confirm: true`; supports `"Checking…"` burst-poll state and inline feedback banners.
  - `frontend/src/components/AdminUpdatesPanel.tsx`: Added `isBurstPolling` prop (spins only for updates refreshes).
  - `frontend/src/components/OpsWorkspace.tsx`, `CommandPalette.tsx`, `App.tsx`: Wired admin actions with zero DOM/network leakage for non-admins; kept the 4-tab Ops tablist and `.ct-scroll-strip` untouched.
  - `frontend/src/components/TelemetryBar.tsx`: Added optional **Drive S.M.A.R.T.** (`data-ct-telemetry-smart`) and **iGPU / QSV** (`data-ct-telemetry-gpu`) panels with `data-ct-sensitive` blur hooks and zero color literals / `!important` in `index.css`.
  - Added `frontend/src/tests/Phase11ActionsAndTelemetry.test.tsx` and updated `frontend/e2e/{harness,clocktower.spec}.ts`.
- **Canonical Docs & Invariants:**
  - Created `context/integrations/admin-actions.md`, registered in `context/integrations/CONTEXT.md` and `scripts/check-invariants.sh` (`10` integration contracts).
  - Updated `context/integrations/{service-updates,host-telemetry-weather}.md`, `context/{deployment-contract,design-system,product-brief}.md`, `fixtures/CONTEXT.md`, and `README.md`.

---

## 2. Major Decisions & Rationale

- **Defer optional `type: webhook` action mode:** File-based triggers plus bounded post-trigger burst-polling eliminate the up-to-120s UI delay without introducing outbound HTTP/SSRF or credential surface into the hardened container.
- **Primitive parameters on `adapters.AdminActionsAdapter`:** Avoids an `adapters -> catalog` import cycle while keeping trigger writing defensively re-validated inside `statusfiles`.
- **Inline `smartDisks` typed as `type: ["array", "null"]`:** Cleanly generates `*[]api.SmartDisk` in `oapi-codegen` and `SmartDisk[] | null` in `openapi-typescript`.
- **No modifications to `frontend/src/index.css`:** Reused existing tokenized `.ct-admin-*`, `.ct-vernier-*`, and `--ct-*` classes so `themeContract.test.ts` (`8/8`) and `/custom.css` cascade stay 100% intact.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Raw `telemetry-extra.json` exporter schema remains `TBD` (Invariant #12):** Provisional shape is behind `telemetry/extra.go`; host exporter scripts and systemd `.path`/`.service` recipe templates ship in Phase 12 (`TASK-013`).
- **`oapi-codegen` enum rename:** Adding `AdminActionTriggerResponseStatusAccepted` caused `oapi-codegen` to qualify the existing updates enum constant from `api.Accepted` to `api.UpdateRefreshResponseStatusAccepted`; updated all 4 Go call sites cleanly.
- **Static fixture timestamp in dev Compose:** `deploy/docker-compose.dev.yml` sets `CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER: 87600h` so the static `host-metrics-extra.json` fixture stays visible during local offsite preview.

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Invariants & OpenAPI | `make invariants openapi-validate actionlint hadolint` | PASS | `6/6` invariants (`10` contracts, `28` icons, `20` valid JSON fixtures, `0` hardcoded `fixtures/`) |
| Go Tests (`-race`) | `cd backend && go test -count=1 -race ./...` | PASS | All `14` packages passed, zero races |
| Go Lint | `cd backend && golangci-lint run` | PASS | `0 issues.` |
| Go Vuln Scan | `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` | PASS | `No vulnerabilities found.` |
| Frontend Lint & Format | `cd frontend && npm run lint` | PASS | ESLint `0` errors/warnings; Prettier clean |
| Frontend Typecheck | `cd frontend && npm run typecheck` | PASS | `tsc --noEmit` strict mode `0` errors |
| Frontend Unit Tests | `cd frontend && npm run test` | PASS | `19/19` files, `156/156` tests (incl. `themeContract.test.ts` `8/8`) |
| Frontend Build | `cd frontend && npm run build` | PASS | `534.51 kB` JS / `66.61 kB` CSS |
| Compose Validation | `docker compose -f deploy/docker-compose*.yml config -q` | PASS | Both production and dev Compose files valid |
| Docker Build | `docker build -t clocktower:ci .` | PASS | Built in `21.9s` |
| Trivy Image Scan | `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:ci` | PASS | `0` Debian (`12.15`) vulns, `0` Go binary vulns |
| Container Playwright E2E | `cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:ci npm run test:e2e` | PASS | `7/7` Chromium scenarios passed (`1.4m`) |
| Artifact Cleanup | `ls -la backend/internal/webui/dist` | PASS | `.gitkeep` only; `dist/`, `test-results/`, `playwright-report/` removed |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- `scripts/check-repo-hygiene.sh` checks 2–5 clean; as noted in Phases 7–10, full `trivy fs .` can time out inside the devcontainer bind mount when `frontend/node_modules` is present (clean CI checkouts omit `node_modules` during `hygiene-and-contracts`).

---

## 5. Manual Verification Checklist & Git Handoff

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Confirm `work/phase-log.md`, `work/CONTEXT.md`, and this report match repository state.
- [ ] Next phase: **Phase 12 (`TASK-013`)** — widget recipes, host exporters, systemd units, hardening audit, and release Walk Test before cutting the **`v0.6.0`** tag.

### Suggested Git Commands (Human Execution Only)

```bash
git checkout -b phase/11-generalized-actions-and-extended-telemetry
git status --short
git add -A
git commit -m "feat(ops,telemetry): add generalized admin trigger actions and S.M.A.R.T./GPU telemetry"
git push -u origin phase/11-generalized-actions-and-extended-telemetry
```
