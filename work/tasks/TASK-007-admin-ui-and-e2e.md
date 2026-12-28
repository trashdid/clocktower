# TASK-007: Admin Observability UI & Playwright E2E + RBAC + Theme Override Suite (Phase 5)

- **Status:** Planned
- **Owner:** AI Agent (Coordinator + Parallel Workers)
- **Related ADRs:** ADR-001, ADR-002

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/invariants.md`
- `context/product-brief.md`
- `context/design-system.md`
- `api/openapi.yaml`
- `fixtures/CONTEXT.md`

## Scope

- **In scope (branch `phase/5-admin-ui-and-e2e`):**
  - Implement Admin UI (`frontend/src/components/`):
    - Progressive-disclosure summary pills and external admin tool shortcuts (metrics dashboard, live container logs) rendered strictly when `me.isAdmin` is true.
    - Accessible Radix Dialog detail modals styled with `--ct-*` tokens and `data-ct-*` hooks (inheriting runtime `custom.css` overrides from the default **"The Purple Claw"** theme) for **Security & IPS**, **Backup & DR**, and **Service Updates** (backed by backend pluggable adapters whose raw host JSON schemas are marked **`TBD`**), including the on-demand **Refresh Now** trigger button (`POST /api/v1/admin/updates/refresh`).
    - Vitest tests proving zero admin DOM elements and zero `/api/v1/admin/*` network requests for standard/non-admin users.
  - Build Playwright E2E suite (`frontend/e2e/`) using preinstalled Chromium (`/ms-playwright`) against the compiled Go server + embedded SPA + `mockserver` covering:
    1. **Admin Persona:** Hero, telemetry, media strip, collapsible *ArtCraft* group, `Cmd/Ctrl+K` palette, all 3 admin modals, **Refresh Now** writes trigger file.
    2. **Standard / Restricted Persona:** Server-side RBAC filtering of `services.yaml` (YAML), zero admin DOM/network requests, direct `/api/v1/admin/*` returns `403`.
    3. **Degraded State Persona:** Unreachable upstreams, missing per-user media JSON, stale backup JSON -> graceful UI fallbacks with zero uncaught console errors.
    4. **Zero-Rebuild Extensibility & Custom CSS Override:** Live-edit mounted `services.yaml`, add a new SVG icon, AND swap mounted `:ro` `custom.css` (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, 512 KiB cap) -> reload -> confirm new service, icon, and computed CSS theme override appear immediately with zero rebuild.
  - Produce `work/reports/PHASE-5-report.md` and update `work/phase-log.md`.
- **Out of scope:**
  - Production `Dockerfile`, `deploy/docker-compose.yml`, and GHCR release workflow (Phase 6).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Definition of Done

- [ ] Admin summary pills, shortcuts, and `--ct-*`-tokenized Radix Dialog modals implemented for Security/IPS, Backup/DR, and Service Updates (`TBD` adapter-backed models), with **Refresh Now** trigger working end-to-end.
- [ ] Non-admin Vitest tests verify zero admin DOM nodes and zero admin API requests.
- [ ] Playwright E2E suite passes all 4 scenarios (Admin, Standard/Restricted RBAC on `services.yaml`, Degraded states, and live zero-rebuild `services.yaml` + icon + `:ro` `custom.css` override).
- [ ] `playwright-report/` and `test-results/` confirmed ignored by `.gitignore` via `check-repo-hygiene.sh`.
- [ ] `work/reports/PHASE-5-report.md` written and `work/phase-log.md` updated.

## Verification Check (Quality Gate)

- **Check type:** Automated Backend + Frontend + Playwright E2E + Hygiene Gate
- **How to verify:** Run `cd backend && go test -race ./...`, `cd frontend && npm run lint && npm run typecheck && npm run test && npm run test:e2e`, and `bash scripts/check-invariants.sh && bash scripts/check-repo-hygiene.sh`.
