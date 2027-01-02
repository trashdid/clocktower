# Clocktower — Cross-Phase Log & Hygiene Dashboard

> **Purpose:** Central tracking dashboard across Phases 0–12 for phase status, verification metrics, `.gitignore` / `.dockerignore` hygiene monitoring, and lessons fed forward between phases.
> **Policy:** Git commits, tags, and pushes are strictly human-only. Each phase ends with automated verification, a written `work/reports/PHASE-N-report.md`, and an update to this log before pausing for manual commit.
> **Phases 7–12 Branching & Release Cadence:** Publish the planning docs via `docs/roadmap-phases-7-11` -> `main`, then execute trunk-based `phase/*` -> `main` PRs sequentially with human-cut release tags for live-server validation (`v0.3.0` after Phase 7, `v0.4.0` after Phase 9, `v0.5.0` after Phase 10 `TASK-014`, `v0.6.0` after Phase 12 `TASK-013`).

## Cross-Phase Summary

| Phase | Branch | Task Brief | Status | Hygiene Status | Key Metrics | Report Link |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Phase 0** | `main` | `work/tasks/TASK-002-repo-hygiene-and-task-queue.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `verify-env.sh` exit 0; `check-repo-hygiene.sh` 5/5 PASS; `README.md` 845B CRLF -> 835B LF | `work/reports/PHASE-0-report.md` |
| **Phase 1** | `phase/1-contracts-fixtures-ci` | `work/tasks/TASK-003-contracts-openapi-fixtures-ci.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `make ci-local` PASS (`check-repo-hygiene.sh` 5/5, `check-invariants.sh` 6/6, `oapi-codegen` 13 ops, `actionlint`); 8 contracts; 25 services / 28 SVGs / 14 JSONs | `work/reports/PHASE-1-report.md` |
| **Phase 2** | `phase/2-backend-core-rbac` | `work/tasks/TASK-004-backend-core-rbac.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `ADR-003` pluggable auth (Native OIDC + Generic Forward Auth); `make codegen-go`, `go test -race -cover` (80.0%–100.0% across 7 pkgs), `golangci-lint` (0 issues), `GOTOOLCHAIN=go1.26.12 govulncheck` (0 vulns), `make build`, `make ci-local` all PASS | `work/reports/PHASE-2-report.md` |
| **Phase 3** | `phase/3-backend-integrations` | `work/tasks/TASK-005-backend-integrations.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `make ci-local` PASS, `smoke-phase3.sh` PASS, `go test -race -cover` 80.0%–100.0% across 11 pkgs, `golangci-lint` 0 issues, `GOTOOLCHAIN=go1.26.12 govulncheck` 0 vulns | `work/reports/PHASE-3-report.md` |
| **Phase 4** | `phase/4-frontend-core-ui` | `work/tasks/TASK-006-frontend-core-ui.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `make codegen-ts`, `npm ci --offline`, `npm run lint`, `npm run typecheck`, `npm run test` (11 files / 76 tests), `npm run build` (`282.35 kB` JS / `20.65 kB` CSS), `make test-go`, `make build`, `make ci-local` all PASS | `work/reports/PHASE-4-report.md` |
| **Phase 5** | `phase/5-admin-ui-and-e2e` | `work/tasks/TASK-007-admin-ui-and-e2e.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `ADR-004` widget sidebar + unified System/Ops view + telemetry RBAC; `go test -race ./...` (11 pkgs), `npm run lint` (0 errors/0 warnings), `npm run typecheck`, `npm run test` (13 files / 92 tests), `npm run test:e2e` (4/4 Chromium scenarios), `make build`, `make ci-local` all PASS | `work/reports/PHASE-5-report.md` |
| **Phase 6** | `phase/6-packaging-release-hardening` | `work/tasks/TASK-008-packaging-release-hardening.md` | Done | PASS (0 secrets, 0 forbidden paths, 0 >1 MB, 0 CRLF) | `hadolint` & `actionlint` PASS; `clocktower:verify` `19.85 MiB` (`20.8 MB`), `nonroot` UID `65532`; `trivy image` `0` HIGH/CRITICAL (after `golang.org/x/text` `v0.41.0`); `govulncheck` `0` vulns; container Playwright E2E `4/4` PASS; `make ci-local` & Walk Test PASS | `work/reports/PHASE-6-report.md` |
| **Phase 7** | `phase/7-mount-hardening-and-ux-personalization` | `work/tasks/TASK-009-mount-hardening-and-ux-personalization.md` | Done | PASS* (per-dir Trivy 0 secrets, 0 forbidden, 0 >1 MB, 0 CRLF; see note) | Target: `v0.3.0` (`ADR-006` dir mounts, `os.SameFile` reload, smart polling, Quick Launch, Privacy Mode, fuzzy `Cmd/Ctrl+K`, log links, URL routing); Go `-race` `11/11`, `golangci-lint` `0`, `govulncheck` `0`, Vitest `17/17` (`118` tests), E2E `4/4` PASS | `work/reports/PHASE-7-report.md` |
| **Phase 8** | `phase/8-pluggable-widget-engine-backend` | `work/tasks/TASK-010-pluggable-widget-engine-backend.md` | Done | PASS* (per-dir Trivy 0 secrets, 0 forbidden, 0 >1 MB, 0 CRLF; see note) | Target: `v0.4.0` with Phase 9 (`ADR-005` `file`/`http` widgets, OpenAPI `/api/v1/widgets*`, RBAC intersection, hardened media proxy); Go `-race` `12/12`, `golangci-lint` `0`, `govulncheck` `0`, `typecheck` `0`, `invariants` `6/6`, Compose & `make build` PASS | `work/reports/PHASE-8-report.md` |
| **Phase 9** | `phase/9-pluggable-widget-ui-and-e2e` | `work/tasks/TASK-011-pluggable-widget-ui-and-e2e.md` | Done | PASS* (per-dir Trivy 0 secrets, 0 forbidden, 0 >1 MB, 0 CRLF; see note) | Target: `v0.4.0` (5 tokenized widget templates, placements, card micro-badges, `sensitive` blur/reveal, `Cmd/Ctrl+K` widget items); Vitest `18/18` (`137` tests), E2E `6/6`, Go `-race` `12/12`, `make build` & `invariants` `6/6` PASS | `work/reports/PHASE-9-report.md` |
| **Phase 10** | `phase/10-home-apps-shell-and-ui-ux-cleanup` | `work/tasks/TASK-014-home-apps-shell-and-ui-ux-cleanup.md` | Done | PASS* (per-dir Trivy 0 secrets, 0 forbidden, 0 >1 MB, 0 CRLF; see note) | Target: `v0.5.0` (`ADR-008` slim Left Tower rail, `Home`/`Apps`/`Ops` split w/ auto-fallback, owned UI primitives, P0–P2 cleanup); Vitest `18/18` (`143` tests), `themeContract` `8/8`, E2E `7/7`, Go `12/12`, `make build` & `invariants` `6/6` PASS | `work/reports/PHASE-10-report.md` |
| **Phase 11** | `phase/11-generalized-actions-and-extended-telemetry` | `work/tasks/TASK-012-generalized-actions-and-extended-telemetry.md` | Done | PASS* (hygiene 2–5 clean; see note) | Target: `v0.6.0` with Phase 12 (`ADR-007` `admin_only` trigger actions, burst-polling, optional S.M.A.R.T./GPU merge & UI); Go `-race` `14/14`, `golangci-lint` `0`, `govulncheck` `0`, Vitest `19/19` (`156` tests), `trivy image` `0` HIGH/CRITICAL, container E2E `7/7`, `invariants` `6/6` (`10` contracts) PASS | `work/reports/PHASE-11-report.md` |
| **Phase 12** | `phase/12-widget-recipes-exporters-and-release-audit` | `work/tasks/TASK-013-widget-recipes-exporters-and-release-audit.md` | Done | PASS* (per-dir Trivy 0 secrets, checks 2–5 clean; see note) | Target: `v0.6.0` (`docs/recipes/` presets/exporters/host-ops, Walk Test); `clocktower:verify` `20.53 MiB` (`21.5 MB`), `0` HIGH/CRITICAL, UID `65532`, `4.059MiB/256MiB`, Go `-race` `14/14`, `govulncheck` `0`, Vitest `19/19` (`156`), container E2E `7/7` PASS | `work/reports/PHASE-12-report.md` |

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

---

## Phase 2 — Backend Core, Auth/RBAC, Catalog, Icons, Custom CSS & Healthz (`phase/2-backend-core-rbac`)

- **Status:** Done (awaiting human verification, commit, and push on `phase/2-backend-core-rbac`)
- **Base Commit:** `e5e81b8` (`HEAD -> phase/2-backend-core-rbac, origin/phase/2-backend-core-rbac, origin/main, origin/HEAD, main` — `Merge pull request #1 from trashdid/phase/1-contracts-fixtures-ci`)
- **Deliverables:**
  - `backend/` Go 1.26 module (`go.mod`, `go.sum`, `.golangci.yml`), `internal/api` (`oapi-codegen v2.9.0` generated `openapi.gen.go`, `1,115` lines, 13 operations), `internal/config` (production container defaults, zero hardcoded `fixtures/` paths), `internal/adapters` (Phase 3 interfaces + graceful stubs), and `internal/webui` (`//go:embed all:dist` with 0-byte `dist/.gitkeep` stub)
  - `ADR-003` & `backend/internal/auth`: Provider-agnostic `Authenticator` interface supporting both **Generic Forward Auth** (`forward_auth`, configurable `Remote-*` / proxy headers, multi-header + custom delimiters) and **Native OIDC** (`oidc`, zero-dependency stdlib discovery, JWKS with rotation, PKCE `S256`, `RS*/PS*/ES*/EdDSA` JWS verification, configurable/nested claim mapping, optional UserInfo enrichment, AES-256-GCM encrypted `HttpOnly` session cookies, `/auth/login`, `/auth/callback`, `/auth/logout`), server-side `ComputeIsAdmin`, `ComputeInitials`, and fail-closed `401`/`403` RBAC middleware; updated `context/integrations/authentication.md`, `api/openapi.yaml`, `fixtures/auth/`, and `scripts/check-invariants.sh`
  - `backend/internal/catalog`: `:ro` `services.yaml` (`version: 1`) mtime/size live reload with malformed-edit retention and RBAC group/service filtering, symlink/traversal-contained `GET /icons/{filename}` (`.svg`/`.png`/`.webp`, `nosniff`), and `GET /custom.css` (`524,288` B / 512 KiB cap, SHA-256 `ETag` + `304`, `200 OK` comment fallback)
  - `backend/internal/server` & `backend/cmd/clocktower`: 13 OpenAPI operation handlers, fail-closed `405`/`404`/`400` API & icon route isolation, `--healthcheck` CLI probe, hardened HTTP server timeouts, `SIGINT`/`SIGTERM` graceful shutdown, and Gate 2 Challenger regression tests (`challenger_regression_test.go`)
  - `work/reports/PHASE-2-report.md`, updated `work/phase-log.md`, and `work/tasks/TASK-004-backend-core-rbac.md` marked `Done`
- **Verification Metrics:**
  - `make codegen-go` + `git diff --exit-code`: **PASS (exit 0)** — deterministic `openapi.gen.go` (`sha256: eaf0bcb80b1b7251f0d361d9042646f46492f801afc1e2945516d4f0a01918e2`).
  - `cd backend && go test -count=1 -race -cover ./...`: **PASS (exit 0)** — `cmd/clocktower` `80.0%`, `internal/adapters` `100.0%`, `internal/auth` `80.2%`, `internal/catalog` `87.0%`, `internal/config` `91.5%`, `internal/server` `90.7%`, `internal/webui` `80.4%`, zero races.
  - `cd backend && golangci-lint run`: **PASS (exit 0)** — `0 issues.` (`golangci-lint v2.16.0`).
  - `cd backend && govulncheck ./...`: With local container `go1.26.11` (`GOTOOLCHAIN=local`), offline sandbox fails DNS to `vuln.go.dev` (`exit 1`) and online scan reports 5 `go1.26.11` stdlib findings (`GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, `GO-2026-7039`, `GO-2026-7037`, `exit 3`, 0 imported package findings); with `GOTOOLCHAIN=go1.26.12` (network enabled), **PASS (exit 0)** — `0` vulnerabilities.
  - `make build` & `make ci-local`: **PASS (exit 0)** — `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `openapi-validate`, `actionlint` all passed; `dist/` contains only `.gitkeep`.
- **Hygiene Notes & Lessons Fed Forward to Phase 3:**
  - **Go toolchain version for `govulncheck`:** The devcontainer currently bundles `go1.26.11`, which triggers 5 stdlib CVEs fixed in `go1.26.12` when running `govulncheck ./...` under `GOTOOLCHAIN=local` / default toolchain. Use `GOTOOLCHAIN=go1.26.12` for `govulncheck ./...` in Phase 3+ (and update the devcontainer / Phase 6 `Dockerfile` Go base image to `go1.26.12+` so `GOTOOLCHAIN=local` passes cleanly).
  - **HTTP routing & multi-header Forward Auth:** Always read `r.Header.Values(HeaderGroups)` (RFC 9110 §5.3 multi-line headers), wrap routes with `middleware.GetHead` + `HEAD` guards, collapse double slashes in `NotFound` isolation, and invoke `ContainerHealthProvider.StatusFor` **only** on RBAC-visible services.
  - **Phase 3 adapter wiring:** Replace stubs in `cmd/clocktower/main.go` and `internal/server/server.go` (`withDefaults`) with concrete `dockerhealth`, `telemetry`, `weather`, and `statusfiles` implementations behind `internal/adapters` interfaces without inventing undocumented raw host-exported JSON schemas (`TBD` until real samples arrive).

---

## Phase 3 — Backend Integrations, Mockserver & Smoke Verification (`phase/3-backend-integrations`)

- **Status:** Done (awaiting human verification, commit, and push on `phase/3-backend-integrations`)
- **Base Commit:** `d754fda` (`HEAD -> phase/3-backend-integrations, origin/phase/3-backend-integrations, origin/main, origin/HEAD, main` — `Merge pull request #2 from trashdid/phase/2-backend-core-rbac`)
- **Deliverables:**
  - `backend/internal/dockerhealth`: HTTP `docker-socket-proxy` client (`/containers/json?all=true`), leading `/` name stripping, status normalization (`healthy`/`unhealthy`/`running`/`exited`/`unknown`/`none`), `sync.RWMutex` + singleflight coalescing, short negative-cache backoff (`min(CacheTTL, 2s)`), and Gate 2 Challenger regression tests (`challenger_regression_test.go`)
  - `backend/internal/telemetry`: Direct Linux `/proc/{stat,meminfo,uptime}`, `syscall.Statfs` (`/` & `/mnt/storage` with `Frsize` fallback & overflow guards), `:ro` sysfs thermal/hwmon CPU temperature bands (`cool`/`warm`/`hot`), `:ro` NIC byte-counter throughput deltas (`/host/net-stats`), optional `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback (`host-metrics.json` compatibility), and cached OpenMeteo weather client with WMO labels and stale-on-error fallback
  - `backend/internal/statusfiles`: Pluggable `TBD` decoder interfaces (`MediaHighlightsDecoder`, `SecurityDecoder`, `BackupDecoder`, `UpdatesDecoder` per Invariant #12) with provisional fixture decoders, symlink/traversal-contained per-user Media Highlights (`os.OpenInRoot` + username mismatch rejection), Security & IPS threat levels, Backup & DR status/verify drill evaluation, and Service Updates + `sync.Mutex`-debounced atomic `0o600` (`fsync` + `os.Rename`) trigger writes on `POST /api/v1/admin/updates/refresh`
  - `backend/cmd/mockserver`: Zero-`fixtures/`-literal CLI/env-driven mock server with ephemeral in-memory RSA-2048 OIDC IdP (`ADR-003`: discovery, JWKS, `authorize` with PKCE `S256`, `token`, `userinfo`, `end-session` with open-redirect & control-char guards), Docker proxy `/containers/json`, and OpenMeteo `/v1/forecast`
  - `backend/cmd/clocktower/main.go`, `main_test.go`, `scripts/smoke-phase3.sh` (`435` lines, `0755`), `work/tasks/TASK-005-backend-integrations.md` (`Done`), `work/reports/PHASE-3-report.md`, and updated `work/phase-log.md`
- **Verification Metrics:**
  - `make codegen-go && git diff --exit-code backend/internal/api/openapi.gen.go`: **PASS (exit 0)** — zero diff on generated API types/router (`1,118` lines).
  - `cd backend && go test -count=1 -race -cover ./...`: **PASS (exit 0)** — `cmd/clocktower` `80.0%`, `cmd/mockserver` `87.6%`, `internal/adapters` `100.0%`, `internal/auth` `80.2%`, `internal/catalog` `87.0%`, `internal/config` `91.5%`, `internal/dockerhealth` `84.6%`, `internal/server` `90.7%`, `internal/statusfiles` `84.2%`, `internal/telemetry` `91.3%`, `internal/webui` `80.4%`, zero races.
  - `cd backend && golangci-lint run`: **PASS (exit 0)** — `0 issues.`
  - `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...`: **PASS (exit 0)** — `0` vulnerabilities affecting Clocktower code (`2` uncalled indirect module vulns).
  - `bash scripts/smoke-phase3.sh`: **PASS (exit 0)** — verified `forward_auth` (happy + degraded) and native `oidc` PKCE flows (`bob` & `alice`), RBAC isolation, media isolation, and `202`/`429` trigger cooldown with clean temp dir teardown.
  - `make build` & `make ci-local`: **PASS (exit 0)** — `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint` all passed; zero ignored paths in workspace.
- **Hygiene Notes & Lessons Fed Forward to Phase 4:**
  - **Date-independent fixtures & smoke checks:** Status fixtures carry static timestamps (`2026-12-28`); tests and smoke scripts should copy happy-path fixtures into temp dirs and refresh `lastUpdated`/`generatedAt` to current UTC while keeping `degraded/backups-stale.json` old so stale checks never rot.
  - **Strict Check `[6/6]` & ephemeral secrets:** Keep zero `fixtures/` literals in non-test code (`cmd/mockserver` uses flags/env only) and generate signing keys in memory (`crypto/rand`) so Trivy and `check-invariants.sh` stay green.
  - **Go toolchain version:** Continue running `GOTOOLCHAIN=go1.26.12 govulncheck ./...` until the devcontainer / Phase 6 `Dockerfile` Go base image is bumped to `go1.26.12+`.
  - **Frontend integration readiness (`TASK-006`):** All 13 OpenAPI endpoints now return live integrated payloads and explicit `sourceState` (`ok`/`stale`/`missing`/`error`) + `degradedReasons`; Phase 4 (`frontend/`) should render `data-ct-theme="default"` tokens (`--ct-*`, `data-ct-*`), load `/custom.css`, handle `401` by routing browser navigation to `/auth/login` (in `oidc` mode) or displaying session-expired state, and surface degraded banners cleanly without breaking card grids.

---

## Phase 4 — Frontend Core UI, Clocktower Default Theme & OpenAPI Client (`phase/4-frontend-core-ui`)

- **Status:** Done (awaiting human verification, commit, and push on `phase/4-frontend-core-ui`)
- **Base Commit:** `255c4d8` (`HEAD -> phase/4-frontend-core-ui, origin/phase/4-frontend-core-ui, origin/main, origin/HEAD, main` — `Merge pull request #3 from trashdid/phase/3-backend-integrations`)
- **Deliverables:**
  - `frontend/` toolchain (`package.json`, `package-lock.json` `189,759` B, strict `tsconfig*.json`, `vite.config.ts` with dev proxies + `customCssLastPlugin()` post-transform, `vitest.config.ts`, `eslint.config.js`, `.prettierrc`, `.prettierignore`, `index.html`)
  - **Clocktower Default** theme (`data-ct-theme="default"`, all 23 `--ct-*` tokens in `src/styles/tokens.css`, low-specificity Tailwind v4 `@layer` `[data-ct-*]` styles in `src/index.css` compatible with runtime `/custom.css` overrides)
  - `frontend/src/api/` (`make codegen-ts` -> `schema.d.ts` `794` lines / `24,364` B, `types.ts`, `client.ts` with `ApiError` & `apiGet`) and `frontend/src/auth/authSession.ts` (`ADR-003` provider-agnostic `401` `HEAD /auth/login` probe + 10s `sessionStorage` loop guard cleared on `200 /api/v1/me`)
  - `frontend/src/hooks/` (`usePollingQuery.ts` with `AbortController`, `activeControllerRef`-scoped `inFlightRef` cleanup & stale-while-revalidate; `useDashboardData.ts` gating `services`/`telemetry`/`weather`/`mediaHighlights` on `authStatus === 'authenticated'`) and `frontend/src/utils/` (`url.ts` `safeUrl`, `formatters.ts`)
  - `frontend/src/components/` (`Hero`, `TelemetryBar`, `WeatherWidget`, `MediaStrip`, `ServiceLauncher`, `ServiceGroupSection`, `ServiceCard`, `ServiceIconFallback`, `StatusBadge`, `CommandPalette`, `AuthExpiredView`), `App.tsx`, and `main.tsx` (zero admin pills/modals or `/api/v1/admin/*` calls)
  - `frontend/src/tests/` (`setup.ts` + `11` Vitest/Testing Library test suites totaling `76` tests, including Gate 2 `regressionProbes.test.tsx`), updated `TASK-006-frontend-core-ui.md` (`Done`), `work/reports/PHASE-4-report.md`, and updated `work/phase-log.md`
- **Verification Metrics:**
  - `make codegen-ts`: **PASS (exit 0)** — `../api/openapi.yaml -> src/api/schema.d.ts` (`24,364` B).
  - `cd frontend && npm ci --offline`: **PASS (exit 0)** — `308` packages, `0` vulnerabilities, `package-lock.json` `189,759` B (`<= 1,048,576` B).
  - `cd frontend && npm run lint`: **PASS (exit 0)** — `eslint . && prettier --check .` clean.
  - `cd frontend && npm run typecheck`: **PASS (exit 0)** — `tsc --noEmit` strict mode `0` errors.
  - `cd frontend && npm run test`: **PASS (exit 0)** — `11 / 11` test files, `76 / 76` tests passed.
  - `cd frontend && npm run build`: **PASS (exit 0)** — `dist/index.html` `0.47 kB`, CSS `20.65 kB`, JS `282.35 kB`; `/custom.css` verified strictly after bundled CSS in `<head>`.
  - `make test-go` & `make build`: **PASS (exit 0)** — all 11 testable Go packages passed (`80.0%`–`100.0%` coverage); transient `frontend/dist/`, `.vite/`, `coverage/` cleaned; `backend/internal/webui/dist/` retains only `.gitkeep`.
  - `make ci-local`: **PASS (exit 0)** — `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint` all passed.
- **Hygiene Notes & Lessons Fed Forward to Phase 5 (`TASK-007`):**
  - **Embedded `webui/dist/` packaging:** Phase 4 keeps `backend/internal/webui/dist/` clean (`.gitkeep` only) so `make ci-local` stays free of stale build artifacts; Phase 5 Playwright E2E and Phase 6 `Dockerfile` must build `frontend/dist/` and copy it into `backend/internal/webui/dist/` when serving the single embedded binary.
  - **Admin UI layout seams ready:** Add `data-ct-admin-bar`, `data-ct-admin-pill="security|backups|updates"`, `data-ct-admin-modal`, `/api/v1/admin/*` client hooks (gated on `me.isAdmin === true`), and admin shortcut links in `CommandPalette` / `Hero` without violating `fixtures/custom.css` `[data-ct-admin-*]` cascade hooks.
  - **No-sandbox Playwright execution:** As noted in Phase 0, `/ms-playwright` lives outside the sandbox mount; run Phase 5 Playwright E2E verification with `BypassSandbox: true` (or CI).

---

## Phase 5 — Admin Observability UI & Playwright E2E + RBAC + Theme Override Suite (`phase/5-admin-ui-and-e2e`)

- **Status:** Done (awaiting human verification, commit, and push on `phase/5-admin-ui-and-e2e`)
- **Base Commit:** `cb2eff9` (`HEAD -> phase/5-admin-ui-and-e2e, origin/phase/5-admin-ui-and-e2e, origin/main, origin/HEAD, main` — `Merge pull request #4 from trashdid/phase/4-frontend-core-ui`)
- **Deliverables:**
  - `ADR-004` telemetry RBAC (`CLOCKTOWER_TELEMETRY_GROUPS` optional group grant alongside admins-by-default, `canViewTelemetry` on `/api/v1/me`, `403` on `/api/v1/telemetry`), regenerated Go/TS OpenAPI types, and updated `context/{deployment-contract,design-system,product-brief}.md` + `scripts/smoke-phase3.sh`
  - Masthead View Switcher dropdown (`ViewSwitcher.tsx` using `@radix-ui/react-dropdown-menu`), unified tabular `System & Ops` workspace (`OpsWorkspace.tsx` merging `TelemetryBar` Host Vitals + inline `AdminSecurityPanel`, `AdminBackupsPanel`, `AdminUpdatesPanel` with `data-ct-ops-view`, `data-ct-admin-bar`, `data-ct-admin-pill`, `data-ct-admin-shortcut`, and **Refresh Now** `202`/`429`/error feedback), customizable Personal Widget Rail (`WidgetRail.tsx`, `useWidgetPreferences.ts` for Weather, Personal Media, and future app-backed widgets), and role-scoped `CommandPalette` entries
  - Vitest suites (`13` files / `92` tests) and Playwright E2E suite (`4/4` Chromium scenarios verifying Admin + widgets/Ops, Standard `bob` + Telemetry-Group `carol` RBAC isolation, Degraded states, and Zero-Rebuild `services.yaml` + SVG icon + runtime `custom.css` + 512 KiB cap)
  - Updated `work/tasks/TASK-007-admin-ui-and-e2e.md` (`Done`), `work/reports/PHASE-5-report.md`, and `work/phase-log.md`
- **Verification Metrics:**
  - `cd backend && go test -race ./...`: **PASS (exit 0)** — all 11 testable Go packages passed with zero races.
  - `cd frontend && npm run lint`: **PASS (exit 0)** — `eslint .` (`0` errors, `0` warnings) + `prettier --check .` clean.
  - `cd frontend && npm run typecheck`: **PASS (exit 0)** — `tsc --noEmit` strict mode `0` errors across `src/`, `playwright.config.ts`, and `e2e/`.
  - `cd frontend && npm run test`: **PASS (exit 0)** — `13 / 13` test files, `92 / 92` tests passed.
  - `cd frontend && npm run test:e2e` *(outside sandbox)*: **PASS (exit 0)** — `4 / 4` Chromium E2E scenarios passed (`4.8s`, `4.1s`, `3.0s`, `3.2s`).
  - `make build`: **PASS (exit 0)** — Vite build + `go build ./...`; transient outputs cleaned (`backend/internal/webui/dist/` contains only `.gitkeep`).
  - `make ci-local`: **PASS (exit 0)** — `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint` all passed; `frontend/package-lock.json` `220,235` B (`<= 1,048,576` B).
- **Hygiene Notes & Lessons Fed Forward to Phase 6 (`TASK-008`):**
  - **Embedded SPA build sequence:** Phase 6 multi-stage `Dockerfile` should build `frontend/dist/` in a Node 22 stage, copy it into `backend/internal/webui/dist/` in the Go `1.26.12+` builder stage, and emit a single non-root `distroless` container exposing one HTTP port (`3000`) with zero dev/test artifacts.
  - **Playwright in CI:** `.github/workflows/ci.yml` can optionally run `npm run test:e2e` when Chromium is available, keeping `playwright-report/` and `test-results/` ignored via `.gitignore` and excluded in `.dockerignore`.

---

## Phase 6 — Single-Container Distroless Packaging, Compose, Release CI & Final Audit (`phase/6-packaging-release-hardening`)

- **Status:** Done (awaiting human verification, commit, and push on `phase/6-packaging-release-hardening`)
- **Base Commit:** `9f9dddb` (`HEAD -> phase/6-packaging-release-hardening, origin/phase/6-packaging-release-hardening, origin/main, origin/HEAD, main` — `Merge pull request #5 from trashdid/phase/5-admin-ui-and-e2e`)
- **Deliverables:**
  - Multi-stage non-root `distroless` `Dockerfile` (`node:22-bookworm-slim` -> `golang:1.26.12-bookworm` `CGO_ENABLED=0` embedding `frontend/dist` -> `gcr.io/distroless/static-debian12:nonroot`, port `3000`, `HEALTHCHECK` using `/usr/local/bin/clocktower --healthcheck`, plus optional `mockserver` dev target) and `hadolint` target in `Makefile`
  - `deploy/docker-compose.yml` (production Compose: external `proxy-tier` & `docker-proxynet`, zero host ports, `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, `:ro` `services.yaml`/icons/status JSONs/optional `custom.css` + scoped `:rw` `/triggers`), `deploy/docker-compose.dev.yml` (offsite fixture stack with `mockserver`), and `deploy/.env.example` (complete `CLOCKTOWER_*` template incl. `ADR-003` OIDC/Forward Auth, `ADR-004` `CLOCKTOWER_TELEMETRY_GROUPS`, and `CLOCKTOWER_CUSTOM_CSS_PATH`)
  - Finalized `.github/workflows/ci.yml` (hygiene, invariants, OpenAPI Go/TS drift checks, lint/tests, `hadolint`, Compose config check, Docker build, non-root/`/healthz` verification, `trivy image`, container-backed Playwright E2E) and `.github/workflows/release.yml` (Trivy-gated `v*.*.*` multi-arch `linux/amd64,linux/arm64` GHCR publish)
  - Container-backed Playwright E2E support (`CLOCKTOWER_E2E_IMAGE` in `frontend/e2e/harness.ts` & `clocktower.spec.ts`, adaptive `PLAYWRIGHT_BROWSERS_PATH` in `frontend/playwright.config.ts`)
  - Security remediation: upgraded indirect `golang.org/x/text` (`v0.14.0` -> `v0.41.0`) in `backend/go.mod`/`go.sum` to eliminate `CVE-2026-56851` & `CVE-2026-56852` (HIGH) flagged by `trivy image`
  - Documentation Walk Test updates across `AGENTS.md`, `README.md`, `work/CONTEXT.md`, `context/{deployment-contract,product-brief,design-system}.md`, and `context/integrations/{CONTEXT,host-telemetry-weather}.md`; `work/tasks/TASK-008-packaging-release-hardening.md` (`Done`), `work/reports/PHASE-6-report.md`, and finalized `work/phase-log.md`
- **Verification Metrics:**
  - `hadolint Dockerfile && actionlint`: **PASS (exit 0)** — `0` warnings/errors across `Dockerfile`, `ci.yml`, and `release.yml`.
  - `docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q`: **PASS (exit 0)**.
  - `docker build -t clocktower:verify .` & `docker compose -f deploy/docker-compose.dev.yml build`: **PASS (exit 0)** — final runtime image `20,811,749` B (`19.85 MiB` / `20.8 MB`), `nonroot:nonroot`, port `3000/tcp`.
  - `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify`: **PASS (exit 0)** — `0` OS (`debian 12.15`) and `0` Go binary vulnerabilities.
  - Non-root UID & `/healthz` runtime check: **PASS (exit 0)** — live `docker top` UID/GID `65532:65532` under `--read-only --cap-drop ALL --security-opt no-new-privileges:true`, unauth `GET /healthz` `200`, `docker exec ... --healthcheck` exit `0`, unauth `/api/v1/me` `401`, unauth `/custom.css` `200`.
  - `cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:verify npm run test:e2e` *(outside sandbox)*: **PASS (exit 0)** — **4/4 Chromium scenarios passed** against the built distroless container (`4.1s`, `3.4s`, `3.3s`, `3.6s`).
  - `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./... && golangci-lint run && go test -count=1 -race ./...`: **PASS (exit 0)** — `0` vulns, `0` lint issues, all 11 testable Go packages passed with `-race`.
  - `cd frontend && npm run lint && npm run typecheck && npm run test`: **PASS (exit 0)** — ESLint/Prettier clean, `tsc --noEmit` `0` errors, `13` test files / `92` tests passed.
  - `make ci-local`: **PASS (exit 0)** — `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint`, `hadolint` all passed.
- **Post-Phase-6 Operator Notes:**
  - Ensure `${CLOCKTOWER_TRIGGERS_HOST_DIR}` on the Ubuntu host is writable by container UID/GID `65532` (`nonroot`) so atomic `0600` trigger writes succeed under `read_only: true`.
  - Supply real host-exported status JSON samples when ready to replace the provisional `TBD` decoders in `backend/internal/statusfiles/` without changing any OpenAPI or UI contracts.
  - After human review, commit, and merge to `main`, pushing a `v*.*.*` tag triggers `.github/workflows/release.yml` to scan and publish multi-arch images to GHCR.

---

## Phase 7 — Directory Mount Hardening, Smart Polling & Per-User UX Personalization (`phase/7-mount-hardening-and-ux-personalization`)

- **Status:** Done (awaiting human verification, commit, push, PR -> `main`, and tag `v0.3.0`)
- **Base Commit:** `19d74e7` (`Merge pull request #9 from trashdid/docs/roadmap-phases-7-11`)
- **Deliverables:**
  - Accepted `ADR-006` and added optional nullable `containerLogsUrlTemplate` to `AdminShortcutsResponse` in `api/openapi.yaml` (regenerated Go & TS bindings)
  - `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` config validation and admin-gated handler wiring (`backend/internal/config/config.go`, `backend/internal/server/handlers.go`)
  - Inode-safe `os.SameFile` hot-reload in `backend/internal/catalog/{catalog,customcss}.go` plus atomic `rename()` reload tests in `catalog_test.go` and `statusfiles_test.go`
  - Compose `:ro` directory mount standard (`deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`) eliminating stale inodes on atomic host updates
  - Visibility- and view-aware smart polling (`usePollingQuery.ts`, `useDashboardData.ts`), URL routing (`utils/routes.ts`: `/`, `/ops/{vitals,security,backups,updates}` with `popstate` + RBAC normalization), per-user `localStorage` prefs (`useUserPreferences.ts`, `clocktower_prefs_<user>_v1`: Quick Launch favorites max 8 / RBAC-pruned, persisted group collapse, Privacy Mode), `fuzzySearch.ts` + extensible `CommandPaletteItem` hook, Privacy Mode blur hooks (`data-ct-privacy-mode` / `data-ct-sensitive`), and admin-only templated container log links (`ServiceCard.tsx` outer `<div>`, `data-ct-container-logs`, `data-ct-logs-alert`)
  - Updated Phase 10 plans (`ADR-007`, `TASK-012`) to include post-trigger burst-polling (`2–3s` up to `30s`) and optional whitelisted local webhook mode; updated canonical docs (`context/{deployment-contract,design-system,product-brief}.md`, `README.md`, `work/CONTEXT.md`, `TASK-009` marked `Done`), `work/reports/PHASE-7-report.md`, and `work/phase-log.md`
- **Verification Metrics:**
  - `make codegen-go && cd frontend && npm run codegen`: **PASS (exit 0)** — `ContainerLogsUrlTemplate` / `containerLogsUrlTemplate` generated cleanly.
  - `cd backend && go test -count=1 -race ./... && golangci-lint run`: **PASS (exit 0)** — `11/11` testable Go packages passed with `-race`, `0 issues.`
  - `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` *(unsandboxed)*: **PASS (exit 0)** — `No vulnerabilities found.`
  - `cd frontend && npm run lint && npm run typecheck && npm run test`: **PASS (exit 0)** — ESLint/Prettier clean, `tsc --noEmit` `0` errors, `17/17` Vitest files / `118/118` tests passed (incl. `routes.test.ts`).
  - `cd frontend && npm run test:e2e` *(unsandboxed)*: **PASS (exit 0)** — `4/4` Chromium scenarios passed (`8.6s`, `4.1s`, `3.4s`, `3.3s`).
  - `docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q`: **PASS (exit 0)**.
  - `make invariants openapi-validate actionlint hadolint`: **PASS (exit 0)** — `check-invariants.sh` `6/6`, `oapi-codegen`, `actionlint`, `hadolint` clean.
  - `*Hygiene note (make ci-local)`: `trivy fs --scanners secret --exit-code 1 --skip-dirs '**/node_modules' .` hit a Trivy `0.71.2` semaphore deadline inside the devcontainer bind mount while `frontend/node_modules` is present. Per-directory Trivy secret scans across every tracked directory and root files passed with `0` findings in `<3s`, and hygiene checks 2–5 (forbidden paths, >1 MB, CRLF, ignored audit) all passed. Clean CI checkouts do not have `frontend/node_modules` during `hygiene-and-contracts`.
- **Operator Notes for `v0.3.0`:**
  - Migrate `.env` from single-file host paths to `CLOCKTOWER_CONFIG_HOST_DIR=./config` and `CLOCKTOWER_STATUS_HOST_DIR=./status` before recreating the container.
  - Optionally set `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` (e.g., Dozzle/Portainer/Grafana Loki with `{container}`).

---

## Phase 8 — Pluggable Widget Engine Backend & Hardened Media Proxy (`phase/8-pluggable-widget-engine-backend`)

- **Status:** Done (awaiting human verification, commit, push, and PR -> `main`; ships in `v0.4.0` after Phase 9 UI lands)
- **Base Commit:** `2f84a9b` (`phase/8-pluggable-widget-engine-backend`)
- **Deliverables:**
  - Promoted `ADR-005` to `Accepted` and extended `api/openapi.yaml` (`SourceState` + `unconfigured`, optional `ServiceItem.widgetId`, `415`/`502` responses, `GET /api/v1/widgets`, `GET /api/v1/widgets/{id}`, `GET /api/v1/widgets/{id}/media`), regenerating Go & TS bindings (`make codegen-go && npm run codegen`).
  - Added 7 runtime widget env vars (`CLOCKTOWER_WIDGETS_DIR`, `CLOCKTOWER_WIDGET_DEFAULT_STALE_AFTER`, `CLOCKTOWER_WIDGET_DEFAULT_TTL`, `CLOCKTOWER_WIDGET_HTTP_TIMEOUT`, `CLOCKTOWER_WIDGET_MAX_BODY_BYTES`, `CLOCKTOWER_WIDGET_MEDIA_MAX_BYTES`, `CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES`) in `backend/internal/config/config.go` with tests.
  - Extended `services.yaml` validation in `backend/internal/catalog/{widget_schema,catalog}.go` for top-level `widgets:` and `service.widget` (`file`/`http`, 5 templates, placements, `per_user`, `stale_after`, `ttl`, `allowed_groups`, `admin_only`, `sensitive`, `${ENV_VAR}` interpolation with graceful `unconfigured`, `media_proxy.allowed_origins`, `slog.LogValuer` redaction, `Widget.IsVisibleTo` stricter RBAC intersection, and inode-safe atomic `rename()` reload).
  - Implemented pure-stdlib `backend/internal/widgets` (`jsonpath.go`, `helpers.go`, `file_provider.go`, `http_provider.go`, `media_proxy.go`, `service.go`): `os.OpenInRoot` per-user containment, TTL + `singleflight` HTTP caching, blocked cross-host redirects & stripped sensitive headers on redirect, `*url.Error` secret-free logging, opaque AES-256-GCM AEAD media refs bound to `(widgetID, username)`, strict raster MIME allowlist (**explicitly blocking `image/svg+xml` and disguised SVG/XML/HTML**), `nosniff` + CSP sandbox, `2 MiB` per-image cap, and byte-bounded `16 MiB` LRU cache.
  - Wired widget engine into `backend/internal/server/{server,handlers}.go` (including fail-closed `401` auth check in `ChiServerOptions.ErrorHandlerFunc` for missing required query params) and `backend/cmd/clocktower/main.go`.
  - Added 6 sanitized fixtures under `fixtures/status/widgets/`, extended `fixtures/services.yaml` and `backend/cmd/mockserver` (`/mock/widgets/paperless-inbox.json`, raster PNGs, `unsafe.svg`), updated `scripts/check-invariants.sh` (`9` contracts + widget fixture checks), and added comprehensive unit/`-race`/regression tests across `widgets`, `catalog`, `server`, `config`, and `mockserver`.
  - Created `context/integrations/widgets.md` and updated `context/integrations/{CONTEXT,service-catalog}.md`, `context/deployment-contract.md`, `fixtures/CONTEXT.md`, `deploy/{.env.example,docker-compose.yml,docker-compose.dev.yml}`, `work/CONTEXT.md`, `TASK-010` (`Done`), `work/reports/PHASE-8-report.md`, and `work/phase-log.md`.
- **Verification Metrics:**
  - `make codegen-go && cd frontend && npm run codegen && npm run typecheck`: **PASS (exit 0)** — regenerated Go/TS OpenAPI bindings compile cleanly with zero frontend errors.
  - `cd backend && go test -count=1 -race -cover ./...`: **PASS (exit 0)** — `12/12` testable packages passed, zero races (`cmd/clocktower` `79.5%`, `cmd/mockserver` `87.9%`, `internal/adapters` `100.0%`, `internal/auth` `80.7%`, `internal/catalog` `79.7%`, `internal/config` `90.4%`, `internal/dockerhealth` `83.9%`, `internal/server` `84.9%`, `internal/statusfiles` `84.8%`, `internal/telemetry` `91.6%`, `internal/webui` `80.4%`, `internal/widgets` `73.6%`).
  - `cd backend && golangci-lint run`: **PASS (exit 0)** — `0 issues.`
  - `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` *(unsandboxed)*: **PASS (exit 0)** — `No vulnerabilities found.`
  - `docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q`: **PASS (exit 0)**.
  - `make invariants openapi-validate actionlint hadolint`: **PASS (exit 0)** — `check-invariants.sh` `6/6` (`9/9` contracts, `19` valid JSON fixtures, `28` icons, `0` hardcoded `fixtures/`), `oapi-codegen`, `actionlint`, `hadolint` clean.
  - `make build`: **PASS (exit 0)** — Vite build (`483.88 kB` JS / `54.45 kB` CSS) + `go build ./...`; `frontend/dist` cleaned and `backend/internal/webui/dist/` retains only `.gitkeep`.
  - `*Hygiene note (make ci-local)`: `scripts/check-repo-hygiene.sh` stalled >45s on `trivy fs .` inside the devcontainer bind mount with `frontend/node_modules` present (same as Phase 7). Per-directory Trivy secret scans across every tracked directory and root file passed with `0` findings, and hygiene checks 2–5 (`0` forbidden paths, `0` files >1 MiB, `0` CRLF findings, `0` unexpected ignored paths) all passed.
- **Notes Fed Forward to Phase 9 (`TASK-011`):**
  - `GET /api/v1/widgets` returns RBAC-filtered evaluated `WidgetData[]` with non-nil `metrics`, `progress`, and `items` arrays, `sensitive` boolean, and `sourceState` including `unconfigured`.
  - `ServiceItem.widgetId` is populated only when the caller passes the stricter RBAC intersection for `service.widget` (`null` otherwise).
  - Proxied media URLs in `items[].imageUrl` are already rewritten to `/api/v1/widgets/{id}/media?ref=<opaque>` with AEAD binding and raster-only guarantees.

---

## Phase 9 — Pluggable Widget UI Renderers, Privacy Reveal & E2E Suite (`phase/9-pluggable-widget-ui-and-e2e`)

- **Status:** Done (awaiting human verification, commit, push, PR -> `main`, and **`v0.4.0`** tag)
- **Deliverables:**
  - Exported OpenAPI widget types (`frontend/src/api/types.ts`), added `getWidgets()` / `getWidgetById()` (`frontend/src/api/client.ts`), and integrated visibility-aware `WIDGETS_POLL_INTERVAL_MS` (`30_000`) polling into `frontend/src/hooks/useDashboardData.ts`.
  - Added IEC/locale formatters (`number`, `bytes`, `currency`, `percent`, `duration`, `text`) and `formatWidgetProgressSummary` in `frontend/src/utils/formatters.ts`.
  - Added strictly tokenized `--ct-*` / `color-mix()` styles (zero color literals, zero `!important`) in `frontend/src/index.css` plus `frontend/src/components/widgets/{widgetHelpers.ts,SensitiveValue.tsx,WidgetTemplates.tsx,WidgetCard.tsx,WidgetRegion.tsx,ServiceWidgetMicroBadge.tsx}` implementing all 5 templates (`stat-badges`, `progress`, `kv`, `list`, `media-row`), non-fatal degraded states (`stale`, `missing`, `unconfigured`, `error`), zero-leakage `sensitive: true` blur/reveal, and `ServiceCard` micro-badges in `standard` and `compact` densities.
  - Wired `placement: "sidebar"` dynamic widget customization into `useWidgetPreferences.ts` and `WidgetRail.tsx`, Courtyard regions (`top`, `above-groups`, `below-groups`) into `App.tsx`/`ServiceLauncher.tsx`, lifted per-widget reveal state re-blurring on global Privacy Mode, and non-blurred `items[]` registration into `CommandPalette.tsx`.
  - Added `frontend/src/tests/Widgets.test.tsx`, extended `App.test.tsx`, extended `frontend/e2e/harness.ts` (`widgetsDir`, `rewriteMockWidgetOrigin`, `--widget-token`), and added Playwright E2E Scenarios 5 & 6 (`clocktower.spec.ts`).
  - Updated `context/{design-system,product-brief}.md`, `README.md`, `work/CONTEXT.md`, `TASK-011` (`Done`), `work/reports/PHASE-9-report.md`, and `work/phase-log.md`.
- **Verification Metrics:**
  - `cd frontend && npm run lint`: **PASS (exit 0)** — `0` errors, `0` warnings; Prettier clean.
  - `cd frontend && npm run typecheck`: **PASS (exit 0)** — `tsc --noEmit` `0` errors across `src/` & `e2e/`.
  - `cd frontend && npm run test`: **PASS (exit 0)** — `18/18` files, `137/137` tests passed (incl. `themeContract.test.ts` & `Widgets.test.tsx`).
  - `cd frontend && npm run test:e2e` *(unsandboxed)*: **PASS (exit 0)** — `6/6` Chromium scenarios passed (`7.7s`, `3.7s`, `3.0s`, `3.8s`, `5.0s`, `2.7s`).
  - `make test-go`: **PASS (exit 0)** — `12/12` testable Go packages passed with `-race`.
  - `make build` & cleanup: **PASS (exit 0)** — `504.88 kB` JS / `60.27 kB` CSS; transient build/test dirs removed; `backend/internal/webui/dist/` retains only `.gitkeep`.
  - `make invariants openapi-validate actionlint hadolint`: **PASS (exit 0)** — `6/6` invariants (`9/9` contracts, `28` icons, `19` valid JSON fixtures, `0` hardcoded `fixtures/`), `oapi-codegen`, `actionlint`, `hadolint` clean.
  - `*Hygiene note`: Same devcontainer `trivy fs .` bind-mount timeout noted in Phases 7–8 while `frontend/node_modules` is present. Per-directory Trivy secret scans across all tracked dirs/root files passed with `0` findings, and checks 2–5 (`0` forbidden paths, `0` files > 1 MiB, `0` CRLF findings, `0` unexpected ignored paths) all passed.
- **Release Notes for `v0.4.0`:** Combines Phase 8 (`TASK-010`) backend widget engine & hardened media proxy with Phase 9 (`TASK-011`) 5 UI templates, micro-badges, `sensitive: true` reveal, `Cmd/Ctrl+K` widget items, and 6-scenario E2E coverage.

---

## Phase 10 — Slim Left Tower Rail, Home/Apps Split, Shared UI Primitives & UI/UX Cleanup (`phase/10-home-apps-shell-and-ui-ux-cleanup`)

- **Status:** Done (awaiting human verification, commit, push, PR -> `main`, and **`v0.5.0`** tag)
- **Base Commit:** `87bf256` (`Merge pull request #13 from trashdid/docs/roadmap-phase-10-ui-redesign`)
- **Deliverables:**
  - Promoted `ADR-008` to `Accepted`; created owned Tailwind v4 + Radix UI primitives in `frontend/src/components/ui/` (`Button`, `IconButton`, `Menu`, `SectionHeading`, `Skeleton`, `index`) enforcing `≥44×44px` mobile / `≥36×36px` desktop hit targets with zero heavy styled component libraries.
  - Refactored routing (`frontend/src/utils/routes.ts`: `home` `/`, `apps` `/apps`, `ops` `/ops/{vitals,security,backups,updates}`, `formatDocumentTitle`), user preferences (`landingPreference: 'auto' | 'home' | 'apps'`, `lastKnownHasHomeWidgets`), `useDashboardData.ts`, and `usePollingQuery.ts` (fixed 1-frame `enabled: false -> true` `isLoading` transition gap).
  - Rebuilt `Hero.tsx` and `.ct-tower` into a slim persistent Left Tower rail (`248px` at `>=1024px`, compact sticky top bar `<1024px`) with consolidated Radix **Avatar Account Menu** (`Refresh`, `Privacy Mode`, `Customize Widgets`, `Default Landing`, `Profile`, `Sign out`), desktop 1-click Privacy toggle, and RBAC-gated primary nav (`Home` / `Apps` / `System & Ops`).
  - Added `HomeWorkspace.tsx` (`/` Quick Launch + responsive multi-column **Widget Canvas** consolidating Weather, Personal Media, and all standalone pluggable widget placements) and extracted `WidgetCustomizeModal.tsx`, with **zero-widget auto-fallback** directly to Apps on `/` and empty `Home` nav hidden.
  - Refactored `OpsWorkspace.tsx` into a single-row sticky bar (`<=64px` height at `1256px` and `1440px`, far-left back anchor, scrollable tabs on `390×844`, inline external shortcuts at `>=1400px` and `"Tools ▾"` Radix dropdown below `1400px`).
  - Completed Sub-phase 10B & 10C cleanups: quiet healthy `ServiceCard`s, hover/focus desktop action reveal (alert log links visible at rest), `44px` touch `⋮` menu, `1256px` 2-col (`0` title truncation) / `>=1328px` 3+-col card grids, contextual single `Expand all`/`Collapse all` Apps toolbar toggle, normalized type ramp (`h1` `18.5px`, `h2` `15.5px`, `h3` `11.5px`, `≥11px` floor), collapsible multi-bar `ProgressTemplate` (blur preserved in both states), `color-scheme: dark` + token-only dark scrollbars (`tokens.css` preserves all 23 canonical tokens; zero hex/rgb/`!important` in `index.css`), user-facing widget descriptions, neutral `LOADING` state + full-width single-sample baseline sparkline on `TelemetryBar`, derived `Unpinned / skipped` count on `AdminUpdatesPanel`, loading skeleton + `naturalWidth === 0` + dark-industrial fallback poster (`[data-ct-media-fallback]`) on `MediaPosterCard`, and per-route `document.title`.
  - Updated all Vitest suites (`18/18` files, `143/143` tests), expanded Playwright E2E to `7/7` scenarios (adding `1440×900`, `1256×900`, `390×844` overflow, hit-target floors, title truncation, Ops bar height, `Tools ▾`, zero-widget auto-fallback, and P2 checks), and updated `context/{design-system,product-brief}.md`, `context/integrations/widgets.md`, `README.md`, `work/CONTEXT.md`, `TASK-014` (`Done`), `work/reports/PHASE-10-report.md`, and `work/phase-log.md`.
- **Verification Metrics:**
  - `cd frontend && npm run lint && npm run typecheck && npm run build`: **PASS (exit 0)** — ESLint `0` errors/warnings, Prettier clean, `tsc --noEmit` `0` errors, Vite build `65.81 kB` CSS / `515.61 kB` JS (`/custom.css` strictly after bundled CSS).
  - `cd frontend && npm run test`: **PASS (exit 0)** — `18/18` files, `143/143` tests passed (re-verified `themeContract.test.ts` `8/8` after final CSS edit).
  - `cd frontend && npm run test:e2e` *(unsandboxed)*: **PASS (exit 0)** — `7/7` Chromium scenarios passed (`10.7s`, `4.9s`, `4.0s`, `4.4s`, `7.1s`, `3.6s`, `9.0s`).
  - `make test-go && make build`: **PASS (exit 0)** — `12/12` testable Go packages passed; transient `frontend/dist`, `test-results`, `playwright-report` cleaned; `backend/internal/webui/dist/` retains only `.gitkeep`.
  - `make invariants openapi-validate actionlint hadolint`: **PASS (exit 0)** — `6/6` invariants (`9/9` contracts, `28` icons, `19` valid JSON fixtures, `0` hardcoded `fixtures/`), `oapi-codegen`, `actionlint`, `hadolint` clean.
  - `*Hygiene note`: Same devcontainer `trivy fs .` bind-mount timeout noted in Phases 7–9 while `frontend/node_modules` is present. Per-directory Trivy secret scans across all tracked dirs + `README.md` passed with `0` findings, and checks 2–5 (`0` forbidden paths, `0` files > 1 MiB, `0` unexpected CRLF findings) all passed.
- **Lessons Fed Forward to Phase 11 (`TASK-012`):**
  - Build any new generalized trigger actions and extended S.M.A.R.T./iGPU telemetry controls using `frontend/src/components/ui/` (`Button`, `IconButton`, `Menu`, `SectionHeading`, `Skeleton`) so they automatically inherit the `≥44px` mobile / `≥36px` desktop hit-target floor, `≥11px` type ramp, and single-row Ops bar geometry.

---

## Phase 11 — Generalized Admin Trigger Actions & Extended Host Telemetry (`phase/11-generalized-actions-and-extended-telemetry`)

- **Status:** Done (awaiting human verification, commit, push, and PR -> `main`; ships in `v0.6.0` after Phase 12 `TASK-013`)
- **Base Commit:** `9c78bd6`
- **Deliverables:**
  - Reconciled `TASK-012` with `v0.5.1` (`backend/internal/prefs`, `CLOCKTOWER_PREFS_DIR`, optional `/data:rw` mount) and promoted `ADR-007` to `Accepted` (`type: webhook` deferred).
  - Extended `api/openapi.yaml` (`GET /api/v1/admin/actions`, `POST /api/v1/admin/actions/{id}`, `AdminAction*`, `SmartDisk*`, `GpuTelemetry`, optional `smartDisks`/`gpu` on `TelemetryResponse`) and regenerated Go/TS bindings (`make codegen-go && make codegen-ts`).
  - Backend: `config.go` (`CLOCKTOWER_TRIGGERS_DIR`, `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`, `CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER`), `catalog/actions.go`, `adapters.AdminActionsAdapter`, `statusfiles/actions.go` (hardened atomic `0600` temp-file + `fsync` + `rename` with symlink containment and per-action cooldown debounce; `updates.go` hardened to match), `telemetry/extra.go` (optional merge in direct & fallback modes with graceful omission), and `server/{server,handlers}.go` + `cmd/clocktower/main.go`.
  - Fixtures & Deploy: `fixtures/telemetry/host-metrics-extra.json`, `actions:` in `fixtures/services.yaml`, `deploy/{docker-compose.yml,docker-compose.dev.yml,.env.example}`.
  - Frontend: `AdminActionsPanel.tsx` (Radix Dialog confirm for `confirm: true`, burst-poll `"Checking…"` state, inline feedback), `AdminUpdatesPanel.tsx` (`isBurstPolling`), `useDashboardData.ts` (bounded `2.5s`/`30s` burst-polling stopping on `lastUpdated` advance), `OpsWorkspace.tsx` / `CommandPalette.tsx` / `App.tsx` (strict zero DOM/network leakage for non-admins), `TelemetryBar.tsx` (S.M.A.R.T. & iGPU/QSV panels), Vitest (`19/19`, `156` tests), and container Playwright E2E (`7/7`).
  - Docs & Invariants: `context/integrations/admin-actions.md`, registered in `context/integrations/CONTEXT.md` and `scripts/check-invariants.sh` (`10` contracts); updated `service-updates.md`, `host-telemetry-weather.md` (`TBD` marker), `deployment-contract.md`, `design-system.md`, `product-brief.md`, `fixtures/CONTEXT.md`, `README.md`, `work/reports/PHASE-11-report.md`, `work/CONTEXT.md`, and `TASK-012` (`Done`).
- **Verification Metrics:**
  - `make invariants openapi-validate actionlint hadolint`: **PASS** (`6/6` invariants, `10` contracts, `28` icons, `20` valid JSON fixtures).
  - `cd backend && go test -count=1 -race ./... && golangci-lint run && GOTOOLCHAIN=go1.26.12 govulncheck ./...`: **PASS** (`14/14` packages, `0` lint issues, `No vulnerabilities found.`).
  - `cd frontend && npm run lint && npm run typecheck && npm run test && npm run build`: **PASS** (`19/19` Vitest files / `156` tests incl. `themeContract.test.ts` `8/8`, `534.51 kB` JS / `66.61 kB` CSS).
  - `docker compose config -q` (prod + dev), `docker build -t clocktower:ci .` (`21.9s`), `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:ci` (`0` Debian / `0` Go vulns), and `CLOCKTOWER_E2E_IMAGE=clocktower:ci npm run test:e2e` (`7/7` Chromium scenarios, `1.4m`): **PASS**.
- **Next Phase:** Phase 12 (`TASK-013` — widget recipes, host exporters, systemd units, hardening audit, and Walk Test), followed by the **`v0.6.0`** tag.

---

## Phase 12 — App Widget Recipes, Companion Exporters & Release Hardening Audit (`phase/12-widget-recipes-exporters-and-release-audit`)

- **Status:** Done (ready for human commit, PR -> `main`, and **`v0.6.0`** tag)
- **Base Commit:** `63bc074` (`Merge pull request #16 from trashdid/phase/11-generalized-actions-and-extended-telemetry`)
- **Deliverables:**
  - Created decoupled `docs/recipes/` suite (excluded via `.dockerignore` `docs/`): `README.md`, 5 P0 HTTP presets (`paperless-ngx`, `immich`, `jellyfin-now-playing`, `dispatcharr`, `romm`), 6 companion per-user/custom-app exporter scripts + `systemd-and-compose.md` (atomic `mktemp` + `chmod` + `sync` + `mv -f`), and `host-ops/` (`export-telemetry-extra.sh`, telemetry timer/service, parameterized `clocktower-trigger@.path`/`.service`, `README.md`). All 7 scripts verified with `bash -n` and LF line endings.
  - Completed repository Walk Test updating `AGENTS.md` (lean, 78 lines), `README.md`, `context/product-brief.md` (`v0.5.1` prefs), `context/integrations/host-telemetry-weather.md`, `work/CONTEXT.md`, `TASK-013` (`Done`), `work/reports/PHASE-12-report.md`, and `work/phase-log.md`.
- **Verification Metrics:**
  - `make invariants openapi-validate actionlint hadolint`: **PASS** (`6/6` invariants, `10` contracts, `28` icons, `20` valid JSON fixtures, `0` hardcoded `fixtures/`).
  - `docker compose config -q` (prod + dev): **PASS**.
  - `cd backend && go test -count=1 -race ./... && golangci-lint run && GOTOOLCHAIN=go1.26.12 govulncheck ./...`: **PASS** (`14/14` packages, `0` issues, `No vulnerabilities found.`).
  - `cd frontend && npm run lint && npm run typecheck && npm run test`: **PASS** (ESLint/Prettier clean, `tsc` `0` errors, `19/19` Vitest / `156/156` tests incl. `themeContract` `8/8`).
  - `docker build -t clocktower:verify .`: **PASS** (`21,524,390` B / `20.53 MiB` / `21.5 MB`, build context `681.24kB`).
  - `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify`: **PASS** (`0` Debian `12.15` / `0` Go binary vulns).
  - Live hardened container (`--read-only --cap-drop ALL --security-opt no-new-privileges:true --memory=256m --cpus=0.50`): **PASS** (UID/GID `65532:65532`, `/healthz` `200`, `/api/v1/me` `401`, `/custom.css` `200`, `--healthcheck` exit `0`, Mem `4.059MiB / 256MiB (1.59%)`).
  - `cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:verify npm run test:e2e`: **PASS** (`7/7` Chromium scenarios, `1.7m`).
  - `*Hygiene note`: Per-dir Trivy secret scans across all tracked dirs + root files passed with `0` findings; checks 2–5 clean (`forbidden=0`, `oversized=0`, `crlf=0`); `backend/internal/webui/dist/` retains only `.gitkeep`.
- **Release Readiness:** Ready for human commit on `phase/12-widget-recipes-exporters-and-release-audit`, PR merge to `main`, and annotated **`v0.6.0`** tag.
