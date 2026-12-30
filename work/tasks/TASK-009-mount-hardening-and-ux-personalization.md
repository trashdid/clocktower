# TASK-009: Directory Mount Hardening, Smart Polling & Per-User UX Personalization (Phase 7)

- **Status:** Planned
- **Owner:** Human / AI Agent
- **Related ADRs:** ADR-003, ADR-004, ADR-006
- **Branch & Release Target:** `phase/7-mount-hardening-and-ux-personalization` (off `main` after `docs/roadmap-phases-7-11` merges; PR -> `main`; human tags **`v0.3.0`** for live-server validation)

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `work/decisions/ADR-004-widget-sidebar-and-ops-view.md`
- `work/decisions/ADR-006-ux-personalization-and-smart-polling.md`
- `context/invariants.md`
- `context/deployment-contract.md`
- `context/design-system.md`
- `context/product-brief.md`
- `deploy/docker-compose.yml`
- `frontend/src/hooks/useDashboardData.ts`
- `frontend/src/hooks/usePollingQuery.ts`
- `frontend/src/components/CommandPalette.tsx`
- `frontend/src/components/ServiceLauncher.tsx`
- `frontend/src/components/ServiceCard.tsx`

## Scope

- **In scope (branch `phase/7-mount-hardening-and-ux-personalization`):**
  - Promote `work/decisions/ADR-006-ux-personalization-and-smart-polling.md` from `Proposed` to `Accepted`.
  - Switch Compose manifests (`deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`) from single-file bind mounts to `:ro` directory mounts (`/config:/config:ro`, `/status:/status:ro`) and add a backend reload test verifying atomic `rename()` replacement of `services.yaml` and status JSONs produces no stale reads.
  - Implement view- and visibility-aware polling in `frontend/src/hooks/usePollingQuery.ts` and `useDashboardData.ts` (pause polling when `document.hidden === true`; pause 5-second `/api/v1/telemetry` and high-frequency admin panel polling when the user is not viewing System & Ops, keeping lightweight/on-demand refresh for the Ops status indicator).
  - Add per-user UX personalization persisted in `localStorage` keyed by `me.username` (`clocktower_prefs_<user>_v1`):
    - Pinned **Quick Launch** favorites row (4–8 services, automatically pruned against the server-side RBAC-filtered catalog).
    - Persisted group collapse/expand overrides.
    - Global header **Privacy Mode** eye toggle with `data-ct-privacy-mode` / `data-ct-sensitive` CSS blur hooks.
  - Upgrade `CommandPalette.tsx` from substring `.includes()` matching to lightweight ranked fuzzy search and add an extensible item-provider hook for future pluggable widgets.
  - Add configurable templated admin container log deep-links (`CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE` with `{container}` placeholder, supporting tools such as Dozzle, Portainer, or Grafana/Loki) exposed strictly to admins (`me.isAdmin === true`) on `ServiceCard` items with a `container` field, visually highlighted when `containerStatus` is `unhealthy` or `exited`, with zero DOM/network leakage to non-admins.
  - Update `api/openapi.yaml` (if exposing `containerLogsUrlTemplate` on `/api/v1/admin/shortcuts`) and regenerate Go/TS bindings (`make codegen-go && make codegen-ts`).
  - Add Vitest unit tests and Chromium Playwright E2E coverage for favorites, persisted collapse, Privacy Mode, fuzzy `Cmd/Ctrl+K`, smart polling pause behavior, and admin-only container log links.
- **Out of scope:**
  - Pluggable widget engine backend or frontend renderers (Phases 8–9).
  - Optional server-side `/data/prefs/<username>.json` persistence (`v2`, deferred).
  - Unified `/api/v1/events` SSE stream or built-in `ntfy` notification drawer (deferred per `ADR-006`).
  - Generalized admin trigger actions or extended S.M.A.R.T./GPU telemetry (Phase 10).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Documentation & Contract Updates

- [ ] Update `work/decisions/ADR-006-ux-personalization-and-smart-polling.md` status to `Accepted`.
- [ ] Update `context/deployment-contract.md` (directory mount standard + `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE`).
- [ ] Update `context/design-system.md` (Quick Launch, Privacy Mode `data-ct-privacy-mode` / `data-ct-sensitive`, and container-log action hooks).
- [ ] Update `context/product-brief.md` (UX personalization, Privacy Mode, templated container log links, and smart polling).
- [ ] Update `api/openapi.yaml` (if `/api/v1/admin/shortcuts` schema changes).
- [ ] Update `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, and `README.md`.
- [ ] Write `work/reports/PHASE-7-report.md` and update `work/phase-log.md`.

## Definition of Done

- [ ] Compose manifests use `:ro` directory mounts (`/config`, `/status`), and automated backend tests prove atomic `rename()` reloads cleanly without stale inodes.
- [ ] Smart polling pauses on `document.hidden` and suspends 5-second `/api/v1/telemetry` + admin panel fetches outside System & Ops.
- [ ] Per-user Quick Launch favorites (4–8, RBAC-pruned), group collapse persistence, and global Privacy Mode eye toggle persist cleanly per username in `localStorage`.
- [ ] `CommandPalette` performs ranked fuzzy matching and accepts extensible searchable widget items.
- [ ] Admin container log links use `CLOCKTOWER_ADMIN_CONTAINER_LOGS_URL_TEMPLATE`, highlight `unhealthy`/`exited` cards, and emit zero DOM/data for non-admins.
- [ ] All listed documentation and contract updates are complete and `make ci-local` passes.

## Verification Check (Quality Gate)

- **Check type:** Automated Backend + Frontend + Playwright E2E + Compose & Hygiene Gate
- **How to verify:** Run `make codegen-go && make codegen-ts`, `cd backend && go test -count=1 -race ./... && golangci-lint run`, `cd frontend && npm run lint && npm run typecheck && npm run test && npm run test:e2e`, `docker compose -f deploy/docker-compose.yml config -q && docker compose -f deploy/docker-compose.dev.yml config -q`, and `make ci-local`.
