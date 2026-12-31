# Phase 9 Report — Pluggable Widget UI Renderers, Privacy Reveal & E2E Suite

- **Phase:** 9 (`phase/9-pluggable-widget-ui-and-e2e`)
- **Task Brief:** `work/tasks/TASK-011-pluggable-widget-ui-and-e2e.md`
- **Date:** 2026-12-31
- **Release Target:** PR → `main`; human tags **`v0.4.0`** after merge for live-server widget validation (combines Phase 8 backend + Phase 9 UI)
- **Agent Rule Reminder:** **Git commits, tags, and pushes are strictly human-only.** AI agents must never execute `git commit`, `git push`, or `git tag`; pause here for manual inspection and commit.

---

## 1. Actions Completed

- **API Types, Client & Smart Polling:**
  - `frontend/src/api/types.ts` — exported generated OpenAPI widget schemas (`WidgetType`, `WidgetTemplate`, `WidgetPlacement`, `WidgetValueFormat`, `WidgetTone`, `WidgetBadge`, `WidgetMetric`, `WidgetProgress`, `WidgetListItem`, `WidgetData`, `WidgetsResponse`).
  - `frontend/src/api/client.ts` — added `getWidgets()` (`GET /api/v1/widgets`) and `getWidgetById(id)` (`GET /api/v1/widgets/{id}` with URL encoding).
  - `frontend/src/hooks/useDashboardData.ts` — added `WIDGETS_POLL_INTERVAL_MS` (`30_000`) smart polling gated on `authStatus === 'authenticated'` (respects `document.hidden` pause/resume via `usePollingQuery`) and included `widgets.refetch()` in `refreshAll`.
- **Value Formatters & Tokenized CSS Contract:**
  - `frontend/src/utils/formatters.ts` — added IEC/locale formatters for all 6 `WidgetValueFormat` types (`formatWidgetDuration`, `formatWidgetCurrency`, `formatWidgetNumber`, `formatWidgetValue`, `formatWidgetProgressSummary`).
  - `frontend/src/index.css` — added strictly tokenized `--ct-*` / `color-mix()` styles (zero hex/rgb/rgba literals, zero `!important`, zero external URLs) for `[data-ct-widget-region]`, `[data-ct-widget-card]`, `[data-ct-tone]`, `.ct-media-row-track`, `.ct-media-card`, `[data-ct-service-widget]`, and strict `[data-ct-sensitive="hidden"]` / `[data-ct-sensitive="revealed"]` privacy blur states.
- **5 Built-In Widget Templates, Privacy Reveal & Degraded States (`frontend/src/components/widgets/`):**
  - `widgetHelpers.ts` — tone resolver, percent clamp, and `hasWidgetBodyData` (kept pure outside `.tsx` for clean React Fast Refresh).
  - `SensitiveValue.tsx` — strict zero-leakage blur wrapper (`data-ct-sensitive="hidden"` + `aria-hidden="true"` + screen-reader `"Sensitive value hidden"`).
  - `WidgetTemplates.tsx` — tokenized renderers for `stat-badges`, `progress`, `kv`, `list`, and `media-row` with `safeUrl` sanitization, direct rendering of server-rewritten `/api/v1/widgets/{id}/media?ref=...` raster URLs with image-error fallback, and hidden `aria-valuenow`/`aria-valuetext` on blurred sensitive progress bars.
  - `WidgetCard.tsx` — unified sidebar/Courtyard widget card with `data-ct-widget-card`, `data-ct-widget-template`, `data-ct-widget-placement`, `data-ct-widget-sensitive`, `data-ct-widget-blurred`, per-widget eye-icon reveal button (`data-ct-widget-reveal`), and non-fatal degraded states (`stale`, `missing`, `unconfigured`, `error`).
  - `WidgetRegion.tsx` — Courtyard region container for `top`, `above-groups`, and `below-groups`.
  - `ServiceWidgetMicroBadge.tsx` — zero-layout-shift service-card micro-badge strip for both `standard` and `compact` densities (including loading skeleton placeholder and `stale`/`missing`/`unconfigured`/`error` pills).
- **Placements, `WidgetRail`, `ServiceCard`, `CommandPalette` & `App.tsx`:**
  - `frontend/src/hooks/useWidgetPreferences.ts` & `frontend/src/components/WidgetRail.tsx` — widened `WidgetId` to support dynamic `placement: "sidebar"` widgets alongside built-in Weather & Personal Media widgets with persistent show/hide, reorder, and reset in the Customize dialog.
  - `frontend/src/components/ServiceCard.tsx`, `ServiceGroupSection.tsx`, `ServiceLauncher.tsx` — threaded matched `service.widget` micro-badges into `standard`, `compact`, and Quick Launch cards, placing any sensitive micro-widget reveal toggle cleanly outside `<a className="ct-card-link">`, and added `aboveGroupsSlot` / `belowGroupsSlot`.
  - `frontend/src/App.tsx` — partitioned `/api/v1/widgets` by placement, lifted `revealedWidgets` state (resetting all reveals immediately whenever global **Privacy Mode** is enabled), and fed non-blurred widget `items[]` into `CommandPalette.tsx` via `extraItems`.
- **Unit & E2E Tests:**
  - `frontend/src/tests/Widgets.test.tsx` (new) & `frontend/src/tests/App.test.tsx` — full coverage for API helpers, formatters, all 5 templates, degraded states, `sensitive: true` blur/reveal without attribute leakage, micro-badges in both densities, dynamic `WidgetRail` persistence, and `CommandPalette` widget items (`18/18` files, `137/137` tests).
  - `frontend/e2e/harness.ts` & `frontend/e2e/clocktower.spec.ts` — added `widgetsDir` mount/env support, timestamp refresh on happy-path widget fixtures (keeping `stale-sample.json` old), `rewriteMockWidgetOrigin`, and **Scenarios 5 & 6** (RBAC isolation, per-user file isolation, HTTP cached micro-badge, proxied raster PNG media `200 image/png`, `sensitive: true` blur/reveal + global Privacy Mode re-blur with zero attribute leakage, `Cmd/Ctrl+K` widget items, and zero-rebuild live widget addition + runtime `custom.css` override).
- **Canonical Documentation & Tracking:**
  - Updated `context/design-system.md`, `context/product-brief.md`, `README.md`, `work/tasks/TASK-011-pluggable-widget-ui-and-e2e.md` (`Done`), `work/CONTEXT.md`, and `work/phase-log.md`.

---

## 2. Major Decisions & Rationale

- **Strict `[data-ct-sensitive="hidden"]` vs. bare `[data-ct-sensitive]`:**
  - **Rationale:** Phase 7 personal metrics (email, watch titles) use hover-to-peek under global Privacy Mode (`[data-ct-privacy-mode="true"] [data-ct-sensitive=""]`). Phase 9 `sensitive: true` widgets (e.g., financial balances) must stay blurred even on hover until the user explicitly clicks the eye-icon reveal toggle (`data-ct-widget-reveal`), and must re-blur whenever global Privacy Mode turns on.
- **Zero-leakage accessibility while blurred:**
  - **Rationale:** While `isBlurred === true`, sensitive values render with `aria-hidden="true"` paired with an `.sr-only` notice, omit `title` and unmasked `aria-label` attributes, omit `aria-valuenow` on progress bars (setting `aria-valuetext="Sensitive value hidden"`), and are excluded from `Cmd/Ctrl+K` search entries.
- **Pure helper split (`widgetHelpers.ts` & `SensitiveValue.tsx`):**
  - **Rationale:** Eliminates all `react-refresh/only-export-components` ESLint warnings so lint passes with `0` errors and `0` warnings.
- **Zero backend Go changes:**
  - **Rationale:** Phase 8's `/api/v1/widgets*` backend contract and media proxy worked cleanly end-to-end across all 6 Playwright scenarios with no backend bugs encountered.

---

## 3. Drawbacks, Trade-offs & Concerns

- **Frontend bundle chunk size advisory:** Vite emits a non-fatal notice that `dist/assets/index-*.js` is `504.88 kB` (`148.36 kB` gzipped), slightly above Vite's default `500 kB` chunk warning threshold. Code-splitting can be considered in Phase 11 if desired; zero runtime or functional impact.
- **Devcontainer `trivy fs .` bind-mount timeout:** Identical to Phases 7–8, `scripts/check-repo-hygiene.sh` stalls in `trivy fs .` while `frontend/node_modules` is present. Per-directory Trivy secret scans across all tracked dirs/root files completed cleanly with `0` findings.

---

## 4. Verification Results & Metrics

| Check | Command | Result | Notes / Metrics |
| :--- | :--- | :--- | :--- |
| Frontend Lint & Format | `cd frontend && npm run lint` (+ post-edit `eslint` on spec) | PASS | `0` errors, `0` warnings; Prettier clean |
| TypeScript Strict Check | `cd frontend && npm run typecheck` | PASS | `tsc --noEmit` `0` errors across `src/` & `e2e/` |
| Vitest Unit Tests | `cd frontend && npm run test` | PASS | `18 / 18` files, `137 / 137` tests passed (incl. `themeContract.test.ts` & `Widgets.test.tsx`) |
| Playwright E2E (Chromium) | `cd frontend && npm run test:e2e` *(unsandboxed)* | PASS | `6 / 6` scenarios passed (`7.7s`, `3.7s`, `3.0s`, `3.8s`, `5.0s`, `2.7s`) |
| Go Backend Tests + Race | `make test-go` | PASS | `12 / 12` testable Go packages passed, `0` races |
| Build & Artifact Cleanup | `make build && rm -rf frontend/dist ...` | PASS | `504.88 kB` JS / `60.27 kB` CSS; `webui/dist/` retains only `.gitkeep` |
| Invariants & Linters | `make invariants openapi-validate actionlint hadolint` | PASS | `6/6` invariants (`9/9` contracts, `28` icons, `19` valid JSON fixtures, `0` hardcoded `fixtures/`), `oapi-codegen`, `actionlint`, `hadolint` clean |
| Repo Hygiene | Per-dir `trivy fs --scanners secret --exit-code 1` + checks 2–5 | PASS* | `0` secrets across all tracked dirs/root files, `0` forbidden paths, `0` files > 1 MiB, `0` CRLF findings, `0` unexpected ignored paths |

---

## 5. Release Notes Draft for `v0.4.0` (Phases 8 + 9)

- **Pluggable Two-Tier Widget Engine (`ADR-005`):** Zero-rebuild `type: file` (default, `/status/widgets`) and server-side cached `type: http` (`${ENV_VAR}` interpolation, TTL/`singleflight`, redirect safety) configured directly in `services.yaml`.
- **5 Built-In Templates & 5 Placements:** `stat-badges`, `progress`, `kv`, `list`, and `media-row` across `sidebar`, `top`, `above-groups`, `below-groups`, and `service-card` micro-badges (`standard` and `compact` densities), all tokenized with `--ct-*` / `data-ct-*` and compatible with runtime `custom.css` overrides.
- **Hardened Raster-Only Media Proxy:** `GET /api/v1/widgets/{id}/media?ref=...` using opaque AEAD-bound item references, strict raster MIME allowlist (blocks `image/svg+xml`), `nosniff`, CSP sandbox, `2 MiB` per-image cap, and byte-bounded `16 MiB` LRU cache.
- **Strict RBAC & Privacy Reveal:** Server-side `admin_only`, `allowed_groups`, and stricter `service.widget` RBAC intersection; `sensitive: true` default blur with per-widget eye-icon reveal toggle, global Privacy Mode re-blur, and zero unmasked attribute/tooltip/a11y/search leakage while blurred.
- **Searchable `Cmd/Ctrl+K` Widget Items:** Non-blurred widget `items[]` appear automatically in ranked fuzzy search.
- **Operator Upgrade Notes:** Set `CLOCKTOWER_WIDGETS_DIR` (defaults to `/status/widgets` inside the existing `/status:/status:ro` mount); optionally configure HTTP widget env vars and `CLOCKTOWER_WIDGET_*` limits documented in `context/integrations/widgets.md`.

---

## 6. Manual Verification Checklist & Git Handoff

> **Human-Only Git Policy:** AI agents have intentionally stopped without creating any commit or pushing to any remote. Review the checklist below before committing manually.

### Manual Verification Checklist
- [ ] Inspect changed/new files (`git status --short` and `git diff`).
- [ ] Confirm `work/phase-log.md` and this report accurately reflect Phase 9 metrics.
- [ ] Merge PR `phase/9-pluggable-widget-ui-and-e2e` → `main` and cut tag **`v0.4.0`** for live-server widget validation.

### Suggested Git Commands (Human Execution Only)

```bash
git status --short
git add -A
git commit -m "feat(widgets): add pluggable widget UI templates, privacy reveal, and E2E suite (Phase 9)"
git push -u origin phase/9-pluggable-widget-ui-and-e2e
```
