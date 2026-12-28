# Phase 1 Report — Integration Contracts, OpenAPI 3.1, CSS Contract, Fixtures & CI

- **Phase:** 1 (`phase/1-contracts-fixtures-ci`)
- **Task Brief:** `work/tasks/TASK-003-contracts-openapi-fixtures-ci.md`
- **Date:** 2026-12-28
- **Base Commit:** `f0007f1` (`HEAD -> phase/1-contracts-fixtures-ci, origin/phase/1-contracts-fixtures-ci, origin/main, origin/HEAD, main` — `feature: implement phase 0 and the initial scaffolding`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Phase 1 locked all external integration contracts, the OpenAPI 3.1 API schema, the **Clocktower Default** theme & `custom.css` override contract, sanitized offsite fixtures, and automated invariant/CI checks across five coordinated milestones:

- **Milestone 1 — Integration Contracts (`context/integrations/`):**
  - Created 8 contract files:
    - `context/integrations/authentik.md` (91 lines, 5,020 bytes) — Authentik Forward Auth headers (`X-authentik-username`, `X-authentik-groups`, `X-authentik-name`, `X-authentik-email`), fail-closed RBAC group matching (`authentik Admins`), and Core API user/avatar lookup.
    - `context/integrations/service-catalog.md` (79 lines, 5,458 bytes) — Standardized **YAML (`services.yaml`)** catalog format, group visibility/collapse defaults, per-service RBAC overrides, and custom SVG/PNG icon resolution (`GET /icons/{filename}`).
    - `context/integrations/docker-socket-proxy.md` (68 lines, 4,041 bytes) — Least-privilege HTTP `docker-proxy` integration (`CONTAINERS=1`, read-only `/containers/json?all=true`), prohibiting direct `/var/run/docker.sock` mounts.
    - `context/integrations/host-telemetry-weather.md` (107 lines, 6,092 bytes) — Direct in-container `/proc` & `statvfs` reads, `:ro` sysfs thermal/NIC mounts, optional `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback, and OpenMeteo weather API caching.
    - `context/integrations/media-highlights.md` (73 lines, 4,434 bytes) — Per-user media highlights behind pluggable `MediaHighlightsAdapter`; raw host-exported JSON input schema marked `TBD` (Invariant #12).
    - `context/integrations/security-ips.md` (86 lines, 4,125 bytes) — Admin-only Fail2Ban / CrowdSec / GeoIP2 summary behind pluggable `SecurityAdapter`; raw host-exported JSON input schema marked `TBD` (Invariant #12).
    - `context/integrations/backup-dr.md` (80 lines, 4,242 bytes) — Admin-only Restic backup/DR status & staleness thresholds behind pluggable `BackupAdapter`; raw host-exported JSON input schema marked `TBD` (Invariant #12).
    - `context/integrations/service-updates.md` (82 lines, 5,205 bytes) — Admin-only pending updates & safe refresh trigger (`POST /api/v1/admin/updates/refresh`) behind pluggable `UpdatesAdapter`; raw host-exported JSON input schema marked `TBD` (Invariant #12).
  - Updated `context/integrations/CONTEXT.md` (23 lines, 2,071 bytes) to register all 8 active integration contracts and adapter boundaries.
- **Milestone 2 — Design/Deployment Docs & OpenAPI 3.1 (`api/openapi.yaml`):**
  - Updated `context/design-system.md`, `context/deployment-contract.md`, `context/product-brief.md`, and `context/CONTEXT.md` to define the app-agnostic **Clocktower Default** theme (`data-ct-theme="default"`), stable `--ct-*` CSS custom properties, `data-ct-*` semantic DOM hooks, and single optional `:ro` `custom.css` override (`CLOCKTOWER_CUSTOM_CSS_PATH`, served at `GET /custom.css` with a 512 KiB / `524,288`-byte cap and `200 OK` comment fallback when unset).
  - Created `api/openapi.yaml` (908 lines, 22,598 bytes) — Canonical OpenAPI 3.1.0 specification defining 13 operations (`getHealthz`, `getIcon`, `getCustomCss`, `getMe`, `getServices`, `getTelemetry`, `getWeather`, `getMediaHighlights`, `getAdminSecurity`, `getAdminBackups`, `getAdminUpdates`, `postAdminUpdatesRefresh`, `getAdminShortcuts`), `security: []` on `/healthz`, `/icons/{filename}`, and `/custom.css`, explicit `ErrorResponse`, `401` on all `/api/v1/*` endpoints, and `403` on all `/api/v1/admin/*` endpoints.
- **Milestone 3 — Sanitized Offsite Fixtures (`fixtures/`):**
  - Created `fixtures/services.yaml` (229 lines, 8,333 bytes) — 25 services across 3 groups: *Media* (5 services, `collapsed: false`), *Cloud & Storage* (4 services, `collapsed: false`, including `authentik Admins`-only `restic-browser`), and *ArtCraft Creative Suite* (16 services, `collapsed: true`, group-scoped to `["artcraft", "authentik Admins"]`).
  - Created 28 lightweight SVG icons in `fixtures/icons/*.svg` matching all group and service `icon:` references in `fixtures/services.yaml`.
  - Created `fixtures/custom.css` (99 lines, 2,873 bytes <= 524,288 bytes) — Sample "Midnight Teal" alternate theme overriding `--ct-*` tokens and `data-ct-*` hooks.
  - Created 14 JSON fixtures across `fixtures/authentik/` (`users-alice.json`, `users-bob.json`), `fixtures/docker/` (`containers.json`), `fixtures/weather/` (`openmeteo-forecast.json`), `fixtures/telemetry/` (`host-metrics.json`), and `fixtures/status/` (happy-path `media/alice.json`, `security-ok.json`, `backups-ok.json`, `updates-ok.json`, plus degraded/stale/malformed `degraded/{security-active-bans,security-malformed,backups-stale,backups-error,updates-pending}.json`; `media/bob.json` intentionally omitted to exercise `sourceState: "missing"`).
  - Updated `fixtures/CONTEXT.md` (33 lines, 5,995 bytes) indexing all fixtures and documenting provisional `TBD` adapter rules.
- **Milestone 4 — Makefile, Invariant Script & CI Workflow:**
  - Created `Makefile` (75 lines, 3,018 bytes) with `help`, `hygiene`, `invariants`, `openapi-validate`, `actionlint`, `ci-local`, and forward-compatible Phase 2+ targets (`codegen-go`, `codegen-ts`, `test-go`, `test-fe`, `build`).
  - Created `scripts/check-invariants.sh` (550 lines, 17,460 bytes, `-rwxr-xr-x`) implementing 6 automated invariant checks using POSIX shell, `awk`, `jq`, and `oapi-codegen` (without requiring `yq` or `pyyaml`), including per-operation OpenAPI security assertions, root Compose/manifest scanning, safe icon filename/traversal checks, and explicit malformed fixture assertion.
  - Created `.github/workflows/ci.yml` (193 lines, 5,633 bytes) running `hygiene-and-contracts` (with Trivy pinned to `v0.71.2`) plus conditional `backend`, `frontend`, and `docker` jobs gated via `hashFiles(...)`.
- **Milestone 5 — Phase Report, Phase Log & Task Closure:**
  - Created `work/reports/PHASE-1-report.md`, updated `work/phase-log.md`, and marked `work/tasks/TASK-003-contracts-openapi-fixtures-ci.md` as `Done`.

---

## 2. Major Decisions & Rationale

- **YAML (`services.yaml`) as canonical catalog format with `TBD` host JSON adapters:**
  - **Rationale:** YAML is concise and human-editable for self-hosted mounts while keeping raw host-exported status JSON schemas (`MediaHighlightsAdapter`, `SecurityAdapter`, `BackupAdapter`, `UpdatesAdapter`) decoupled behind normalized Go/OpenAPI DTOs until real Ubuntu server samples are supplied (Invariant #12).
- **Single optional `:ro` `custom.css` runtime override (`CLOCKTOWER_CUSTOM_CSS_PATH`, 512 KiB cap):**
  - **Rationale:** Shipping **Clocktower Default** (`data-ct-theme="default"`) as the zero-config built-in theme and exposing semantic `--ct-*` tokens + `data-ct-*` hooks keeps the base application server-agnostic while letting admins apply custom server branding or swap themes without rebuilding the container (Invariant #2); returning `200 OK` with a harmless CSS comment when unset prevents browser console/MIME errors.
- **Zero extra Python/YAML CLI dependencies in `scripts/check-invariants.sh`:**
  - **Rationale:** Parsing `fixtures/services.yaml` icon references and checking OpenAPI/doc contracts via POSIX `awk`, `jq`, and `oapi-codegen` keeps invariant checks portable across the devcontainer and minimal CI runners without installing `yq` or `pyyaml`.
- **Conditional CI jobs in `.github/workflows/ci.yml`:**
  - **Rationale:** Detecting `backend/go.mod`, `frontend/package.json`, and `Dockerfile` via `hashFiles` activates Go, Vite/TypeScript, and Docker/Trivy checks automatically in Phases 2–6 while keeping Phase 1 CI green today.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Provisional host-exported JSON schemas (`TBD`):** The 9 JSON payloads under `fixtures/status/` exercise the normalized adapter outputs and error/staleness states (`missing`, `stale`, `error`), but real Ubuntu host-exported JSON samples must still be reviewed and mapped inside the Phase 3 pluggable adapters once provided.
- **Intentional edge-case omissions/errors in fixtures:** `fixtures/status/media/bob.json` is intentionally absent (testing `sourceState: "missing"`) and `fixtures/status/degraded/security-malformed.json` is intentionally invalid JSON (testing `sourceState: "error"`). `scripts/check-invariants.sh` explicitly skips `security-malformed.json` when running `jq empty` across the remaining 13 JSON fixtures.
- **Lightweight `awk` YAML check in `scripts/check-invariants.sh`:** The invariant script extracts `icon:` fields from `fixtures/services.yaml` without full YAML AST validation; strict YAML schema validation will be enforced by the Go `yaml.v3` catalog loader and unit tests in Phase 2 (`TASK-004`).
- **Pre-Phase-1 `backend/` and `frontend/` absence:** Invariant check `[6/6]` (no hardcoded `fixtures/` default paths) and `Makefile` targets `codegen-go`, `codegen-ts`, `test-go`, `test-fe`, and `build` intentionally no-op/skip until Phase 2 (`backend/`) and Phase 4 (`frontend/`).

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Full Local CI Gate | `make ci-local` | **PASS (exit 0)** | Ran `hygiene`, `invariants`, `openapi-validate`, and `actionlint` sequentially |
| Repo Hygiene `[1/5]`–`[5/5]` | `bash scripts/check-repo-hygiene.sh` | **PASS (exit 0)** | Trivy secret scan: 0 secrets; forbidden paths: 0; >1 MB files: 0; CRLF check: 0 findings; `git status --ignored --short`: 0 ignored paths present |
| Invariants `[1/6]`–`[6/6]` | `bash scripts/check-invariants.sh` | **PASS (exit 0)** | 0 forbidden `docker.sock`/`host` refs; per-operation OpenAPI security (`security: []`, `401`, `403`) verified; 8/8 contracts registered + `TBD` markers present; Clocktower Default theme + `custom.css` tokens/hooks documented; 28/28 safe-filename icons exist, `fixtures/custom.css` `<= 524,288` B, `security-malformed.json` intentionally fails `jq empty` & 13/13 valid JSON fixtures pass; `[6/6]` skipped cleanly |
| OpenAPI 3.1 Codegen Dry-Run | `oapi-codegen -generate types,chi-server,spec -package api api/openapi.yaml >/dev/null` | **PASS (exit 0)** | 13 operations (`908` lines, `22,598` bytes) validated cleanly |
| GitHub Actions Lint | `actionlint` | **PASS (exit 0)** | `.github/workflows/ci.yml` (`193` lines, `5,633` bytes) valid with zero warnings |
| Branch & HEAD Check | `git branch --show-current && git log -n 1 --oneline` | **PASS** | On `phase/1-contracts-fixtures-ci` at `f0007f1` (no commits/tags/pushes executed) |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- All Phase 1 files use LF line endings, `scripts/check-invariants.sh` is executable (`-rwxr-xr-x`, `17,460` bytes), and no files exceed 1 MiB (`api/openapi.yaml` is the largest Phase 1 text deliverable at `22,598` bytes).
- `.dockerignore` continues to exclude `context/`, `fixtures/`, `scripts/`, `work/`, `.github/`, and `**/*.md` while `api/` (if needed later for embed/docs) or Go generated bindings remain cleanly controllable in Phase 2/6.

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed and untracked files with `git status --short` and `git diff context/ fixtures/CONTEXT.md`.
- [ ] Review `api/openapi.yaml` endpoints, `401`/`403` error schemas, and `fixtures/services.yaml` group/RBAC definitions.
- [ ] Re-run `make ci-local` to verify all local gates exit `0`.
- [ ] Confirm `work/phase-log.md` and `work/reports/PHASE-1-report.md` accurately capture Phase 1 metrics and lessons forward.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
make ci-local
git add .github Makefile api context fixtures scripts work
git commit -m "feat(phase-1): lock integration contracts, OpenAPI 3.1, CSS contract, fixtures, and CI"
git push -u origin phase/1-contracts-fixtures-ci

# When ready to begin Phase 2:
git checkout -b phase/2-backend-core-rbac
```
