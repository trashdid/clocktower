# TASK-008: Single-Container Distroless Packaging, Compose, Release CI & Final Audit (Phase 6)

- **Status:** Done
- **Owner:** AI Agent (Coordinator + Parallel Workers)
- **Related ADRs:** ADR-001, ADR-002, ADR-003, ADR-004

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/invariants.md`
- `context/deployment-contract.md`
- `context/design-system.md`
- `work/decisions/ADR-001-tech-stack-and-packaging.md`
- `work/decisions/ADR-002-telemetry-and-data-sources.md`

## Scope

- **In scope (branch `phase/6-packaging-release-hardening`):**
  - Create multi-stage `Dockerfile` (`node` frontend build -> `golang` `CGO_ENABLED=0` embedding `frontend/dist` -> `gcr.io/distroless/static-debian12:nonroot`, port `3000`, `HEALTHCHECK` invoking `clocktower --healthcheck`).
  - Create `deploy/docker-compose.yml` (external `proxy-tier` & `docker-proxynet`, zero host ports, `:ro` **`services.yaml` (YAML)** catalog mount, `:ro` icons mount, `:ro` status JSON directory for pluggable **`TBD`** host-exported adapters covering Media Highlights, Security/IPS, Backup/DR, and Service Updates, optional `:ro` `/mnt/storage/.stats` and thermal/NIC sysfs mounts, optional `:ro` single-file **`custom.css`** mount via `CLOCKTOWER_CUSTOM_CSS_PATH` overriding the **Clocktower Default** theme at `GET /custom.css` with 512 KiB cap, and scoped `:rw` update trigger mount), `deploy/docker-compose.dev.yml`, and `deploy/.env.example`.
  - Finalize `context/deployment-contract.md` with exact container paths and env vars.
  - Complete `.github/workflows/ci.yml` (hygiene, lint, OpenAPI drift, Go/TS/RBAC tests, Docker build, `hadolint`, `trivy image`, container-backed Playwright E2E) and `.github/workflows/release.yml` (tagged `v*.*.*` GHCR publish gated on Trivy).
  - Run full container verification (`hadolint`, `trivy image`, non-root UID, image size ~15–25 MB target, unauthenticated `/healthz`, container Playwright E2E including live `services.yaml` + SVG + `custom.css` swap), `check-invariants.sh`, `check-repo-hygiene.sh`, and documentation **Walk Test**.
  - Produce `work/reports/PHASE-6-report.md` and finalize `work/phase-log.md`.
- **Out of scope:**
  - Deploying directly to the production Ubuntu host or executing `git commit`, `git push`, or `git tag` (human-only).

## Definition of Done

- [x] Multi-stage `Dockerfile` builds cleanly onto `gcr.io/distroless/static-debian12:nonroot`, passes `hadolint` and `trivy image --exit-code 1 --severity HIGH,CRITICAL`, runs as non-root UID, and exposes unauthenticated `/healthz`.
- [x] `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, and `context/deployment-contract.md` document `:ro` `services.yaml` (YAML), `:ro` status JSONs (`TBD` schemas behind pluggable adapters), and optional single-file `:ro` `custom.css` (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, 512 KiB cap) over the Clocktower Default theme.
- [x] `.github/workflows/ci.yml` and `.github/workflows/release.yml` pass `actionlint`.
- [x] Container-backed Playwright E2E (including live `services.yaml`, icon, and `custom.css` override reload), `check-invariants.sh`, `check-repo-hygiene.sh`, and Walk Test all pass.
- [x] `work/reports/PHASE-6-report.md` written and `work/phase-log.md` finalized.

## Verification Check (Quality Gate)

- **Check type:** Container Build, Security Scan, Container E2E, Hygiene & Walk Test
- **How to verify:** Run `hadolint Dockerfile && actionlint`, `docker build -t clocktower:verify .`, `trivy image --exit-code 1 --severity HIGH,CRITICAL clocktower:verify`, container-backed Playwright E2E + live mount reload checks, and `bash scripts/check-invariants.sh && bash scripts/check-repo-hygiene.sh`.
