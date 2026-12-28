# Clocktower — Cross-Phase Log & Hygiene Dashboard

> **Purpose:** Central tracking dashboard across Phases 0–6 for phase status, verification metrics, `.gitignore` / `.dockerignore` hygiene monitoring, and lessons fed forward between phases.
> **Policy:** Git commits, tags, and pushes are strictly human-only. Each phase ends with automated verification, a written `work/reports/PHASE-N-report.md`, and an update to this log before pausing for manual commit.

## Cross-Phase Summary

| Phase | Branch | Task Brief | Status | Hygiene Status | Key Metrics | Report Link |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Phase 0** | `main` | `work/tasks/TASK-002-repo-hygiene-and-task-queue.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `verify-env.sh` exit 0; `check-repo-hygiene.sh` 5/5 PASS; `README.md` 845B CRLF -> 835B LF | `work/reports/PHASE-0-report.md` |
| **Phase 1** | `phase/1-contracts-fixtures-ci` | `work/tasks/TASK-003-contracts-openapi-fixtures-ci.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `make ci-local` PASS (`check-repo-hygiene.sh` 5/5, `check-invariants.sh` 6/6, `oapi-codegen` 13 ops, `actionlint`); 8 contracts; 25 services / 28 SVGs / 14 JSONs | `work/reports/PHASE-1-report.md` |
| **Phase 2** | `phase/2-backend-core-rbac` | `work/tasks/TASK-004-backend-core-rbac.md` | Planned | — | — | — |
| **Phase 3** | `phase/3-backend-integrations` | `work/tasks/TASK-005-backend-integrations.md` | Planned | — | — | — |
| **Phase 4** | `phase/4-frontend-core-ui` | `work/tasks/TASK-006-frontend-core-ui.md` | Planned | — | — | — |
| **Phase 5** | `phase/5-admin-ui-and-e2e` | `work/tasks/TASK-007-admin-ui-and-e2e.md` | Planned | — | — | — |
| **Phase 6** | `phase/6-packaging-release-hardening` | `work/tasks/TASK-008-packaging-release-hardening.md` | Planned | — | — | — |

---

## Phase 0 — Repository Foundation, Hygiene, Templates & Task Queue (`main`)

- **Status:** Done (awaiting human verification, commit, and push to `origin/main`)
- **Base Commit:** `0912807` (`HEAD -> main, origin/main, origin/HEAD` — `Initial commit`)
- **Deliverables:**
  - `.gitignore` and `.dockerignore` layered exclusion contracts
  - `scripts/check-repo-hygiene.sh` (`0755`, LF) continuous secret/forbidden-path/size/CRLF/ignored-path monitor
  - `README.md` LF line-ending normalization (`845` bytes CRLF -> `835` bytes LF, zero `CRLF will be replaced by LF` warnings)
  - `work/reports/PHASE-REPORT-template.md`, `work/reports/PHASE-0-report.md`, `work/phase-log.md`, and scoped task queue `TASK-002` through `TASK-008`
  - Updated `work/CONTEXT.md` and `AGENTS.md` (68 lines)
- **Verification Metrics:**
  - `bash .devcontainer/verify-env.sh` *(outside sandbox)*: **PASS (exit 0)** — Go `go1.26.11 linux/amd64`, `golangci-lint` `2.15.0`, `govulncheck` `Go: go1.26.11`, `oapi-codegen` `v2`, Node `v22.24.0`, `npm`/`npx` `10.9.9`, `trivy` `0.71.2`, `hadolint` `2.12.0`, `actionlint` `v1.7.12`, `jq` `1.6`, `rg` `13.0.0`, `make` `4.3`, `docker` `29.10.2`, `gh` `2.108.0`, Playwright Chromium present in `/ms-playwright`.
  - `bash scripts/check-repo-hygiene.sh`: **PASS (exit 0)** — `[1/5]` Trivy secret scan 0 findings; `[2/5]` 0 forbidden tracked/unignored paths; `[3/5]` 0 regular files > 1,048,576 bytes; `[4/5]` 0 CRLF findings across `.gitattributes` `eol=lf` basenames; `[5/5]` `git status --ignored --short` 0 ignored paths present.
  - `git diff README.md` & `git log -n 1 --oneline`: zero CRLF warnings; `HEAD` unchanged at `0912807`.
- **Hygiene Notes & Lessons Fed Forward to Phase 1:**
  - Pre-existing tracked extensionless `LICENSE` (`0912807`) uses CRLF (`i/lf w/crlf attr/text=auto`) and is intentionally untouched; `.gitattributes` `eol=lf` basename matching prevents false positives while enforcing LF on all scripts, configs, docs, and source files.
  - Keep `deploy/` unignored as a directory in `.gitignore` so `!deploy/.env.example` works cleanly when `deploy/` is added in Phase 6.
  - Keep `backend/internal/webui/dist/*` ignored with `!backend/internal/webui/dist/.gitkeep` so `//go:embed all:dist` compiles cleanly before Vite outputs exist.
  - `.dockerignore` uses `**/` recursive exclusions so nested `.env*`, `coverage.*`, `*.log`, `*.md`, `node_modules/`, and test reports never enter Docker build context.
  - `/ms-playwright` is outside the sandbox mount; Playwright/toolchain checks requiring `/ms-playwright` must run outside `.sandbox` (or in CI).
  - Phase 1–6 specifications standardize on YAML (`services.yaml`), `TBD` host-exported JSON input schemas behind pluggable Go adapters, and single optional `:ro` `custom.css` (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, 512 KiB cap) overriding the built-in **Clocktower Default** theme (`data-ct-theme="default"`).

---

## Phase 1 — Integration Contracts, OpenAPI 3.1, CSS Contract, Fixtures & CI (`phase/1-contracts-fixtures-ci`)

- **Status:** Done (awaiting human verification, commit, and push on `phase/1-contracts-fixtures-ci`)
- **Base Commit:** `f0007f1` (`HEAD -> phase/1-contracts-fixtures-ci, origin/phase/1-contracts-fixtures-ci, origin/main, origin/HEAD, main` — `feature: implement phase 0 and the initial scaffolding`)
- **Deliverables:**
  - 8 integration contracts in `context/integrations/{authentik,backup-dr,docker-socket-proxy,host-telemetry-weather,media-highlights,security-ips,service-catalog,service-updates}.md` and updated `context/integrations/CONTEXT.md` (standardized `services.yaml`, `TBD` raw host-exported JSON input schemas behind pluggable adapters)
  - Updated `context/design-system.md`, `context/deployment-contract.md`, and `context/product-brief.md` with the **Clocktower Default** theme (`--ct-*`, `data-ct-*`, `data-ct-theme="default"`) and single optional `:ro` `custom.css` override (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, `524,288` B / 512 KiB cap, `200 OK` comment fallback)
  - Canonical OpenAPI 3.1 specification `api/openapi.yaml` (`908` lines, `22,598` bytes, 13 operations, `security: []` on `/healthz`, `/icons/{filename}`, `/custom.css`, explicit `ErrorResponse`, `401` on `/api/v1/*`, `403` on `/api/v1/admin/*`)
  - Sanitized `fixtures/`: `services.yaml` (`229` lines, 25 services across 3 groups), 28 SVG icons in `fixtures/icons/`, `fixtures/custom.css` (`99` lines, `2,873` bytes), 14 JSON fixtures (`13` valid + `1` intentionally malformed `security-malformed.json`, with `media/bob.json` intentionally omitted), and updated `fixtures/CONTEXT.md`
  - `Makefile` (`75` lines), `scripts/check-invariants.sh` (`550` lines, `0755`, 6 checks), `.github/workflows/ci.yml` (`193` lines, Trivy `v0.71.2`, conditional `backend`/`frontend`/`docker` + `hygiene-and-contracts`), and `work/reports/PHASE-1-report.md`
- **Verification Metrics:**
  - `make ci-local`: **PASS (exit 0)**
  - `bash scripts/check-repo-hygiene.sh`: **PASS (exit 0)** — `[1/5]` Trivy 0 secrets, `[2/5]` 0 forbidden paths, `[3/5]` 0 files > 1,048,576 B, `[4/5]` 0 CRLF findings, `[5/5]` 0 ignored paths present.
  - `bash scripts/check-invariants.sh`: **PASS (exit 0)** — `[1/6]` 0 `docker.sock`/`host` refs; `[2/6]` per-operation OpenAPI security (`security: []`, `401`, `403`) verified; `[3/6]` 8/8 integration contracts + `TBD` markers registered; `[4/6]` Clocktower Default theme + `custom.css` tokens/hooks documented; `[5/6]` 28/28 safe-filename SVG icons exist, `fixtures/custom.css` `2,873` B (`<= 524,288`), `security-malformed.json` intentionally fails `jq empty` & `13/13` valid JSONs pass; `[6/6]` skipped cleanly (`backend/` & `frontend/` not yet created).
  - `oapi-codegen -generate types,chi-server,spec -package api api/openapi.yaml >/dev/null`: **PASS (exit 0)**.
  - `actionlint`: **PASS (exit 0)**.
- **Hygiene Notes & Lessons Fed Forward to Phase 2:**
  - Phase 2 Go module creation (`backend/go.mod`) will automatically activate `Makefile` targets (`codegen-go`, `test-go`, `build`), `.github/workflows/ci.yml` `backend` job (`golangci-lint`, `go test -race -cover`, `govulncheck`), and `scripts/check-invariants.sh` check `[6/6]` (rejecting hardcoded `fixtures/` default paths in `backend/`).
  - Keep `backend/internal/webui/dist/.gitkeep` intact for `//go:embed all:dist`, and generate Go chi server/types directly from `api/openapi.yaml` via `make codegen-go`.
  - Enforce `GET /custom.css` `524,288`-byte (`512 KiB`) cap and `200 OK` empty-comment fallback when `CLOCKTOWER_CUSTOM_CSS_PATH` is unset, and ensure Forward-Auth middleware fails closed (`401` on `/api/v1/*`, `403` on `/api/v1/admin/*`, `security: []` on `/healthz`, `/icons/*`, `/custom.css`).
  - Keep `api/` excluded or intentionally handled in `.dockerignore` if runtime does not embed raw `api/openapi.yaml`, and continue passing `make ci-local` before each phase closure.
