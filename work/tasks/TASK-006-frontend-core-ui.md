# TASK-006: Frontend Core — Tokenized Default Theme, Custom CSS & User UI (Phase 4)

- **Status:** Done
- **Owner:** AI Agent (Coordinator + Parallel Workers)
- **Related ADRs:** ADR-001, ADR-002, ADR-003

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/invariants.md`
- `context/product-brief.md`
- `context/design-system.md`
- `api/openapi.yaml`
- `fixtures/services.yaml`
- `fixtures/custom.css`

## Scope

- **In scope (branch `phase/4-frontend-core-ui`):**
  - Initialize `frontend/` (React, Vite, TypeScript strict, Tailwind CSS, ESLint, Prettier, Vitest, Testing Library, `openapi-typescript`).
  - Implement the **Clocktower Default** theme (`data-ct-theme="default"`) purely via documented `--ct-*` CSS custom properties and semantic `data-ct-*` DOM hooks (`context/design-system.md`).
  - Load `<link rel="stylesheet" href="/custom.css" />` in `index.html` **after** the Vite app CSS (with Vite dev proxy rules for `/custom.css`, `/icons`, `/api`) so operators can override tokens or styles via a **single optional read-only `custom.css` file** (`CLOCKTOWER_CUSTOM_CSS_PATH`, `GET /custom.css`, 512 KiB cap) without rebuilding.
  - Generate `src/api/schema.d.ts` via `make codegen-ts` and build typed API client + polling hooks consuming backend endpoints backed by **`services.yaml` (YAML)** and pluggable **`TBD`** host-exported JSON adapters (Media Highlights, Security/IPS, Backup/DR, Service Updates).
  - Build core user dashboard:
    - Personalized Hero (time-of-day greeting, avatar + initials/SVG fallback, online indicator, live clock/date, dynamic `<title>`, provider-agnostic `/api/v1/me` `profileUrl` & `signOutUrl` links, and `401` handling across `oidc` `/auth/login` vs `forward_auth` session-expired view per `ADR-003`).
    - System Telemetry & Weather Bar (CPU, RAM, `/` & `/mnt/storage` capacity, network throughput, CPU temp color bands, uptime, OpenMeteo weather, graceful degraded states).
    - Per-User Media Highlights Strip (graceful empty/degraded handling).
    - Scalable Categorized Service Launcher (runtime `/icons/*`, live Docker status dot, collapsible/filterable UX for the 16-app *ArtCraft Creative Suite*, instant search) and `Cmd/Ctrl+K` Command Palette.
  - Write Vitest + Testing Library unit/component tests.
  - Produce `work/reports/PHASE-4-report.md` and update `work/phase-log.md`.
- **Out of scope:**
  - Admin-only summary pills, modals, and Playwright E2E suite (Phase 5).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Definition of Done

- [x] `make codegen-ts` generates `frontend/src/api/schema.d.ts` cleanly from `api/openapi.yaml`.
- [x] Clocktower Default theme uses `--ct-*` tokens and `data-ct-*` hooks (`data-ct-theme="default"`), with `/custom.css` loaded last so single-file `:ro` `custom.css` overrides (`CLOCKTOWER_CUSTOM_CSS_PATH`, 512 KiB cap) apply with zero rebuild.
- [x] Core UI renders catalog cards from backend `services.yaml` data and handles degraded responses from `TBD` pluggable host-JSON adapters cleanly without crashing.
- [x] `npm run lint`, `npm run typecheck`, `npm run test`, `npm run build`, invariant checks, and hygiene checks (`node_modules/`, `dist/`, `.vite/`, coverage ignored) all pass.
- [x] `work/reports/PHASE-4-report.md` written and `work/phase-log.md` updated.

## Verification Check (Quality Gate)

- **Check type:** Automated Lint, Typecheck, Unit Test, Build & Hygiene Gate
- **How to verify:** Run `make codegen-ts`, `cd frontend && npm run lint && npm run typecheck && npm run test && npm run build`, and `bash scripts/check-invariants.sh && bash scripts/check-repo-hygiene.sh`.
