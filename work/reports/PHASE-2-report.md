# Phase 2 Report — Backend Core, Auth/RBAC, Catalog, Icons, Custom CSS & Healthz

- **Phase:** 2 (`phase/2-backend-core-rbac`)
- **Task Brief:** `work/tasks/TASK-004-backend-core-rbac.md`
- **Date:** 2026-12-28
- **Base Commit:** `e5e81b8` (`HEAD -> phase/2-backend-core-rbac, origin/phase/2-backend-core-rbac, origin/main, origin/HEAD, main` — `Merge pull request #1 from trashdid/phase/1-contracts-fixtures-ci`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Phase 2 implemented the Go 1.26 backend core under `backend/` across four coordinated milestones (plus post-challenger regression fixes), delivering all 13 OpenAPI 3.1 operations, fail-closed server-side RBAC, live `services.yaml` reload, traversal-safe `/icons/{filename}`, capped `/custom.css`, embedded WebUI stub, CLI `--healthcheck`, and clean Phase 3 adapter boundaries:

- **Milestone 1 — Foundation, OpenAPI Codegen, Config, Adapters & WebUI Stub:**
  - `backend/go.mod` & `backend/go.sum` — Initialized module `github.com/clocktower/clocktower` (`go 1.26.0`) with `github.com/go-chi/chi/v5 v5.5.0`, `github.com/getkin/kin-openapi v0.154.0`, `github.com/oapi-codegen/runtime v1.10.1`, and `gopkg.in/yaml.v3 v3.0.1`.
  - `backend/.golangci.yml` — `golangci-lint` v2 configuration enabling `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, `bodyclose`, `errorlint`, `copyloopvar`, `gosec`, and `misspell`, while excluding generated `internal/api/openapi\.gen\.go`.
  - `backend/internal/api/oapi-codegen.yaml` & `backend/internal/api/openapi.gen.go` (`1,115` lines, `39,048` bytes) — Generated via `make codegen-go` (`oapi-codegen v2.9.0`) directly from `api/openapi.yaml` for all 13 operations (`chi-server`, `models`, `embedded-spec`).
  - `backend/internal/config/config.go` & `config_test.go` — Environment-driven `Config` using production container defaults (`/config/services.yaml`, `/config/icons`, `:3000`, `5m` cache TTL, etc.; zero hardcoded `fixtures/` default paths), optional admin shortcuts (`CLOCKTOWER_ADMIN_METRICS_URL`, `CLOCKTOWER_ADMIN_LOGS_URL`), and Phase 3 forward-compatible fields.
  - `backend/internal/adapters/adapters.go` & `adapters_test.go` — Decoupled Phase 3 interfaces (`ContainerHealthProvider`, `TelemetryProvider`, `WeatherProvider`, `MediaHighlightsAdapter`, `SecurityAdapter`, `BackupAdapter`, `UpdatesAdapter`) and graceful Phase 2 stubs returning canonical non-nil OpenAPI DTOs without inventing `TBD` raw host-exported JSON schemas (Invariant #12).
  - `backend/internal/webui/webui.go`, `webui_test.go`, & `dist/.gitkeep` — `//go:embed all:dist` handler blocking `.gitkeep`, enforcing `GET`/`HEAD` (`405` otherwise), serving built SPA assets + `index.html` fallback when present, and serving a minimal Phase 2 HTML shell referencing `/custom.css` and `data-ct-theme="default"` when only `.gitkeep` exists.
- **Milestone 2A — Pluggable Provider-Agnostic Auth & RBAC (`backend/internal/auth/`, per `ADR-003`):**
  - `auth.go` — Provider-agnostic `Authenticator` interface, canonical `Identity`, `NewAuthenticator` factory (`CLOCKTOWER_AUTH_MODE=forward_auth|oidc`), `ComputeIsAdmin` (`CLOCKTOWER_ADMIN_GROUP`, default `admins`, or `CLOCKTOWER_ADMIN_USER`), and 1–2 character `ComputeInitials`.
  - `forward_auth.go` — Generic `ForwardAuthAuthenticator` with configurable reverse-proxy headers (`CLOCKTOWER_AUTH_HEADER_USER`, `CLOCKTOWER_AUTH_HEADER_GROUPS`, `CLOCKTOWER_AUTH_HEADER_NAME`, `CLOCKTOWER_AUTH_HEADER_EMAIL`, `CLOCKTOWER_AUTH_HEADER_AVATAR`, defaulting to `Remote-*`), configurable group delimiters (`CLOCKTOWER_AUTH_GROUP_DELIMITERS`, default `|,`), and RFC 9110 §5.3 multi-header support.
  - `oidc.go` — Native OpenID Connect relying party (`OIDCAuthenticator`) implemented with Go stdlib crypto (zero external OIDC/JWT dependencies): OIDC discovery + cached JWKS with key-rotation refresh (`RS256/384/512`, `PS256/384/512`, `ES256/384/512`, `EdDSA`), Authorization Code + PKCE (`S256`), `state`/`nonce` CSRF protection, configurable claim mapping (including dot-path nested groups such as `realm_access.roles`), optional UserInfo enrichment with graceful fallback, AES-256-GCM encrypted `HttpOnly` session cookies, and mounted `/auth/login`, `/auth/callback`, `/auth/logout` routes (with open-redirect protection and RP-Initiated Logout).
  - `middleware.go` — Fail-closed `OpenAPISecurityMiddleware`, `RequireAuth` (`401 Unauthorized` JSON `ErrorResponse`), and `RequireAdmin` (`403 Forbidden` JSON `ErrorResponse`) depending exclusively on `auth.Authenticator` (`/healthz`, `/icons/{filename}`, `/custom.css` unauthenticated; all `/api/v1/*` authenticated; all `/api/v1/admin/*` admin-only).
  - `auth_test.go` & `oidc_test.go` — Unit and end-to-end tests covering default & custom Forward Auth headers, native OIDC across `RS256`/`PS256`/`ES256`/`EdDSA`, JWKS key rotation, nested claims, UserInfo degradation, open-redirect/state/nonce/alg-none negative paths, and middleware enforcement.
- **Milestone 2B — Catalog, Icons & Custom CSS (`backend/internal/catalog/`):**
  - `catalog.go` — Thread-safe `services.yaml` (`version: 1`) loader with live `(mtime, size)` reload, retention of the last valid snapshot on subsequent malformed edits (and `503` when no valid snapshot ever loaded), default `open_in_new_tab: true`, and `FilterForUser` stripping unauthorized services and empty groups before JSON serialization.
  - `icons.go` — `GET /icons/{filename}` handler enforcing `ValidateIconFilename` (`1..128` chars, `^[a-zA-Z0-9._-]+$`, no `..`, `.svg`/`.png`/`.webp` MIME map), `filepath.EvalSymlinks` + `filepath.Rel` symlink/directory containment, `X-Content-Type-Options: nosniff`, and `Cache-Control: no-cache`.
  - `customcss.go` — `GET /custom.css` handler enforcing the `524,288`-byte (`512 KiB`) cap (`io.LimitReader`), live `(mtime, size)` reload, SHA-256 `ETag` + `If-None-Match` (`304 Not Modified`), `text/css; charset=utf-8`, `X-Content-Type-Options: nosniff`, and `200 OK` CSS comment fallback (`/* clocktower: no custom.css mounted */`) when unset, missing, directory, or oversized.
  - `catalog_test.go` (`740` lines) — Tests against `fixtures/services.yaml`, `fixtures/icons/`, `fixtures/custom.css`, live edits, malformed YAML retention, RBAC stripping, symlink escapes, and exact `524,288` / `524,289`-byte boundaries.
- **Milestone 3 — HTTP Server, OpenAPI Handlers & Binary Entrypoint (`backend/internal/server/`, `backend/cmd/clocktower/`):**
  - `server.go` & `handlers.go` — `chi` router with `middleware.GetHead`, `api.HandlerWithOptions`, JSON `ErrorHandlerFunc`, defense-in-depth identity/admin checks in all 13 `api.ServerInterface` handlers, non-nil slice guarantees, and fail-closed `MethodNotAllowed` (`405`) + `NotFound` (`404` / `400` / `401` / `403`) isolation preventing `/api/*`, `/api/v1/admin/*`, `/icons/*`, `/healthz`, or `/custom.css` from falling through to SPA HTML.
  - `cmd/clocktower/main.go` & `main_test.go` — Binary entrypoint with `--healthcheck` CLI probe (`CLOCKTOWER_ADDR` normalization, `3s` timeout, JSON `status == "ok"` check), hardened HTTP server timeouts (`ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 30s`, `IdleTimeout: 60s`), and `SIGINT`/`SIGTERM` graceful shutdown (`10s` timeout).
  - `server_test.go`, `acceptance_test.go`, & `challenger_regression_test.go` — End-to-end HTTP router tests, negative-path RBAC/traversal/CSS tests, and Gate 2 Challenger regression tests covering:
    1. Multiple Forward Auth groups HTTP headers per RFC 9110 §5.3 (`r.Header.Values(...)`).
    2. `HEAD` requests on `/healthz`, `/icons/{filename}`, and `/custom.css` returning headers without body (`middleware.GetHead` + `HEAD` guard in `writeJSON` and `ServeIcon`).
    3. Double-slash routes (`//healthz`, `//custom.css`) never falling through to SPA HTML.
    4. `ContainerHealthProvider.StatusFor` invoked **only** for RBAC-visible services (`8` calls for `bob`, zero calls for `restic-browser` or `artcraft-*`).
- **Milestone 4 — Verification & Phase 2 Reporting:**
  - Created `work/reports/PHASE-2-report.md`, updated `work/phase-log.md`, and marked `work/tasks/TASK-004-backend-core-rbac.md` as `Done`.

---

## 2. Major Decisions & Rationale

- **Middleware + Handler Defense-in-Depth for RBAC & Unmatched Routes:**
  - **Rationale:** Enforcing `OpenAPISecurityMiddleware` via exact `chi` `RoutePattern()` matching, securing `r.MethodNotAllowed` and `r.NotFound` for `/api/*` and `/api/v1/admin/*`, and repeating `IdentityFromContext` / `IsAdmin` assertions inside handlers guarantees fail-closed `401`/`403`/`404`/`405` JSON responses and prevents accidental SPA HTML fallback.
- **Evaluate Container Health After Service RBAC Filtering:**
  - **Rationale:** Running `ContainerHealthProvider.StatusFor` only on services surviving `FilterForUser` avoids unnecessary Phase 3 `docker-proxy` lookups and prevents timing/invocation side channels on unauthorized containers.
- **Symlink-Resolved Containment + Regular-File Enforcement for `/icons/{filename}`:**
  - **Rationale:** Resolving both `CLOCKTOWER_ICONS_DIR` and the requested icon with `filepath.EvalSymlinks` and verifying `filepath.Rel` containment + `Mode().IsRegular()` stops symlink escapes, directory reads, and traversal variants before any bytes are read.
- **Clean Phase 3 Adapter Interfaces with Degraded `200 OK` Stubs (and `500` on `POST /api/v1/admin/updates/refresh`):**
  - **Rationale:** Preserving `internal/adapters` interfaces decouples Phase 2 core HTTP/RBAC wiring from Phase 3 `docker-proxy`, `/proc`, OpenMeteo, and `TBD` host-exported JSON schemas while keeping all 13 OpenAPI endpoints callable and schema-valid.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Container Go Stdlib Patch Level (`go1.26.11` vs `go1.26.12`):** The devcontainer ships `go1.26.11 linux/amd64`. Running `govulncheck ./...` with default `go1.26.11` (with network access) exits `3` due to 5 Go standard library findings (`GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, `GO-2026-7039`, `GO-2026-7037` in `net/http` and `mime/multipart`, all fixed in `go1.26.12`), and exits `1` offline under `GOTOOLCHAIN=local` because `vuln.go.dev` is unreachable in the isolated sandbox. With `GOTOOLCHAIN=go1.26.12` (network enabled), `govulncheck ./...` exits `0` with **0 affected vulnerabilities**. Direct imported packages have 0 vulnerabilities (2 unrelated findings exist in unused indirect `go.mod` module requirements).
- **Phase 3 & Phase 4 Stubs Active:** Telemetry, weather, container health, media highlights, security/IPS, backup/DR, updates status/refresh, and `internal/webui/dist/` (containing only `dist/.gitkeep`) remain clean stubs until Phase 3 (`TASK-005`) and Phase 4 (`TASK-006`).
- **Pre-existing `LICENSE` CRLF Warning in Git:** `make codegen-go` checks `git diff --exit-code` cleanly, though Git emits a benign `warning: in the working copy of 'LICENSE', CRLF will be replaced by LF` notice from the Phase 0 baseline repo state.

---

## 4. Verification Results & Metrics

All Phase 2 verification checks were executed on `phase/2-backend-core-rbac` (`backend/` totaling `7,344` lines / `243,037` bytes across `27` files, including `dist/.gitkeep`):

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| OpenAPI Go Codegen | `make codegen-go` + `sha256sum` + `git diff --exit-code` | **PASS (exit 0)** | `openapi.gen.go` (`1,115` lines, `39,048` B) deterministic (`sha256`: `eaf0bcb80b1b7251f0d361d9042646f46492f801afc1e2945516d4f0a01918e2`) |
| Go Tests (`-race -cover`) | `cd backend && go test -count=1 -race -cover ./...` | **PASS (exit 0)** | Zero race conditions; all 7 testable packages pass (see coverage table below) |
| Go Linter | `cd backend && golangci-lint run` | **PASS (exit 0)** | `golangci-lint v2.16.0`: `0 issues.` across all non-generated packages |
| `govulncheck` (`GOTOOLCHAIN=local`, offline sandbox) | `cd backend && GOTOOLCHAIN=local govulncheck ./...` | **Network unreachable (exit 1)** | Sandbox blocks outbound DNS/HTTPS to `vuln.go.dev` |
| `govulncheck` (default `go1.26.11`, network) | `cd backend && govulncheck ./...` | **Stdlib only (exit 3)** | 5 stdlib `go1.26.11` findings (`GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, `GO-2026-7039`, `GO-2026-7037`) fixed in `go1.26.12`; 0 vulnerabilities in imported packages |
| `govulncheck` (`GOTOOLCHAIN=go1.26.12`, network) | `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` | **PASS (exit 0)** | `No vulnerabilities found. Your code is affected by 0 vulnerabilities.` |
| Build Check | `make build` | **PASS (exit 0)** | `go build ./...` passed; frontend skipped (`Phase 4+`) |
| Full Local CI Suite | `make ci-local` | **PASS (exit 0)** | `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `openapi-validate`, `actionlint` all passed |
| Repo Hygiene | `bash scripts/check-repo-hygiene.sh` | **PASS (exit 0)** | Trivy: 0 secrets; 0 forbidden paths; 0 files > 1 MiB; 0 CRLF findings; 0 ignored paths |
| Invariants Check | `bash scripts/check-invariants.sh` | **PASS (exit 0)** | `[6/6]` confirmed zero hardcoded `fixtures/` default paths in `backend/` non-test source |

### Per-Package Test Coverage (`go test -count=1 -race -cover ./...`)

| Package | Duration | Statement Coverage |
| :--- | :---: | :---: |
| `github.com/clocktower/clocktower/cmd/clocktower` | `1.091s` | `80.0%` |
| `github.com/clocktower/clocktower/internal/adapters` | `1.043s` | `100.0%` |
| `github.com/clocktower/clocktower/internal/api` | — | `0.0%` (generated code) |
| `github.com/clocktower/clocktower/internal/auth` | `1.298s` | `80.2%` |
| `github.com/clocktower/clocktower/internal/catalog` | `1.122s` | `87.0%` |
| `github.com/clocktower/clocktower/internal/config` | `1.020s` | `91.5%` |
| `github.com/clocktower/clocktower/internal/server` | `2.719s` | `90.7%` |
| `github.com/clocktower/clocktower/internal/webui` | `1.031s` | `80.4%` |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- `backend/internal/webui/dist/` contains strictly the 0-byte `.gitkeep` file (`.gitignore` exception `!backend/internal/webui/dist/.gitkeep` works as designed).
- No compiled binaries (`backend/clocktower`), `coverage.*`, `.env`, or > 1 MiB files exist in the workspace, and all files under `backend/` and `work/` use LF line endings.

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect new and modified files (`git status --short` and `git diff work/`).
- [ ] Review RBAC/security middleware in `backend/internal/auth/` and `backend/internal/server/server.go`, plus `backend/internal/catalog/` traversal and `custom.css` cap logic.
- [ ] Re-run `(cd backend && go test -count=1 -race -cover ./... && golangci-lint run && GOTOOLCHAIN=go1.26.12 govulncheck ./...)` and `make ci-local` if desired.
- [ ] Confirm `work/phase-log.md`, `work/tasks/TASK-004-backend-core-rbac.md`, and this report accurately capture Phase 2 metrics and lessons forward.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
make ci-local
git add backend work
git commit -m "feat(phase-2): implement Go backend core, fail-closed RBAC, catalog, icons, custom.css, and /healthz"
git push -u origin phase/2-backend-core-rbac

# When ready to begin Phase 3:
git checkout -b phase/3-backend-integrations
```
