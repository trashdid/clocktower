# TASK-011: Pluggable Widget UI Renderers, Privacy Reveal & E2E Suite (Phase 9)

- **Status:** Planned
- **Owner:** Human / AI Agent
- **Related ADRs:** ADR-004, ADR-005, ADR-006
- **Branch & Release Target:** `phase/9-pluggable-widget-ui-and-e2e` (off `main` after Phase 8; PR -> `main`; human tags **`v0.4.0`** for live-server widget validation)

## Context to Read First

- `AGENTS.md`
- `work/phase-log.md`
- `context/design-system.md`
- `context/product-brief.md`
- `context/integrations/widgets.md`
- `api/openapi.yaml`
- `frontend/src/components/WidgetRail.tsx`
- `frontend/src/components/ServiceCard.tsx`
- `frontend/src/components/CommandPalette.tsx`
- `frontend/src/hooks/useDashboardData.ts`

## Scope

- **In scope (branch `phase/9-pluggable-widget-ui-and-e2e`):**
  - Integrate `GET /api/v1/widgets` and `GET /api/v1/widgets/{id}` into `frontend/src/api/client.ts` and `useDashboardData.ts` (respecting Phase 7 smart polling when `document.hidden`).
  - Build tokenized (`--ct-*`, `data-ct-*`) widget renderers for all 5 built-in templates:
    - `stat-badges` (compact KPI pills with semantic tones: `ok`, `warn`, `error`, `warning-if-gt-0`).
    - `progress` (bar with formatted current/max values and tone).
    - `kv` (key-value ledger pairs).
    - `list` (compact titled rows with subtitles, metadata, and safe deep-links via `safeUrl`).
    - `media-row` (horizontal shelf cards with proxied thumbnails, subtitles, progress bars, and deep-links).
  - Support value formatters (`number`, `bytes`, `currency`, `percent`, `duration`, `text`) using consistent IEC/locale conventions.
  - Render standalone widgets in `WidgetRail.tsx` (`placement: sidebar`, participating in per-user show/hide and reorder customization) and Courtyard regions (`top`, `above-groups`, `below-groups`).
  - Attach `service.widget` micro-badges onto `ServiceCard.tsx` (both `standard` and `compact` densities) without causing layout shift when absent or loading.
  - Wire `sensitive: true` values to both the global header **Privacy Mode** toggle and a per-widget eye-icon reveal toggle, ensuring hidden values do not leak via HTML `title` attributes or `aria-label` strings.
  - Register searchable widget items (`items[]`) into `CommandPalette.tsx` via the Phase 7 provider hook.
  - Render graceful non-fatal UI states for `stale`, `missing`, `unconfigured`, and `error` widgets so a failing widget never breaks the dashboard.
  - Add Vitest component tests and Chromium Playwright E2E scenarios covering:
    1. RBAC isolation (restricted/admin widgets absent from DOM and API responses for standard users).
    2. Per-user file widget isolation (`alice` vs. `bob`).
    3. HTTP cached widget rendering and proxied raster media thumbnails.
    4. `sensitive: true` default blur, global Privacy Mode, and per-widget reveal toggle.
    5. Zero-rebuild live addition of a new widget by editing `services.yaml` and dropping a JSON file under `/status/widgets/`.
- **Out of scope:**
  - Generalized admin trigger actions and S.M.A.R.T./GPU telemetry (Phase 10).
  - App-specific `docs/recipes/` presets and companion exporter scripts (Phase 11).
  - Executing `git commit`, `git push`, or `git tag` (human-only).

## Documentation & Contract Updates

- [ ] Update `context/design-system.md` (new `data-ct-*` hooks for standalone widget placements, card micro-widgets, template variants, and `sensitive` blur/reveal states).
- [ ] Update `context/product-brief.md` (document the 5 built-in widget templates, placements, and Privacy Mode reveal behavior).
- [ ] Update `README.md` (user-facing widget engine overview, example snippet, and Privacy Mode notes).
- [ ] Write `work/reports/PHASE-9-report.md` and update `work/phase-log.md`.

## Definition of Done

- [ ] All 5 widget templates (`stat-badges`, `progress`, `kv`, `list`, `media-row`) render cleanly in both Clocktower Default and `fixtures/custom.css` override themes.
- [ ] Standalone widgets render in `sidebar` / `top` / `above-groups` / `below-groups`, and `service.widget` micro-badges render cleanly on standard and compact service cards.
- [ ] `sensitive: true` blurs values cleanly and does not leak unmasked strings via tooltips or DOM labels while blurred.
- [ ] Searchable widget items appear in `Cmd/Ctrl+K` fuzzy search.
- [ ] Vitest tests, all new & existing Playwright E2E scenarios, doc updates, and `make ci-local` pass.

## Verification Check (Quality Gate)

- **Check type:** Automated Frontend Unit, Build, Playwright E2E & Hygiene Gate
- **How to verify:** Run `cd frontend && npm run lint && npm run typecheck && npm run test && npm run test:e2e`, `make test-go && make build`, and `make ci-local`.
