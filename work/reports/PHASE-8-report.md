# Phase 8 Report — Pluggable Widget Engine Backend & Hardened Media Proxy

- **Phase:** 8 (`phase/8-pluggable-widget-engine-backend`)
- **Task Brief:** `work/tasks/TASK-010-pluggable-widget-engine-backend.md`
- **Date:** 2026-12-31
- **Base Commit:** `2f84a9b`
- **Release Target:** Additive backend PR → `main` (no standalone release tag; ships in `v0.4.0` after Phase 9 UI lands)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

- **Deliverables:**
  - `work/decisions/ADR-005-pluggable-widget-engine-and-media-proxy.md` — promoted status from `Proposed` to `Accepted`.
  - `api/openapi.yaml` — extended `SourceState` with `unconfigured`, added optional nullable `ServiceItem.widgetId`, added `415`/`502` `ErrorResponse` definitions, and added `GET /api/v1/widgets`, `GET /api/v1/widgets/{id}`, and `GET /api/v1/widgets/{id}/media?ref=...`; regenerated Go (`backend/internal/api/openapi.gen.go`) and TypeScript (`frontend/src/api/schema.d.ts`) bindings.
  - `backend/internal/config/config.go` & `config_test.go` — added 7 `CLOCKTOWER_WIDGET*` runtime variables (`CLOCKTOWER_WIDGETS_DIR`, `CLOCKTOWER_WIDGET_DEFAULT_STALE_AFTER`, `CLOCKTOWER_WIDGET_DEFAULT_TTL`, `CLOCKTOWER_WIDGET_HTTP_TIMEOUT`, `CLOCKTOWER_WIDGET_MAX_BODY_BYTES`, `CLOCKTOWER_WIDGET_MEDIA_MAX_BYTES`, `CLOCKTOWER_WIDGET_MEDIA_CACHE_BYTES`) and safe `LogValue` entries.
  - `backend/internal/catalog/widget_schema.go`, `catalog.go`, & `widget_schema_test.go` — extended `services.yaml` v1 validation for top-level `widgets:` and `service.widget`, `${ENV_VAR}` interpolation with graceful `unconfigured` degradation, `slog.LogValuer` secret redaction, `Widget.IsVisibleTo` stricter RBAC intersection, `ServiceItem.WidgetId` RBAC gating, and inode-safe atomic `rename()` reload.
  - `backend/internal/widgets/{jsonpath,helpers,file_provider,http_provider,media_proxy,service}.go` & `widgets_test.go` — pure Go stdlib two-tier widget engine (`type: file` with `os.OpenInRoot` per-user containment & staleness; `type: http` with TTL cache, `singleflight`, cross-host redirect blocking, sensitive header stripping, `*url.Error`-safe logging, timeout & `512 KiB` body cap) and hardened raster-only media proxy (AES-256-GCM AEAD item refs bound to `(widgetID, username)`, explicit `image/svg+xml` + disguised SVG/XML/HTML blocking, `X-Content-Type-Options: nosniff`, CSP sandbox, `2 MiB` cap, byte-bounded `16 MiB` LRU cache).
  - `backend/internal/server/{server,handlers}.go` & `widgets_test.go`, `backend/cmd/clocktower/main.go` — wired widget engine and endpoints into router and main binary, including fail-closed `401` check in `ChiServerOptions.ErrorHandlerFunc` so unauthenticated calls missing `?ref=` return `401` instead of `400`.
  - `fixtures/status/widgets/*` (6 sanitized JSONs), `fixtures/services.yaml`, `backend/cmd/mockserver/{main,widgets_test}.go`, and `scripts/check-invariants.sh` (`9` contracts + widget fixture sanity checks).
  - `context/integrations/widgets.md` (new), `context/integrations/{CONTEXT,service-catalog}.md`, `context/deployment-contract.md`, `fixtures/CONTEXT.md`, `deploy/{.env.example,docker-compose.yml,docker-compose.dev.yml}`, `work/CONTEXT.md`, `work/tasks/TASK-010-pluggable-widget-engine-backend.md` (`Done`), and `work/phase-log.md`.

---

## 2. Major Decisions & Rationale

- **Pure Go stdlib JSONPath/gjson extractor and AEAD media ref codec:**
  - **Rationale:** Keeps `backend/go.mod` free of new third-party dependencies, minimizing supply-chain surface and image size while covering dotted/bracketed keys, array indices, length (`#`), and `==`/`!=` filters.
- **AES-256-GCM opaque media refs bound via AAD to `(widgetID, username)`:**
  - **Rationale:** Prevents clients from passing arbitrary URLs, decoding internal upstream URLs, or replaying refs across widgets or users. Ref origin is re-validated against the current `media_proxy.allowed_origins` on every request so catalog reloads take effect immediately.
- **Fail-closed `401` auth check in `ChiServerOptions.ErrorHandlerFunc`:**
  - **Rationale:** `oapi-codegen` binds query parameters before invoking `HandlerMiddlewares`; authenticating inside `ErrorHandlerFunc` ensures unauthenticated requests to `/api/v1/widgets/{id}/media` without `?ref=` still return `401 Unauthorized` instead of leaking schema validation errors via `400`.
- **Blocked cross-host redirects and explicit sensitive header stripping:**
  - **Rationale:** Even same-host redirects strip `Authorization`, `Proxy-Authorization`, `Cookie`, and configured `http.headers`; cross-host redirects and HTTPS→HTTP downgrades are rejected outright so interpolated secrets cannot exfiltrate.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Shared `CLOCKTOWER_OIDC_SESSION_SECRET` / ephemeral key fallback for media refs:** If `CLOCKTOWER_OIDC_SESSION_SECRET` is unset (e.g., `forward_auth` mode), the media proxy generates an ephemeral 32-byte key on startup, meaning previously minted `?ref=` URLs invalidate cleanly across container restarts (clients re-fetch `/api/v1/widgets`).
- **`type: http` token posture:** Operators opting into API-token-bearing `type: http` widgets intentionally expand Clocktower's `.env` credential scope relative to the zero-secret `type: file` default; mitigated by server-side redaction, redirect guards, and keeping `type: file` as default.
- **Deferred to Phase 9 (`TASK-011`):** Frontend renderers for the 5 templates (`stat-badges`, `progress`, `kv`, `list`, `media-row`), `ServiceCard` micro-badges, `sensitive: true` blur/reveal toggles, `Cmd/Ctrl+K` widget items, and widget Playwright E2E scenarios.

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Codegen & TS Typecheck | `make codegen-go && cd frontend && npm run codegen && npm run typecheck` | PASS | Exit 0; regenerated Go/TS bindings compile cleanly |
| Go Tests + Race + Cover | `cd backend && go test -count=1 -race -cover ./...` | PASS | `12/12` testable pkgs, 0 races (`internal/widgets` `73.6%`, `internal/server` `84.9%`, `internal/catalog` `79.7%`, `internal/config` `90.4%`, `cmd/mockserver` `87.9%`, `cmd/clocktower` `79.5%`) |
| Go Lint | `cd backend && golangci-lint run` | PASS | `0 issues.` (after fixing 9 minor style/gosec test findings) |
| Go Vuln Scan | `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` *(unsandboxed)* | PASS | `No vulnerabilities found.` |
| Compose Validation | `docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q` | PASS | Exit 0 |
| Invariants & Linters | `make invariants openapi-validate actionlint hadolint` | PASS | `6/6` invariants (`9/9` contracts, `28` icons, `19` valid JSON fixtures, `0` hardcoded `fixtures/`), `oapi-codegen`, `actionlint`, `hadolint` clean |
| Build & Dist Clean | `make build && rm -rf frontend/dist` | PASS | Vite (`483.88 kB` JS / `54.45 kB` CSS) + `go build ./...`; `webui/dist/` retains only `.gitkeep` |
| Repo Hygiene | Per-dir `trivy fs --scanners secret --exit-code 1` + checks 2–5 | PASS* | `0` secrets across all tracked dirs/root files, `0` forbidden paths, `0` files >1 MiB, `0` CRLF findings, `0` unexpected ignored paths |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- `*` `bash scripts/check-repo-hygiene.sh` stalled >45s in `trivy fs .` inside the devcontainer bind mount while `frontend/node_modules` is present (exact same behavior documented in Phase 7). Clean CI checkouts without `node_modules` run `check-repo-hygiene.sh` directly. Per-directory Trivy secret scans across `api`, `backend`, `context`, `deploy`, `fixtures`, `scripts`, `work`, `.github`, `.devcontainer`, `frontend/src`, `frontend/e2e`, `AGENTS.md`, `Dockerfile`, `Makefile`, and `README.md` completed cleanly with `0` findings.
- `backend/internal/server/widgets_test.go` was re-verified with `-race` (`ok 5.981s`) after switching the final `os.MkdirAll` mode from `0o755` to `0o750`.

---

## 5. Notes for Phase 9 (`TASK-011`) UI Integration

- Consume `GET /api/v1/widgets` (returns `{ widgets: WidgetData[], updatedAt: string }`); `metrics`, `progress`, and `items` are guaranteed non-null arrays.
- Render `service.widget` micro-badges using `ServiceItem.widgetId` (automatically `null` when the caller lacks intersection access).
- Handle all 5 `sourceState` values (`ok`, `stale`, `missing`, `error`, `unconfigured`) gracefully so failing or unconfigured widgets never break the dashboard.
- Wire `sensitive: true` to both the global header Privacy Mode toggle and a per-widget reveal toggle without leaking unmasked values via `title` or `aria-label`.
- Use `items[].imageUrl` directly as `<img src={...}>`; backend already rewrites allowlisted origins to `/api/v1/widgets/{id}/media?ref=<opaque>`.

---

## 6. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Confirm `work/phase-log.md` and this report accurately reflect Phase 8 metrics.
- [ ] Open PR from `phase/8-pluggable-widget-engine-backend` → `main` (do **not** tag yet; tag `v0.4.0` after Phase 9 UI merges).

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
git add -A
git commit -m "feat(widgets): add pluggable file/http widget engine and hardened media proxy (Phase 8)"
git push -u origin phase/8-pluggable-widget-engine-backend
```
