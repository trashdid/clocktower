# Phase 6 Report — Single-Container Distroless Packaging, Compose, Release CI & Final Audit

- **Phase:** 6 (`phase/6-packaging-release-hardening`)
- **Task Brief:** `work/tasks/TASK-008-packaging-release-hardening.md`
- **Date:** 2026-12-29
- **Base Commit:** `9f9dddb` (`HEAD -> phase/6-packaging-release-hardening, origin/phase/6-packaging-release-hardening, origin/main, origin/HEAD, main` — `Merge pull request #5 from trashdid/phase/5-admin-ui-and-e2e`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Phase 6 packaged Clocktower into a hardened, single-container non-root `distroless` image, authored production and offsite development Docker Compose stacks plus the complete `.env.example` template, finalized GitHub Actions CI and Trivy-gated multi-arch GHCR release workflows, remediated two indirect Go dependency CVEs surfaced by Trivy, added container-backed execution support to the Playwright E2E harness, verified all 4 E2E scenarios + live mount reloads against the running container, and completed the repository-wide Documentation Walk Test:

- **Container Packaging (`Dockerfile`, `Makefile`, `backend/go.mod`, `backend/go.sum`):**
  - `Dockerfile` — Multi-stage build (`node:22-bookworm-slim` frontend SPA stage -> `golang:1.26.12-bookworm` static `CGO_ENABLED=0` Go builder embedding `frontend/dist` into `internal/webui/dist` -> `gcr.io/distroless/static-debian12:nonroot` runtime stage with OCI labels, `USER nonroot:nonroot` UID/GID `65532`, `EXPOSE 3000`, and `HEALTHCHECK` invoking `["/usr/local/bin/clocktower", "--healthcheck"]`), plus an optional `mockserver` stage skipped during default production builds for `deploy/docker-compose.dev.yml`.
  - `backend/go.mod` & `backend/go.sum` — Upgraded indirect dependency `golang.org/x/text` from `v0.14.0` to `v0.41.0` after initial `trivy image` scanning flagged `CVE-2026-56851` and `CVE-2026-56852` (HIGH), eliminating all OS and Go binary vulnerabilities (`0` HIGH / `0` CRITICAL).
  - `Makefile` — Added `hadolint` target and included it in `ci-local`.
- **Deployment Manifests & Environment Template (`deploy/`, `context/deployment-contract.md`):**
  - `deploy/docker-compose.yml` — Production Compose manifest referencing external `proxy-tier` and `docker-proxynet` networks, zero host ports published, container hardening (`read_only: true`, `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, `noexec,nosuid` `/tmp` tmpfs), `:ro` `services.yaml` and icons mounts, optional single-file `:ro` `custom.css` mount (`CLOCKTOWER_CUSTOM_CSS_PATH`, 512 KiB cap), `:ro` status JSON mounts (`TBD` host schemas behind pluggable adapters), scoped `:rw` `/triggers` directory (writable by UID `65532` for atomic temp-file + rename trigger writes), and documented optional `:ro` `/mnt/storage/.stats`, `/sys/class/thermal`, `/sys/class/hwmon`, and NIC statistics mounts.
  - `deploy/docker-compose.dev.yml` — Standalone offsite development Compose stack building `clocktower` (`runtime`) and `mockserver` (`mockserver`) on a local bridge network using `../fixtures/` (binding `127.0.0.1:3000` and `127.0.0.1:18080`, with UID `65532` `/triggers` tmpfs).
  - `deploy/.env.example` — Complete sanitized environment template covering every `CLOCKTOWER_*` variable in `backend/internal/config/config.go`, including `ADR-003` Generic Forward Auth & Native OIDC variables, `ADR-004` `CLOCKTOWER_TELEMETRY_GROUPS`, `CLOCKTOWER_CUSTOM_CSS_PATH`, telemetry/weather, status JSON staleness thresholds, trigger cooldown, and admin shortcuts.
  - `context/deployment-contract.md` — Finalized container binary path (`/usr/local/bin/clocktower`), Go `1.26.12+` builder note, UID/GID `65532` non-root posture, Compose hardening flags, scoped `:rw` `/triggers` directory semantics, and `deploy/.env.example` pointer.
- **CI & Trivy-Gated GHCR Release Workflows (`.github/workflows/`):**
  - `.github/workflows/ci.yml` — Finalized full PR/branch CI pipeline: `hygiene-and-contracts` (Trivy secrets, invariants, `actionlint`, OpenAPI validation), `backend` (Go `1.26.12`, `oapi-codegen` drift check, `golangci-lint`, `go test -race -cover`, `govulncheck`), `frontend` (Node 22, `openapi-typescript` drift check, ESLint/Prettier, `tsc --noEmit`, Vitest, Vite build), and `docker` (`hadolint`, `docker compose config`, Docker build, non-root UID & `/healthz` / `--healthcheck` verification, `trivy image --exit-code 1 --severity HIGH,CRITICAL`, and container-backed Playwright E2E).
  - `.github/workflows/release.yml` — Tagged `v*.*.*` (and `workflow_dispatch`) GHCR publish workflow gated on `verify-and-scan` (hygiene, invariants, `hadolint`, non-root + `/healthz`/`--healthcheck` probe, and `trivy image --exit-code 1 --severity HIGH,CRITICAL`) before publishing multi-arch `linux/amd64,linux/arm64` images with semver tags and OCI labels to `ghcr.io/<owner>/<repo>`.
- **Container-Backed Playwright E2E Support (`frontend/e2e/`, `frontend/playwright.config.ts`):**
  - Extended `frontend/e2e/harness.ts` and `frontend/e2e/clocktower.spec.ts` to support `CLOCKTOWER_E2E_IMAGE=<image>`, launching the real non-root `distroless` container with `--read-only --cap-drop ALL --security-opt no-new-privileges:true`, deduplicated `:ro` parent directory mounts (enabling live `services.yaml`, SVG icon, mutable `security.json`, and `custom.css` create/modify/512 KiB-cap reload checks without single-file bind-mount inode issues), scoped `:rw /triggers` mount, `docker exec ... --healthcheck` verification, and automatic compatibility with both native Linux CI (`ubuntu-latest`) and Docker-outside-of-Docker devcontainers.
  - Updated `frontend/playwright.config.ts` to only default `PLAYWRIGHT_BROWSERS_PATH=/ms-playwright` when `/ms-playwright` exists on disk.
- **Documentation Walk Test & Audit (`AGENTS.md`, `README.md`, `work/CONTEXT.md`, `context/`):**
  - Dispatched a parallel `Walk Test Auditor` subagent across all 10 top-level catalog, workspace, contract, and fixture index docs and resolved every finding: updated `AGENTS.md`, `README.md`, and `work/CONTEXT.md` to reflect Phases 0–6, `ADR-001`–`ADR-004`, and the full repository tree; aligned `context/product-brief.md`, `context/design-system.md`, `context/integrations/CONTEXT.md`, and `context/integrations/host-telemetry-weather.md` with `ADR-003` and `ADR-004` (`data-ct-admin-panel`, `data-ct-admin-shortcut`, `data-ct-widget-customize-modal`, and `CLOCKTOWER_TELEMETRY_GROUPS` RBAC); marked `TASK-008` `Done` and finalized `work/phase-log.md`.

---

## 2. Major Decisions & Rationale

- **Go `1.26.12-bookworm` + `node:22-bookworm-slim` Builders onto `gcr.io/distroless/static-debian12:nonroot`:**
  - **Rationale:** Matches the devcontainer's glibc toolchain cleanly for Vite/Tailwind native plugins while compiling a stripped static Go binary (`-trimpath -ldflags="-s -w"`) with Go `1.26.12` (remediating the 5 `go1.26.11` stdlib CVEs noted in Phases 2–5). Final image size is **`20,811,749` bytes (`19.85 MiB` / `20.8 MB`)**, right inside `ADR-001`'s `15–25 MB` target.
- **Upgrading `golang.org/x/text` (`v0.14.0` -> `v0.41.0`) in `backend/go.mod`:**
  - **Rationale:** Even though the two CVEs (`CVE-2026-56851`, `CVE-2026-56852`) were uncalled indirect dependencies in `govulncheck`, `trivy image` inspects embedded Go module versions in the compiled ELF binary. Upgrading `golang.org/x/text` to `v0.41.0` brought both `trivy image` and `govulncheck` to `0` vulnerabilities.
- **Scoped `:rw` `/triggers` Directory Mount Instead of Single-File Trigger Bind Mount:**
  - **Rationale:** `statusfiles.UpdatesAdapter.TriggerRefresh` performs an atomic `os.CreateTemp` + `fsync` + `os.Rename` into the trigger file's parent directory. Mounting the scoped `/triggers` directory `:rw` (writable by UID `65532`) lets atomic writes succeed while keeping the container root filesystem `read_only: true`.
- **Optional `mockserver` Stage Inside Root `Dockerfile` (Skipped by Default Production Builds):**
  - **Rationale:** BuildKit skips stages outside the final `runtime` target's dependency graph, so `docker build .` adds zero bytes or build time to the production image while `deploy/docker-compose.dev.yml` can build `target: mockserver` directly without maintaining a second Dockerfile.
- **Preserving `0600` Trigger File Permissions During Container-Backed E2E:**
  - **Rationale:** Running the real `nonroot` (`UID 65532`) container in Playwright E2E revealed that atomic `0600` trigger files written by UID `65532` are unreadable by the devcontainer's `vscode` user (`UID 1000`). Rather than weakening production file permissions or `USER nonroot:nonroot`, `harness.ts` reads the `0600` file via `docker cp <container>:/triggers/updates-refresh.trigger -` when `EACCES` occurs, keeping strict least-privilege posture intact.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Host UID Ownership for `/triggers` in Production:** Because the production container runs as `nonroot` (`UID 65532` / `GID 65532`) and writes `0600` atomic trigger files, the Ubuntu host operator must `chown 65532:65532` (or grant write permission to UID `65532`) on `${CLOCKTOWER_TRIGGERS_HOST_DIR}` and run the systemd path watcher as `root` (default for system units) or matching UID `65532`. This is explicitly documented in `deploy/docker-compose.yml`, `deploy/.env.example`, and `context/deployment-contract.md`.
- **Provisional `TBD` Host JSON Adapters (Invariant #12):** Raw schemas for host-exported status files (`media-highlights`, `security-ips`, `backup-dr`, `service-updates`) remain behind pluggable Go decoder interfaces with provisional fixture decoders until real Ubuntu server export samples are supplied.
- **Devcontainer Go Toolchain Version (`go1.26.11`):** While the production `Dockerfile`, `ci.yml`, and `release.yml` all use Go `1.26.12`, the local devcontainer image still bundles `go1.26.11`, so local `govulncheck ./...` continues to use `GOTOOLCHAIN=go1.26.12` until the devcontainer image is next rebuilt.

---

## 4. Verification Results & Metrics

All Phase 6 verification gates were executed on `phase/6-packaging-release-hardening` (`9f9dddb`):

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Dockerfile & Compose Lint | `hadolint Dockerfile && docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q` | **PASS (exit 0)** | `0` hadolint warnings/errors; both Compose manifests valid |
| GitHub Actions Lint | `actionlint` | **PASS (exit 0)** | Both `.github/workflows/ci.yml` and `release.yml` valid |
| Production Docker Build | `docker build -t clocktower:verify .` | **PASS (exit 0)** | Final image size: **`20,811,749` B (`19.85 MiB` / `20.8 MB`)**, `nonroot:nonroot`, port `3000/tcp` |
| Offsite Dev Compose Build | `docker compose -f deploy/docker-compose.dev.yml build` | **PASS (exit 0)** | Both `deploy-clocktower` and `deploy-mockserver` stages built cleanly (`4.3s`) |
| Trivy Image Scan | `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify` | **PASS (exit 0)** | `debian 12.15`: **`0` vulns**; `/usr/local/bin/clocktower` (`gobinary`): **`0` vulns** (after upgrading `golang.org/x/text` to `v0.41.0`) |
| Non-Root UID & `/healthz` Probe | `docker run --read-only --cap-drop ALL --security-opt no-new-privileges:true clocktower:verify` + `docker top` + `curl /healthz` + `docker exec ... --healthcheck` | **PASS (exit 0)** | Live process UID/GID `65532:65532`; `/healthz` `200 {"status":"ok",...}`; `--healthcheck` exit `0`; unauth `/api/v1/me` `401`; unauth `/custom.css` `200` |
| Container-Backed Playwright E2E | `cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:verify npm run test:e2e` *(outside sandbox)* | **PASS (exit 0)** | **4/4 Chromium scenarios passed** against live `clocktower:verify` container (`4.1s`, `3.4s`, `3.3s`, `3.6s`), incl. live `services.yaml` + SVG + `custom.css` + 512 KiB cap + RBAC + atomic `/triggers` write |
| Go Vulnerability & Lint/Tests | `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./... && golangci-lint run && go test -count=1 -race ./...` | **PASS (exit 0)** | `No vulnerabilities found`; `golangci-lint` `0 issues`; all 11 testable Go packages passed with `-race` |
| Frontend Lint, Typecheck & Unit Tests | `cd frontend && npm run lint && npm run typecheck && npm run test` | **PASS (exit 0)** | ESLint + Prettier clean, `tsc --noEmit` `0` errors, **13 test files / 92 tests passed** |
| Local CI, Invariants & Repo Hygiene | `make ci-local` | **PASS (exit 0)** | `check-repo-hygiene.sh` (`5/5`: 0 secrets, 0 forbidden paths, 0 >1 MB files, 0 CRLF), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint`, `hadolint` all passed |
| Documentation Walk Test | Independent `Walk Test Auditor` subagent review + fixes | **PASS** | Updated `AGENTS.md`, `README.md`, `work/CONTEXT.md`, `context/{product-brief,design-system,deployment-contract}.md`, and `context/integrations/{CONTEXT,host-telemetry-weather}.md` |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- Verified `deploy/.env.example` is tracked/unignored while `deploy/.env` remains excluded by `.gitignore` and `.dockerignore`.
- Removed transient `test-results/`, `frontend/test-results/`, `frontend/dist/`, `frontend/.vite/`, and `frontend/coverage/`; `backend/internal/webui/dist/` retains only 0-byte `.gitkeep`.
- `git status --ignored --short` shows only `frontend/node_modules/` (standard local npm install directory).

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit, tag, or push to any remote. Review the checklist below before committing and tagging manually.

### Manual Verification Checklist
- [ ] Inspect changed and new files (`git status --short` and `git diff`).
- [ ] Optionally run `docker compose -f deploy/docker-compose.dev.yml up` locally and preview `http://127.0.0.1:3000` (with Forward Auth headers or `CLOCKTOWER_AUTH_MODE=oidc`).
- [ ] Confirm `work/tasks/TASK-008-packaging-release-hardening.md`, `work/phase-log.md`, and this report accurately capture Phase 6 deliverables and metrics.
- [ ] After merging `phase/6-packaging-release-hardening` into `main`, create and push a semver tag (e.g. `v0.1.0`) to trigger `.github/workflows/release.yml` GHCR publishing.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
make ci-local
git add AGENTS.md README.md Dockerfile Makefile .github/workflows/ backend/go.mod backend/go.sum context/ deploy/ frontend/playwright.config.ts frontend/e2e/ work/
git commit -m "feat(phase-6): add distroless packaging, Compose manifests, release CI, and container E2E"
git push -u origin phase/6-packaging-release-hardening

# After merging PR into main, cut initial release tag to publish to GHCR:
# git checkout main && git pull --ff-only
# git tag -a v0.1.0 -m "Clocktower v0.1.0"
# git push origin v0.1.0
```
