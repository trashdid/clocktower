# work/ — Product Workspace Contract

> **Role:** Dynamic workspace for decisions (`decisions/`) and scoped work items (`tasks/`). Separating `work/` from `context/` keeps active planning and iteration from polluting stable system truth.

## Current Status & Handoff

Any new agent session starting inside the devcontainer should read this section first (and check `work/phase-log.md` + the latest `work/reports/PHASE-*-report.md` before starting any phase):

- **Accepted Decisions:**
  - `decisions/ADR-001-tech-stack-and-packaging.md` — Go + React/Vite/TypeScript/Tailwind CSS, embedded static SPA in a single non-root `distroless` container, OpenAPI 3.1 contract, agent-agnostic Git workflow, and GitHub Actions CI/CD + GHCR release scanning.
  - `decisions/ADR-002-telemetry-and-data-sources.md` — Direct in-container reads where safe/least-privilege (CPU, RAM, uptime, `statvfs`, `:ro` thermal/NIC sysfs counters, HTTP to Authentik/`docker-proxy`/OpenMeteo); host-exported JSONs retained only where direct reads are unsafe/impractical (Media Highlights, Security & IPS, Backup & DR, Service Updates — raw schemas remain `TBD` behind pluggable adapters until samples are provided).
- **Completed Tasks:**
  - `tasks/TASK-001-devcontainer.md` (`Done`) — `.devcontainer/` created and verified with Go 1.26, Node 22, Playwright/Chromium, `oapi-codegen`, `golangci-lint`, `govulncheck`, `trivy`, `hadolint`, `actionlint`, Docker-outside-of-Docker, and `gh`.
  - `tasks/TASK-002-repo-hygiene-and-task-queue.md` (`Done`) — Phase 0 foundation complete (`.gitignore`, `.dockerignore`, `scripts/check-repo-hygiene.sh`, `README.md` LF normalization, `reports/PHASE-REPORT-template.md`, `phase-log.md`, `TASK-002`–`TASK-008`, and `reports/PHASE-0-report.md`) and awaiting human verification, commit, and push on `main` before branching for Phase 1.
- **Upcoming Task Queue (`Phases 1–6`, see `work/reports/PHASE-0-report.md` & `work/phase-log.md` for handoff):**
  - **Phase 1 (`phase/1-contracts-fixtures-ci`):** `tasks/TASK-003-contracts-openapi-fixtures-ci.md` — Integration contracts (`services.yaml`, `TBD` host JSONs), CSS override contract (`--ct-*`, `custom.css`), OpenAPI 3.1, `fixtures/`, CI & invariant checks.
  - **Phase 2 (`phase/2-backend-core-rbac`):** `tasks/TASK-004-backend-core-rbac.md` — Go module, Forward-Auth fail-closed RBAC, `services.yaml` loader, `/icons/*`, `/custom.css`, `/healthz`, embedded `webui`.
  - **Phase 3 (`phase/3-backend-integrations`):** `tasks/TASK-005-backend-integrations.md` — Docker proxy, telemetry, OpenMeteo, pluggable `TBD` status adapters + refresh trigger, `mockserver`.
  - **Phase 4 (`phase/4-frontend-core-ui`):** `tasks/TASK-006-frontend-core-ui.md` — Tokenized "The Purple Claw" default UI, `/custom.css` cascade, Hero, Telemetry/Weather, Media Strip, Service Launcher, `Cmd/Ctrl+K`.
  - **Phase 5 (`phase/5-admin-ui-and-e2e`):** `tasks/TASK-007-admin-ui-and-e2e.md` — Admin summary pills/modals, zero-DOM non-admin isolation, Playwright E2E/RBAC/theme override suite.
  - **Phase 6 (`phase/6-packaging-release-hardening`):** `tasks/TASK-008-packaging-release-hardening.md` — Multi-stage `distroless` Dockerfile, production/dev Compose, GHCR release CI, container scans & Walk Test.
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
