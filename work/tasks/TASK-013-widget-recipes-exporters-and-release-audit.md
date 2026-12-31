# TASK-013: App Widget Recipes, Companion Exporters & Release Hardening Audit (Phase 12)

- **Status:** Planned
- **Owner:** Human / AI Agent
- **Related ADRs:** ADR-005, ADR-006, ADR-007, ADR-008
- **Branch & Release Target:** `phase/12-widget-recipes-exporters-and-release-audit` (off `main` after Phase 11 `TASK-012`; PR -> `main`; human tags **`v0.6.0`** after release hardening audit)

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/invariants.md`
- `context/deployment-contract.md`
- `context/integrations/widgets.md`
- `context/integrations/admin-actions.md`
- `context/integrations/host-telemetry-weather.md`
- `work/decisions/ADR-005-pluggable-widget-engine-and-media-proxy.md`
- `work/decisions/ADR-007-generalized-triggers-and-extended-telemetry.md`
- `work/decisions/ADR-008-slim-tower-rail-home-apps-split-and-ui-primitives.md`

## Scope

- **In scope (branch `phase/12-widget-recipes-exporters-and-release-audit`):**
  - Create `docs/recipes/` (decoupled from the Go binary and confirmed excluded via `.dockerignore`) containing sanitized, copy-paste-ready guides and templates using placeholder domains (e.g., `home.example.test`, never personal domains or secrets), targeting the `ADR-008` Home widget canvas (and `service-card` micro-badges on `/apps`):
    - **P0 HTTP `services.yaml` presets:** Paperless-ngx (Inbox + Total Docs; no upload proxy), Immich (Library stats + Admin ML/transcode job queue), Jellyfin Now Playing (`/Sessions`), Dispatcharr (Live TV streams/tuners), and RomM (Library stats).
    - **Companion per-user file-backed exporter scripts + sample systemd timers / sidecar Compose snippets** (atomic temp-file + `rename` writes to `/status/widgets/<id>/<username>.json`): Jellyfin Continue Watching / Up Next (with username mapping + media refs), Firefly III personal finance (`sensitive: true`), Immich "On This Day" memories, Seafile storage quota, RomM recently played, and a generic custom-app template (covering bespoke apps such as Rankd).
    - **Host telemetry extra exporter template** (`smartctl` + Intel iGPU/QSV -> atomic `/status/telemetry-extra.json`) and **systemd `.path`/`.service` unit templates** for generalized `/triggers/*.trigger` admin actions.
  - Perform full release hardening audit:
    - Verify `.dockerignore` excludes `docs/recipes/` and no exporter scripts or secrets enter the build context.
    - Run `hadolint Dockerfile`, `actionlint`, `docker build -t clocktower:verify .` (target ~20–25 MB), and `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify`.
    - Run live container verification under `--read-only --cap-drop ALL --security-opt no-new-privileges:true --memory=256m --cpus=0.50` confirming UID `65532`, unauthenticated `GET /healthz`, widget media proxy LRU memory bounds, and container-backed Playwright E2E (`CLOCKTOWER_E2E_IMAGE=clocktower:verify`) covering the full `v0.6.0` `Home` / `Apps` / `System & Ops` shell across `1440×900`, `1256×900`, and `390×844`.
  - Execute a full repository **Walk Test** across `AGENTS.md`, `README.md`, `context/`, `deploy/`, `docs/recipes/`, and `work/`.
- **Out of scope:**
  - Hardcoding any app exporter into the Clocktower Go binary.
  - Deploying directly to production servers or executing `git commit`, `git push`, or `git tag` (human-only).

## Documentation & Contract Updates

- [ ] Add `docs/recipes/README.md` indexing all HTTP presets, companion exporters, telemetry-extra exporter, and systemd trigger unit templates.
- [ ] Link `docs/recipes/` from `README.md` and `AGENTS.md` (if needed as a top-level docs reference).
- [ ] Verify all integration contracts (`context/integrations/*`), `context/deployment-contract.md`, `context/design-system.md`, and `context/product-brief.md` match the final implementation cleanly.
- [ ] Update `work/CONTEXT.md`, `work/phase-log.md`, and write `work/reports/PHASE-12-report.md`.

## Definition of Done

- [ ] `docs/recipes/` covers every high-value app preset, per-user exporter pattern, telemetry-extra exporter, and systemd trigger unit template with atomic writes and zero secrets/personal domains.
- [ ] `hadolint`, `actionlint`, `docker build`, and `trivy image --exit-code 1 --severity HIGH,CRITICAL` all pass with image size staying lean (~20–25 MB).
- [ ] Container runs cleanly within `256 MB` RAM / `0.50` CPU under `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, UID `65532`.
- [ ] Container-backed Playwright E2E (`CLOCKTOWER_E2E_IMAGE=clocktower:verify`), `make ci-local`, and repository Walk Test all pass.

## Verification Check (Quality Gate)

- **Check type:** Container Build, Security Scan, Container E2E, Hygiene & Walk Test
- **How to verify:** Run `hadolint Dockerfile && actionlint`, `docker build -t clocktower:verify .`, `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify`, `cd frontend && CLOCKTOWER_E2E_IMAGE=clocktower:verify npm run test:e2e`, `make ci-local`, and full repository Walk Test.
