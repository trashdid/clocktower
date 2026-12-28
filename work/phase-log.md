# Clocktower — Cross-Phase Log & Hygiene Dashboard

> **Purpose:** Central tracking dashboard across Phases 0–6 for phase status, verification metrics, `.gitignore` / `.dockerignore` hygiene monitoring, and lessons fed forward between phases.
> **Policy:** Git commits, tags, and pushes are strictly human-only. Each phase ends with automated verification, a written `work/reports/PHASE-N-report.md`, and an update to this log before pausing for manual commit.

## Cross-Phase Summary

| Phase | Branch | Task Brief | Status | Hygiene Status | Key Metrics | Report Link |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Phase 0** | `main` | `work/tasks/TASK-002-repo-hygiene-and-task-queue.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `verify-env.sh` exit 0; `check-repo-hygiene.sh` 5/5 PASS; `README.md` 845B CRLF -> 835B LF | `work/reports/PHASE-0-report.md` |
| **Phase 1** | `phase/1-contracts-fixtures-ci` | `work/tasks/TASK-003-contracts-openapi-fixtures-ci.md` | Planned | — | — | — |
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
  - Phase 1–6 specifications standardize on YAML (`services.yaml`), `TBD` host-exported JSON input schemas behind pluggable Go adapters, and single optional `:ro` `custom.css` (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, 512 KiB cap) overriding the default "The Purple Claw" theme.
