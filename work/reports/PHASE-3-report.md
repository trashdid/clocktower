# Phase 3 Report — Backend Integrations, Mockserver & Smoke Verification

- **Phase:** 3 (`phase/3-backend-integrations`)
- **Task Brief:** `work/tasks/TASK-005-backend-integrations.md`
- **Date:** 2026-12-28
- **Base Commit:** `d754fda` (`HEAD -> phase/3-backend-integrations, origin/phase/3-backend-integrations, origin/main, origin/HEAD, main` — `Merge pull request #2 from trashdid/phase/2-backend-core-rbac`)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

Phase 3 implemented all live backend data integrations, pluggable `TBD` host-export adapters, local `ADR-003` mockserver, binary wiring, and automated end-to-end smoke verification across five coordinated milestones (plus Gate 2 Challenger regression tests and hardening fixes):

- **Milestone 1 — Docker Socket Proxy Health (`backend/internal/dockerhealth/`):**
  - `dockerhealth.go` (`315` lines) & `dockerhealth_test.go` (`518` lines) — Implemented `adapters.ContainerHealthProvider` querying read-only `docker-socket-proxy` (`GET /containers/json?all=true`) with bounded `3s` HTTP client timeout, `4 MiB` response cap, leading `/` name stripping, status normalization (`healthy`, `unhealthy`, `running`, `exited`, `unknown`, `none` without outbound call when unlinked), `sync.RWMutex` + singleflight request coalescing, and short negative-cache backoff (`min(CacheTTL, 2s)`) on upstream failures while avoiding negative-caching caller `context.Canceled` errors.
  - `challenger_regression_test.go` (`224` lines) — Gate 2 regression suite exercising singleflight waiter cancellation, leader-cancellation retry coalescing, and channel-synchronized context-cancellation verification (`StatusForContextCancellationNotNegativeCached`).
- **Milestone 2 — Host Telemetry & OpenMeteo Weather (`backend/internal/telemetry/`):**
  - `telemetry.go` (`958` lines) & `telemetry_test.go` (`565` lines) — Implemented `adapters.TelemetryProvider` (`ADR-002`) performing direct container reads of `/proc/stat` (delta CPU%), `/proc/meminfo` (`MemAvailable` with `MemFree + Buffers + Cached` fallback), `/proc/uptime`, `syscall.Statfs` (`/` and `/mnt/storage` with `Frsize` fallback and `MaxInt64` overflow guards), `:ro` sysfs thermal zones + `/sys/class/hwmon` fallback (`cool` `< 60.0°C`, `warm` `60.0–77.9°C`, `hot` `>= 78.0°C`), and `:ro` NIC byte-counter throughput deltas (`/host/net-stats` direct or per-interface aggregation excluding `lo`), plus optional `CLOCKTOWER_TELEMETRY_JSON_PATH` fallback (`fixtures/telemetry/host-metrics.json` compatibility accepting `path` and deriving `FreeBytes`).
  - `weather.go` (`327` lines) & `weather_test.go` (`321` lines) — Implemented `adapters.WeatherProvider` for OpenMeteo (`/v1/forecast`) with `15m` default TTL cache, WMO code label mapping, unconfigured-coordinate `missing` state without outbound requests, and stale-on-upstream-error fallback (`SourceStateStale` when cached data exists, `SourceStateError` otherwise).
  - `challenger_regression_test.go` (`314` lines) — Gate 2 boundary tests covering zero-delta `/proc/stat`, `meminfo` fallbacks, `statvfs` `Frsize == 0` / `MaxInt64` overflow boundaries, and `NaN`/`±Inf`/negative sanitization.
- **Milestone 3 — Pluggable `TBD` Host-Export Status Adapters (`backend/internal/statusfiles/`):**
  - `statusfiles.go` (`208` lines) — Defined pluggable `MediaHighlightsDecoder`, `SecurityDecoder`, `BackupDecoder`, and `UpdatesDecoder` interfaces (explicitly preserving `TBD` raw host-exported JSON boundaries per Invariant #12), regular-file checks, and `4 MiB` capped reads.
  - `media.go` (`332` lines) — Per-user `MediaHighlightsAdapter` enforcing strict username sanitization (`^[a-zA-Z0-9._-]+$`), `filepath.EvalSymlinks` + `filepath.Rel` containment, `os.OpenInRoot` regular-file opening, payload username mismatch rejection, configurable `StatsURL`/`WrappedURL`, and staleness evaluation without leaking host paths.
  - `security.go` (`253` lines) — Admin-only `SecurityAdapter` mapping provisional Fail2Ban/CrowdSec/GeoIP2 exports, computing `low`/`elevated`/`high`/`unknown` threat levels, and degrading cleanly on missing/malformed files (`security-malformed.json`).
  - `backups.go` (`263` lines) — Admin-only `BackupAdapter` mapping provisional Restic repository/verify status exports, prioritizing error detection (`error` > `stale` > `ok`), and emitting non-nil empty slices on fallback.
  - `updates.go` (`314` lines) — Admin-only `UpdatesAdapter` reading pending update reports and implementing `TriggerRefresh` with `sync.Mutex`-guarded cooldown (`429 cooldown_active`) and atomic `0o600` temp-file write + `fsync` + `close` + `os.Rename` (`202 Accepted` on success; `500` without advancing cooldown on failure).
  - `statusfiles_test.go` (`691` lines) & `challenger_regression_test.go` (`248` lines) — Coverage against `fixtures/status/**`, custom decoder injection, FIFO non-regular-file rejection, dangling symlink/encoded traversal rejection, and concurrent cooldown races.
- **Milestone 4 — `ADR-003` Local Mockserver (`backend/cmd/mockserver/`):**
  - `main.go` (`761` lines) — Local mockserver configurable exclusively via flags/env vars (zero `fixtures/` literals per Check `[6/6]`): serves `/healthz`, ephemeral RSA-2048 OIDC IdP (`/.well-known/openid-configuration`, `/jwks`, `/authorize`, `/token` with single-use codes and `S256` PKCE verification, `/userinfo`, `/end-session`), Docker proxy (`/containers/json`), and OpenMeteo (`/v1/forecast`).
  - `main_test.go` (`855` lines) & `challenger_regression_test.go` (`192` lines) — Unit tests and Gate 2 Challenger security regressions (burning auth codes on failed PKCE verification, rejecting protocol-relative/backslash/control-character open redirects in `/authorize` and `/end-session`).
- **Milestone 5 — Production Wiring, Smoke Check & Documentation:**
  - `backend/cmd/clocktower/main.go` (`243` lines) & `main_test.go` (`663` lines) — Replaced all 7 `adapters.Stub*` usages in `buildRouter(cfg, logger)` with live Phase 3 providers while keeping `server.withDefaults` stub-safe for unit tests, and added `TestBuildRouterLiveIntegrations` and `TestBuildRouterDegradedGraceful`.
  - `scripts/smoke-phase3.sh` (`435` lines, `0755`, LF) — End-to-end automated smoke harness building temporary binaries in `mktemp -d` (deleted on `EXIT`), rewriting fixture status timestamps to current UTC for date independence, and verifying both `forward_auth` (happy + degraded) and native `oidc` PKCE login flows for `bob` and `alice`.
  - `work/tasks/TASK-005-backend-integrations.md`, `work/reports/PHASE-3-report.md`, and `work/phase-log.md` — Aligned mockserver scope with `ADR-003`, recorded Phase 3 deliverables/metrics, and marked `TASK-005` `Done`.

---

## 2. Major Decisions & Rationale

- **Singleflight Coalescing + Short Negative Cache in `dockerhealth`:**
  - **Rationale:** `catalog.FilterForUser` queries `StatusFor` per visible service (up to 25 times per `/api/v1/services` request). Request coalescing prevents concurrent upstream stampedes, and caching upstream failures for `min(CacheTTL, 2s)` guarantees an unreachable `docker-proxy` degrades once rather than stalling 25 sequential 3s timeouts (`75s > 30s` `WriteTimeout`), while `context.Canceled` avoids poisoning the cache for healthy callers.
- **Strict `NaN`/`±Inf`/Overflow Guards & `host-metrics.json` Compatibility in `telemetry`:**
  - **Rationale:** Go's `json.Marshal` fails on `NaN`/`±Inf`, and `syscall.Statfs_t` fields can encounter `Frsize == 0` or large `uint64` counts. Clamping/filtering all floats, checking `uint64 -> int64` bounds (`gosec` `G115`), supporting `MemFree + Buffers + Cached` fallback, and accepting `path` + deriving `FreeBytes` in `TelemetryJSONPath` ensures both Linux mounts and offsite `host-metrics.json` produce valid OpenAPI responses.
- **Pluggable `TBD` Decoder Interfaces (Invariant #12) & Atomic `0o600` Trigger Writes in `statusfiles`:**
  - **Rationale:** Isolating raw host-exported JSON parsing behind `MediaHighlightsDecoder`, `SecurityDecoder`, `BackupDecoder`, and `UpdatesDecoder` keeps `fixtures/status/**` shapes strictly provisional without locking Clocktower to unconfirmed host exporter schemas. Using `os.CreateTemp` (`0o600`) + explicit `Write`/`Sync`/`Close` error checks before `os.Rename`, and advancing `hasTriggered`/`lastTriggerAt` only after rename succeeds, preserves cooldown accuracy and atomicity without `gosec` `G302` issues.
- **Ephemeral In-Memory RSA-2048 Key & Zero `fixtures/` Literals in `cmd/mockserver` (`ADR-003`):**
  - **Rationale:** Generating an ephemeral RSA-2048 key at startup avoids committing PEM keys (satisfying Trivy/hygiene checks), and requiring explicit `--auth-dir` / `--docker-containers` / `--weather-file` flags/env vars keeps `backend/` completely free of hardcoded `fixtures/` literals (`check-invariants.sh` Check `[6/6]`).

---

## 3. Drawbacks, Trade-offs & Concerns

- **Container Go Stdlib Patch Level (`go1.26.11` vs `go1.26.12`):** Because the devcontainer still bundles `go1.26.11 linux/amd64`, `govulncheck ./...` must be invoked with `GOTOOLCHAIN=go1.26.12` (and network access to `vuln.go.dev`) to pass cleanly with `0` affected vulnerabilities (`2` uncalled vulnerabilities exist in indirect `go.mod` module requirements). Updating the devcontainer and Phase 6 `Dockerfile` Go base image to `go1.26.12+` remains an action item.
- **NIC Throughput Mount Expectation (`/host/net-stats` vs `/sys/class/net` Symlinks):** `readNetBytes` supports direct `rx_bytes`/`tx_bytes` files or real per-interface directories under `CLOCKTOWER_NET_STATS_PATH` (`<iface>/statistics/{rx,tx}_bytes` or `<iface>/{rx,tx}_bytes`), intentionally using `os.ReadDir` directory entries (`entry.IsDir()`). Mounting raw host `/sys/class/net` directly (where entries are symlinks) would require `os.Stat` resolution or mounting a specific `/sys/class/net/<iface>/statistics` directory at `/host/net-stats` per `context/deployment-contract.md`.
- **Provisional Host-Exported JSON Shapes (`TBD` per Invariant #12):** Raw schemas for Media Highlights, Security & IPS, Backup & DR, and Service Updates remain provisional behind `Provisional*Decoder` implementations until real Ubuntu server export samples are provided.
- **Frontend UI Stubbed Until Phase 4/5:** `backend/internal/webui/dist/` still contains only `dist/.gitkeep`; `make build` skips frontend bundling until `frontend/package.json` is introduced in Phase 4 (`TASK-006`).

---

## 4. Verification Results & Metrics

All Phase 3 verification gates were executed on `phase/3-backend-integrations` (`backend/` + `scripts/smoke-phase3.sh` totaling `17,826` lines / `584,540` bytes across `49` files):

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| OpenAPI Go Codegen | `make codegen-go && git diff --exit-code backend/internal/api/openapi.gen.go` | **PASS (exit 0)** | Zero diff on `openapi.gen.go` (`1,118` lines, `39,295` B) |
| Go Tests (`-race -cover`) | `(cd backend && go test -count=1 -race -cover ./...)` | **PASS (exit 0)** | All 11 testable packages passed (`>= 80.0%` coverage each, 0 races); targeted `-race` rerun on Phase 3 packages also passed |
| Go Linter | `(cd backend && golangci-lint run)` | **PASS (exit 0)** | `golangci-lint` v2: `0 issues.` across all non-generated packages |
| Vulnerability Scan | `(cd backend && GOTOOLCHAIN=go1.26.12 govulncheck ./...)` | **PASS (exit 0)** | Ran outside network sandbox; `0` vulnerabilities affecting Clocktower (`2` uncalled module vulns) |
| Phase 3 Smoke Script | `bash scripts/smoke-phase3.sh` | **PASS (exit 0)** | `forward_auth` (happy + degraded) & native `oidc` PKCE flows (`bob` & `alice`) passed; temp dir removed on exit |
| Build Check | `make build` | **PASS (exit 0)** | `go build ./...` passed; frontend skipped (`frontend/package.json` not present yet) |
| Full Local CI Suite | `make ci-local` | **PASS (exit 0)** | `check-repo-hygiene.sh` (`5/5`), `check-invariants.sh` (`6/6`), `oapi-codegen`, `actionlint` all passed |
| Repo Hygiene | `bash scripts/check-repo-hygiene.sh` | **PASS (exit 0)** | Trivy: 0 secrets; 0 forbidden paths; 0 files > 1 MiB; 0 CRLF findings; 0 ignored paths in workspace |
| Invariants Check | `bash scripts/check-invariants.sh` | **PASS (exit 0)** | `[1/6]`..`[6/6]` passed; zero hardcoded `fixtures/` default paths in `backend/` non-test source |

### Per-Package Test Coverage (`go test -count=1 -race -cover ./...`)

| Package | Duration | Statement Coverage |
| :--- | :---: | :---: |
| `github.com/clocktower/clocktower/cmd/clocktower` | `1.213s` | `80.0%` |
| `github.com/clocktower/clocktower/cmd/mockserver` | `2.388s` | `87.6%` |
| `github.com/clocktower/clocktower/internal/adapters` | `1.057s` | `100.0%` |
| `github.com/clocktower/clocktower/internal/api` | — | `0.0%` *(generated)* |
| `github.com/clocktower/clocktower/internal/auth` | `1.386s` | `80.2%` |
| `github.com/clocktower/clocktower/internal/catalog` | `1.208s` | `87.0%` |
| `github.com/clocktower/clocktower/internal/config` | `1.030s` | `91.5%` |
| `github.com/clocktower/clocktower/internal/dockerhealth` | `1.314s` | `84.6%` |
| `github.com/clocktower/clocktower/internal/server` | `3.382s` | `90.7%` |
| `github.com/clocktower/clocktower/internal/statusfiles` | `1.109s` | `84.2%` |
| `github.com/clocktower/clocktower/internal/telemetry` | `1.312s` | `91.3%` |
| `github.com/clocktower/clocktower/internal/webui` | `1.087s` | `80.4%` |

**Hygiene & `.gitignore` / `.dockerignore` Observations:**
- `scripts/smoke-phase3.sh` builds temporary binaries inside `mktemp -d` and cleans up via `EXIT` trap; `git status --ignored --short` confirmed zero leftover binaries, trigger files, or ignored artifacts in the workspace.
- All modified and newly created `.go`, `.sh`, and `.md` files use strict LF line endings, zero `.pem`/`.key` files exist, and `backend/internal/webui/dist/` contains only `.gitkeep`.

---

## 5. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed and new files (`git status --short` and `git diff`).
- [ ] Review `backend/internal/dockerhealth/`, `backend/internal/telemetry/`, `backend/internal/statusfiles/`, `backend/cmd/mockserver/`, `backend/cmd/clocktower/main.go`, and `scripts/smoke-phase3.sh`.
- [ ] Optionally re-run `bash scripts/smoke-phase3.sh` and `make ci-local` to observe end-to-end `forward_auth` + `oidc` mock flows locally.
- [ ] Confirm `work/phase-log.md`, `work/tasks/TASK-005-backend-integrations.md`, and this report accurately reflect Phase 3 outcomes.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
make ci-local
git add backend scripts/smoke-phase3.sh work
git commit -m "feat(phase-3): implement dockerhealth, telemetry, statusfiles, mockserver, and smoke suite"
git push -u origin phase/3-backend-integrations

# When ready to begin Phase 4:
git checkout -b phase/4-frontend-core-ui
```
