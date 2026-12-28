# TASK-002: Repository Foundation, Hygiene, Report Templates & Task Queue (Phase 0)

- **Status:** Done
- **Owner:** AI Agent
- **Related ADRs:** ADR-001, ADR-002

## Context to Read First

- `AGENTS.md`
- `context/invariants.md`
- `work/CONTEXT.md`
- `work/tasks/TASK-001-devcontainer.md`

## Scope

- **In scope (on `main`):**
  - Create layered `.gitignore` (excluding secrets, `.env*` except `!.env.example` and `!deploy/.env.example`, Go build/coverage/test artifacts, `backend/internal/webui/dist/*` except `.gitkeep`, `node_modules/`, Vite/Vitest/Playwright outputs, scanner caches/SARIF reports, OS/IDE scratch files).
  - Create lean `.dockerignore` excluding non-runtime docs, `.git/`, `.devcontainer/`, `.github/`, `work/`, `fixtures/`, `context/`, `scripts/`, `deploy/`, secrets, `node_modules/`, build/test reports, and logs while preserving `backend/` and `frontend/` sources.
  - Normalize `README.md` from CRLF to LF without altering text content.
  - Create executable `scripts/check-repo-hygiene.sh` (`0755`, LF) running `trivy fs --scanners secret --exit-code 1 .`, forbidden-path checks, > 1 MB non-ignored artifact checks, CRLF detection against `.gitattributes` `eol=lf` basenames, and `git status --ignored --short` audit.
  - Create `work/reports/PHASE-REPORT-template.md`, `work/phase-log.md`, scoped task briefs `TASK-002` through `TASK-008`, and `work/reports/PHASE-0-report.md`.
  - Update `work/CONTEXT.md` and `AGENTS.md` to reflect Phase 0, `scripts/`, `work/reports/`, `work/phase-log.md`, and the `TASK-002`–`TASK-008` queue.
- **Out of scope:**
  - Executing `git commit`, `git push`, or `git tag` (strictly human-only).
  - Modifying `LICENSE`, `.gitattributes`, `.devcontainer/*`, `context/*`, `fixtures/*`, `work/decisions/*`, or `TASK-000` / `TASK-001`.
  - Creating Phase 1+ application code, `api/openapi.yaml`, or CI workflows.

## Definition of Done

- [x] `.gitignore` and `.dockerignore` created with LF endings and verified exclusion layers.
- [x] `README.md` normalized to LF with zero unintended content diff.
- [x] `scripts/check-repo-hygiene.sh` created (`0755`, LF) covering secret scan, forbidden paths, > 1 MB files, CRLF rules, and ignored-path audit.
- [x] `work/reports/PHASE-REPORT-template.md`, `work/phase-log.md`, and `TASK-002` through `TASK-008` created.
- [x] `work/CONTEXT.md` and `AGENTS.md` updated concisely.
- [x] Phase 0 automated verification gate passes and `work/reports/PHASE-0-report.md` + `work/phase-log.md` metrics are finalized.

## Verification Check (Quality Gate)

- **Check type:** Automated Script & Git Working-Tree Check
- **How to verify:** Run `bash .devcontainer/verify-env.sh`, `bash scripts/check-repo-hygiene.sh`, and `git status --short && git log -n 1 --oneline` confirming exit code `0`, zero secrets/forbidden paths/oversized files/CRLF warnings, and `HEAD` unchanged at `0912807` on `main`.
