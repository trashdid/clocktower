# TASK-003: Integration Contracts, OpenAPI 3.1, CSS Contract, Fixtures & CI (Phase 1)

- **Status:** Done
- **Owner:** AI Agent (Coordinator + Parallel Workers)
- **Related ADRs:** ADR-001, ADR-002

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/invariants.md`
- `context/product-brief.md`
- `context/design-system.md`
- `context/deployment-contract.md`
- `context/integrations/CONTEXT.md`
- `context/integrations/_template.md`
- `fixtures/CONTEXT.md`

## Scope

- **In scope (branch `phase/1-contracts-fixtures-ci`):**
  - Author integration contracts in `context/integrations/{authentik,docker-socket-proxy,media-highlights,host-telemetry-weather,security-ips,backup-dr,service-updates,service-catalog}.md` and update `context/integrations/CONTEXT.md`.
    - Standardize on **YAML (`services.yaml`)** as the service catalog configuration format in `service-catalog.md`.
    - Explicitly mark raw host-exported JSON input schemas as **`TBD`** behind pluggable adapters for **Media Highlights**, **Security/IPS**, **Backup/DR**, and **Service Updates** (Invariant #12).
  - Update `context/design-system.md`, `context/deployment-contract.md`, and `context/product-brief.md` to specify the **Clocktower Default** theme (`data-ct-theme="default"`), stable `--ct-*` CSS custom properties and `data-ct-*` DOM hooks, and runtime CSS override support via a **single optional read-only `custom.css` file** (`CLOCKTOWER_CUSTOM_CSS_PATH`, served at `GET /custom.css` with a 512 KiB size cap).
  - Create canonical OpenAPI 3.1 spec `api/openapi.yaml` defining `/healthz`, `/api/v1/me`, `/api/v1/services`, `/api/v1/telemetry`, `/api/v1/weather`, `/api/v1/media/highlights`, `/api/v1/admin/{security,backups,updates,shortcuts}`, `POST /api/v1/admin/updates/refresh`, `/icons/{filename}`, `/custom.css`, and explicit `401`/`403` error schemas.
  - Populate sanitized `fixtures/`: 25-service `services.yaml` (*Media*, *Cloud & Storage*, 16-app *ArtCraft Creative Suite*), sample SVG icons, sample alternate-theme `fixtures/custom.css`, mock Authentik/Docker/OpenMeteo payloads, plus happy-path and degraded/stale/missing host-status fixtures exercising the pluggable adapters; update `fixtures/CONTEXT.md`.
  - Create root `Makefile`, `scripts/check-invariants.sh`, and `.github/workflows/ci.yml` (hygiene, secret scan, `actionlint`, OpenAPI validation, conditional Go/Frontend/Docker jobs).
  - Produce `work/reports/PHASE-1-report.md` and update `work/phase-log.md`.
- **Out of scope:**
  - Backend Go module implementation (Phase 2/3) and frontend React implementation (Phase 4/5).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Definition of Done

- [x] All 8 integration contracts in `context/integrations/` created and registered; `services.yaml` (YAML) specified as catalog format and raw host-exported JSON input schemas marked `TBD` behind pluggable adapters for Media Highlights, Security/IPS, Backup/DR, and Service Updates.
- [x] `context/design-system.md`, `context/deployment-contract.md`, and `context/product-brief.md` specify the Clocktower Default theme (`--ct-*` tokens, `data-ct-*` hooks, `data-ct-theme="default"`) and single optional `:ro` `custom.css` override (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, 512 KiB cap).
- [x] `api/openapi.yaml` passes `oapi-codegen` validation cleanly.
- [x] `fixtures/` includes sanitized `services.yaml`, SVG icons, `fixtures/custom.css`, and happy + degraded adapter payloads.
- [x] `Makefile`, `scripts/check-invariants.sh`, and `.github/workflows/ci.yml` pass `actionlint`, invariant checks, and repo hygiene.
- [x] `work/reports/PHASE-1-report.md` written and `work/phase-log.md` updated.

## Verification Check (Quality Gate)

- **Check type:** Automated Script & Schema Validation
- **How to verify:** Run `oapi-codegen` validation dry-run on `api/openapi.yaml`, `actionlint`, `bash scripts/check-invariants.sh`, and `bash scripts/check-repo-hygiene.sh`, all exiting `0`.
