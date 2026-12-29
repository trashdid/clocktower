# work/ — Product Workspace Contract

> **Role:** Dynamic workspace for decisions (`decisions/`) and scoped work items (`tasks/`). Separating `work/` from `context/` keeps active planning and iteration from polluting stable system truth.

## Current Status & Handoff

Any new agent session starting inside the devcontainer should read this section first (and check `work/phase-log.md` + the latest `work/reports/PHASE-*-report.md` before starting any phase):

- **Accepted Decisions:**
  - `decisions/ADR-001-tech-stack-and-packaging.md` — Go + React/Vite/TypeScript/Tailwind CSS, embedded static SPA in a single non-root `distroless` container, OpenAPI 3.1 contract, agent-agnostic Git workflow, and GitHub Actions CI/CD + GHCR release scanning.
  - `decisions/ADR-002-telemetry-and-data-sources.md` — Direct in-container reads where safe/least-privilege (CPU, RAM, uptime, `statvfs`, `:ro` thermal/NIC sysfs counters, HTTP to OIDC IdP/`docker-proxy`/OpenMeteo); host-exported JSONs retained only where direct reads are unsafe/impractical (Media Highlights, Security & IPS, Backup & DR, Service Updates — raw schemas remain `TBD` behind pluggable adapters until samples are provided).
  - `decisions/ADR-003-pluggable-provider-agnostic-auth.md` — Provider-agnostic `auth.Authenticator` supporting both Native OIDC (`CLOCKTOWER_AUTH_MODE=oidc`, stdlib Discovery/JWKS/PKCE + AES-256-GCM session cookies) and Generic Forward Auth (`CLOCKTOWER_AUTH_MODE=forward_auth`, configurable proxy headers), removing vendor-specific profile API clients.
  - `decisions/ADR-004-widget-sidebar-and-ops-view.md` — Customizable Left Tower Personal Widget Rail, masthead View Switcher dropdown, unified tabular System & Ops workspace merging Host Vitals and Admin Operations, and server-side telemetry RBAC (`CLOCKTOWER_TELEMETRY_GROUPS`, admins-only by default).
- **Completed Tasks (Phases 0–6; see `work/phase-log.md` and `work/reports/PHASE-6-report.md`):**
  - `tasks/TASK-001-devcontainer.md` (`Done`) — `.devcontainer/` verified with Go 1.26, Node 22, Playwright/Chromium, `oapi-codegen`, `golangci-lint`, `govulncheck`, `trivy`, `hadolint`, `actionlint`, Docker-outside-of-Docker, and `gh`.
  - `tasks/TASK-002-repo-hygiene-and-task-queue.md` (`Done`, Phase 0) — `.gitignore`, `.dockerignore`, `scripts/check-repo-hygiene.sh`, LF normalization, report templates, `phase-log.md`, and `TASK-002`–`TASK-008`.
  - `tasks/TASK-003-contracts-openapi-fixtures-ci.md` (`Done`, Phase 1) — 8 integration contracts (`services.yaml`, `TBD` host JSONs), CSS override contract (`--ct-*`, `custom.css`), OpenAPI 3.1 (`api/openapi.yaml`), `fixtures/`, `Makefile`, `scripts/check-invariants.sh`, and baseline CI.
  - `tasks/TASK-004-backend-core-rbac.md` (`Done`, Phase 2) — Go backend module, `ADR-003` pluggable Native OIDC & Generic Forward Auth fail-closed RBAC, hot-reloading `services.yaml`, `/icons/*`, `/custom.css`, `/healthz`, and embedded `webui`.
  - `tasks/TASK-005-backend-integrations.md` (`Done`, Phase 3) — `docker-proxy` health, direct host telemetry + OpenMeteo weather, pluggable `TBD` status adapters + debounced atomic update trigger, `cmd/mockserver`, and `scripts/smoke-phase3.sh`.
  - `tasks/TASK-006-frontend-core-ui.md` (`Done`, Phase 4) — Tokenized **Clocktower Default** React/Vite/TS/Tailwind SPA, `/custom.css` cascade, Hero, Service Launcher, `Cmd/Ctrl+K`, and OpenAPI TypeScript client.
  - `tasks/TASK-007-admin-ui-and-e2e.md` (`Done`, Phase 5) — `ADR-004` customizable Personal Widget Rail, Masthead View Switcher, unified tabular System & Ops workspace, `CLOCKTOWER_TELEMETRY_GROUPS` telemetry RBAC, zero-DOM non-admin isolation, and 4-scenario Chromium Playwright E2E suite.
  - `tasks/TASK-008-packaging-release-hardening.md` (`Done`, Phase 6 — awaiting human verification/commit on `phase/6-packaging-release-hardening`) — Multi-stage non-root `distroless` `Dockerfile` (Node 22 + Go `1.26.12`), `deploy/docker-compose.yml`, `deploy/docker-compose.dev.yml`, `deploy/.env.example`, finalized `.github/workflows/ci.yml` & `.github/workflows/release.yml`, Trivy 0-HIGH/CRITICAL scan, container-backed Playwright E2E, and Walk Test.
- **Operating Policy:** Git commits, tags, and pushes are strictly human-only; every phase ends with automated verification, `work/reports/PHASE-N-report.md`, and a `work/phase-log.md` update before pausing for manual commit.

## Subfolders & Workspace Files

| Path | Purpose | Template |
| :--- | :--- | :--- |
| `decisions/` | Architecture Decision Records (ADRs) capturing tech stack, telemetry strategy, and major design trade-offs. | `decisions/ADR-000-template.md` |
| `tasks/` | Scoped phase/task briefs (`TASK-001` through `TASK-008`) with explicit context links and verification gates. | `tasks/TASK-000-template.md` |
| `reports/` | Standardized phase verification reports (`PHASE-0-report.md` through `PHASE-6-report.md`). | `reports/PHASE-REPORT-template.md` |
| `phase-log.md` | Cross-phase dashboard tracking status, verification metrics, `.gitignore` hygiene, and lessons forward. | — |

## Lifecycle & Anti-Staleness Rules

1. **Decisions before code:** Record major architectural choices as numbered ADRs (`ADR-001-<slug>.md`, `ADR-002-<slug>.md`) before building on top of them.
2. **Promote durable truth:** When a completed task or accepted ADR changes a system invariant, deployment mount, or integration schema, update the canonical file in `context/` before marking the task `Done`.
3. **Close or archive finished tasks:** Mark completed tasks `Done` (or remove obsolete scratch tasks) so fresh agent sessions never mistake old plans for active work.
4. **One concern per task:** Keep task briefs focused so an agent can execute and verify each task within a small, scoped context window.
