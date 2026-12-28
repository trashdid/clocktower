# TASK-004: Backend Core — Auth, RBAC, Catalog, Icons, Custom CSS & Healthz (Phase 2)

- **Status:** Planned
- **Owner:** AI Agent (Coordinator + Parallel Workers)
- **Related ADRs:** ADR-001, ADR-002

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/invariants.md`
- `context/design-system.md`
- `context/integrations/authentik.md`
- `context/integrations/service-catalog.md`
- `api/openapi.yaml`

## Scope

- **In scope (branch `phase/2-backend-core-rbac`):**
  - Initialize `backend/` Go 1.26 module (`go.mod`, `.golangci.yml`, `oapi-codegen` config, `cmd/clocktower/main.go` with `--healthcheck` flag, `internal/config`, `internal/api`).
  - Implement `internal/auth`: Authentik Forward-Auth header parser (`X-authentik-*`), fail-closed admin/RBAC evaluator, Authentik Core API client with TTL cache and initials/SVG avatar fallback, plus unauthenticated `GET /healthz`.
  - Implement `internal/catalog`:
    - Runtime `:ro` **YAML (`services.yaml`)** catalog loader with mtime reload (zero rebuild) and server-side RBAC group filtering stripping unauthorized cards and empty groups before serialization.
    - Path-traversal-safe `GET /icons/{filename}` handler.
    - Runtime CSS override handler `GET /custom.css` serving the **single optional read-only `custom.css` file** (`CLOCKTOWER_CUSTOM_CSS_PATH`, 512 KiB size cap, live mtime/ETag reload, `Content-Type: text/css; charset=utf-8`, `X-Content-Type-Options: nosniff`; returning `200 OK` with an empty CSS comment when unmounted so the built-in **"The Purple Claw"** default theme renders cleanly).
  - Note compatibility boundary for Phase 3 integrations: keep pluggable Go adapter interfaces cleanly decoupled from core HTTP/RBAC wiring (raw host-exported JSON input schemas for Media Highlights, Security/IPS, Backup/DR, and Service Updates remain `TBD`).
  - Implement `internal/webui` (`//go:embed all:dist` with tracked `dist/.gitkeep` stub).
  - Write comprehensive negative-path unit & HTTP tests for `401`/`403` fail-closed RBAC, zero restricted service leakage, `/icons/*` traversal protection, mounted/unmounted/oversized `custom.css`, and unreachable Authentik fallback.
  - Produce `work/reports/PHASE-2-report.md` and update `work/phase-log.md`.
- **Out of scope:**
  - `dockerhealth`, `telemetry`, and host-exported `statusfiles` implementations (Phase 3) and React frontend (Phase 4).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Definition of Done

- [ ] `make codegen-go` generates clean bindings from `api/openapi.yaml` without manual edits.
- [ ] `internal/catalog` loads `:ro` `services.yaml` (YAML) with mtime reload, enforces server-side RBAC visibility, serves safe `/icons/{filename}`, and serves `GET /custom.css` (`CLOCKTOWER_CUSTOM_CSS_PATH`, single `:ro` file, 512 KiB cap, overriding default "The Purple Claw" theme without rebuild).
- [ ] Pluggable adapter boundaries preserved cleanly for `TBD` host-exported JSON inputs (Media Highlights, Security/IPS, Backup/DR, Service Updates).
- [ ] All RBAC, path-traversal, and `custom.css` negative-path tests pass with `go test -race -cover ./...`, `golangci-lint`, and `govulncheck`.
- [ ] `work/reports/PHASE-2-report.md` written and `work/phase-log.md` updated.

## Verification Check (Quality Gate)

- **Check type:** Automated Test, Linter, Security Scan & Hygiene Gate
- **How to verify:** Run `make codegen-go`, `cd backend && go test -race -cover ./... && golangci-lint run && govulncheck ./...`, `bash scripts/check-invariants.sh`, and `bash scripts/check-repo-hygiene.sh`, all exiting `0`.
