# Phase 12 Report — App Widget Recipes, Companion Exporters & Release Hardening Audit

- **Phase:** 12 (`phase/12-widget-recipes-exporters-and-release-audit`)
- **Task Brief:** `work/tasks/TASK-013-widget-recipes-exporters-and-release-audit.md`
- **Date:** 2027-01-02
- **Base Commit:** `63bc074` (`HEAD -> main` — `Merge pull request #16 from trashdid/phase/11-generalized-actions-and-extended-telemetry`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

- **Decoupled `docs/recipes/` Suite (excluded from Docker build context via `.dockerignore` `docs/`):**
  - `docs/recipes/README.md` — Index of all HTTP presets, companion per-user exporters, host telemetry-extra exporter, and systemd trigger unit templates, documenting `ADR-005` security tiers and `ADR-008` Home/Apps placement mapping.
  - **P0 HTTP `services.yaml` presets (`docs/recipes/http-presets/`):**
    - `paperless-ngx.yaml` — Inbox micro-badge + Total Docs KPI (no upload proxy per `ADR-005`).
    - `immich.yaml` — Library statistics + `admin_only: true` ML/transcode job queue.
    - `jellyfin-now-playing.yaml` — Active `/Sessions` streams (`list` template).
    - `dispatcharr.yaml` — Live TV streams/tuners (`stat-badges` template).
    - `romm.yaml` — Platforms, ROM count, and total library size (`format: "bytes"`).
  - **Companion per-user file-backed exporters (`docs/recipes/exporters/`, atomic `mktemp` + `chmod` + `sync` + `mv -f`):**
    - `jellyfin-continue-watching.sh` — Per-user Continue Watching / Up Next with username mapping & media refs (`media-row`).
    - `firefly-iii.sh` — Per-user personal finance snapshot (`kv`, paired with `sensitive: true`).
    - `immich-memories.sh` — Per-user Immich "On This Day" memories (`media-row`).
    - `seafile-quota.sh` — Per-user Seafile storage quota (`progress`).
    - `romm-recently-played.sh` — Per-user RomM recently played games (`media-row`).
    - `custom-app-template.sh` — Generic custom-app starter covering bespoke apps such as Rankd.
    - `systemd-and-compose.md` — Matching `services.yaml` snippets, systemd `.service`/`.timer` templates, and optional sidecar Compose snippet.
  - **Host ops templates (`docs/recipes/host-ops/`):**
    - `export-telemetry-extra.sh` — Host-side `smartctl` + `intel_gpu_top` (+ i915/xe hwmon temp fallback) exporter matching `backend/internal/telemetry/extra.go` (`collectedAt`, `smartDisks[]`, `gpu`).
    - `clocktower-telemetry-extra.service` & `clocktower-telemetry-extra.timer` — 2-minute host timer.
    - `clocktower-trigger@.path` & `clocktower-trigger@.service` — Parameterized systemd watcher for `/triggers/%i.trigger` (`ADR-007`).
    - `README.md` — Host installation guide, UID `65532` permissions, and burst-polling behavior.
  - All 7 shell scripts marked `0755`, verified with LF line endings, and validated with `bash -n`.
- **Repository Walk Test & Documentation Alignment:**
  - `AGENTS.md` — Updated `Current stage` to `v0.6.0`-ready (Phases 0–12, all `ADR-001`–`ADR-008` Accepted, incl. `v0.5.1` preferences), added `docs/recipes/README.md` routing entry and `docs/` tree entry, updated `reports/` to `PHASE-0..12-report.md` (kept lean at 78 lines).
  - `README.md` — Updated `/triggers` mount row for `CLOCKTOWER_TRIGGERS_DIR` (`ADR-007`), linked `docs/recipes/README.md`, and updated `ADR-001`–`ADR-008` reference.
  - `context/product-brief.md` — Aligned preferences wording with `v0.5.1` (`GET`/`PATCH /api/v1/preferences`, `CLOCKTOWER_PREFS_DIR`, optional `/data:rw`) and removed duplicate `Smart Polling` bullet.
  - `context/integrations/host-telemetry-weather.md` — Cross-referenced `docs/recipes/host-ops/export-telemetry-extra.sh` while retaining the `TBD` live-server schema note.
  - `work/CONTEXT.md`, `work/phase-log.md`, and `work/tasks/TASK-013-widget-recipes-exporters-and-release-audit.md` (`Done`).

---

## 2. Major Decisions & Rationale

- **Zero hardcoded exporters in core:** Keeping every app preset, script, and systemd unit under `docs/recipes/` preserves Clocktower's ~21.5 MB static binary, zero-secret default posture (`type: file`), and zero-shell-execution container boundary.
- **No `.env` / `.env.*` files in `docs/recipes/`:** Keeps env var examples inline inside YAML/Markdown comments so `scripts/check-repo-hygiene.sh` Check 2 stays completely clean with zero false positives.
- **Exact `extra.go` alignment:** `export-telemetry-extra.sh` emits `collectedAt`, `smartDisks[]`, and `gpu` directly matching `backend/internal/telemetry/extra.go` so operators can enable `CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH` without modifying backend code.

---

## 3. Drawbacks, Trade-offs & Concerns

- **`shellcheck` not installed in devcontainer:** All 7 scripts passed `bash -n` syntax validation and strict LF/quoting checks; operators may optionally run `shellcheck` locally when customizing them.
- **Live-server raw schemas (`TBD`, Invariant #12):** Upstream API versions for Dispatcharr, RomM, Immich, and `smartctl`/`intel_gpu_top` vary across installations; recipes include clear adjustment notes.
- **`trivy fs .` bind-mount timeout (Phases 7–12):** Same devcontainer behavior when `frontend/node_modules` is present. Per-directory Trivy secret scans across every tracked directory and root file passed with `0` findings; clean CI checkouts omit `node_modules` during `hygiene-and-contracts`.

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Recipe Shell Syntax & LF | `bash -n docs/recipes/*/*.sh` + CRLF check | PASS | `7/7` scripts pass; LF clean (`shellcheck` not installed) |
| `.dockerignore` Audit | `grep '^docs/$' .dockerignore` + build context | PASS | `docs/` excluded; build context `681.24kB` |
| Invariants & OpenAPI | `make invariants openapi-validate actionlint hadolint` | PASS | `6/6` invariants (`10` contracts, `28` icons, `20` valid JSON fixtures, `0` hardcoded `fixtures/`) |
| Compose Validation | `docker compose -f deploy/docker-compose*.yml config -q` | PASS | Both prod and dev Compose files valid |
| Go Tests (`-race`) & Lint | `cd backend && go test -count=1 -race ./... && golangci-lint run` | PASS | `14/14` packages pass, `0 issues.` |
| Go Vuln Scan | `cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...` | PASS | `No vulnerabilities found.` |
| Frontend Lint / Typecheck / Tests | `cd frontend && npm run lint && npm run typecheck && npm run test` | PASS | ESLint/Prettier clean, `tsc --noEmit` `0` errors, `19/19` Vitest files / `156/156` tests (incl. `themeContract` `8/8`) |
| Docker Build & Size | `docker build -t clocktower:verify .` | PASS | `21,524,390` bytes (`20.53 MiB` / `21.5 MB`), `3.6s` |
| Trivy Image Scan | `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify` | PASS | `0` Debian (`12.15`) vulns, `0` Go binary vulns |
| Hardened Live Container | `docker run --read-only --cap-drop ALL --security-opt no-new-privileges:true --memory=256m --cpus=0.50` | PASS | UID/GID `65532:65532`, `/healthz` `200`, `/api/v1/me` `401`, `/custom.css` `200`, `--healthcheck` exit `0`, Mem `4.059MiB / 256MiB (1.59%)`, CPU `0.00%` |
| Container Playwright E2E | `cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:verify npm run test:e2e` | PASS | `7/7` Chromium scenarios passed (`1.7m`) |
| Hygiene & Secret Scan | Per-dir `trivy fs --scanners secret --exit-code 1` + checks 2–5 | PASS | `0` secrets across all dirs/root files; `forbidden=0`, `oversized=0`, `crlf=0`; `webui/dist/` has `.gitkeep` only |

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit, tag, or push.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Confirm `docs/recipes/` contains zero personal domains, IPs, or secrets.
- [ ] Confirm `work/phase-log.md`, `work/CONTEXT.md`, `AGENTS.md`, `README.md`, and this report match repository state.

### Suggested Git Commands & Release Checklist (Human Execution Only)

```bash
git checkout -b phase/12-widget-recipes-exporters-and-release-audit
git status --short
git add -A
git commit -m "docs(recipes): add decoupled widget presets, exporters, host ops units, and v0.6.0 audit"
git push -u origin phase/12-widget-recipes-exporters-and-release-audit
```

After CI passes and the PR is merged to `main`:

```bash
git checkout main
git pull --ff-only origin main
git tag -a v0.6.0 -m "Clocktower v0.6.0"
git push origin v0.6.0
```
