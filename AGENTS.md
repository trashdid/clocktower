# AGENTS.md — Clocktower

> **Catalog (Root Entry Point):** Read this file first in every session. Keep it lean—detailed specifications live in `context/` and active work lives in `work/`. Follow the routing table below so you load only the files needed for your task.

## Project Identity

**Clocktower** is a custom, self-hosted server homepage web application designed to replace `gethomepage/homepage` with greater flexibility, richer observability, and tighter identity/RBAC integration.

- **Development model:** Built and tested offsite; deployed to an Ubuntu Linux home server as a single Docker container image with pluggable authentication (native OIDC or generic reverse-proxy Forward Auth).
- **Current stage:** Phase 0 (`TASK-002`) is complete and awaiting human verification/commit on `main`, with the `TASK-003`–`TASK-008` queue ready for Phase 1+ (see `work/CONTEXT.md`, `work/phase-log.md`, and `work/reports/PHASE-0-report.md`). Git commits/pushes are strictly human-only.

## Non-Negotiable Invariants (Quick Reference)

Full definitions live in `context/invariants.md`. Never violate these:

1. **Server-side RBAC only:** Admin privileges and per-service/group visibility are enforced on the backend from the configured pluggable auth provider (native OIDC or generic Forward Auth)—never client-side hiding alone.
2. **No-rebuild extensibility:** Adding or editing services, groups, or custom icons must work via mounted config/icon files without rebuilding the Docker image.
3. **Single container, minimal exposure:** Frontend and backend ship in one image on one HTTP port, with no host ports published and minimal read-only mounts.
4. **Offsite mockability:** Every external server integration (OIDC/Forward Auth, `docker-proxy`, host JSON exports, telemetry) must support clean local fixtures/mocks for offsite development.
5. **Unauthenticated `/healthz`:** Container healthcheck endpoint must remain accessible without authentication.
6. **No invented schemas:** Never guess undocumented JSON shapes for host-exported status files; mark unknowns as `TBD` in `context/integrations/` until samples are provided.

## Context Routing Table

Load only the files relevant to your current task:

| If you are working on… | Read first |
| :--- | :--- |
| Understanding product goals & features | `context/product-brief.md` |
| Checking security, operational, or design rules | `context/invariants.md` |
| UI layout, styling, colors, or component design | `context/design-system.md` |
| Docker, mounts, networks, env vars, or reverse proxy | `context/deployment-contract.md` |
| An external data source or API integration | `context/integrations/CONTEXT.md` (then the specific contract) |
| Local dev mock data or sample configs | `fixtures/CONTEXT.md` |
| Making a tech-stack or architecture choice | `work/CONTEXT.md` and `work/decisions/` |
| Planning or executing a scoped task | `work/CONTEXT.md` and `work/tasks/` |

## Repository Structure

```text
clocktower/
├── AGENTS.md                  # [Catalog] You are here — root router & rules
├── README.md                  # Human-facing overview
├── .gitignore / .dockerignore # Layered VCS & build-context exclusions
├── .devcontainer/             # Standardized Linux dev & verification environment
├── scripts/                   # Repo hygiene & invariant verification scripts
├── context/                   # [Factory] Stable requirements, invariants & contracts
│   ├── CONTEXT.md
│   ├── product-brief.md
│   ├── invariants.md
│   ├── design-system.md
│   ├── deployment-contract.md
│   └── integrations/          # [Shelf] Uniform external integration contracts
├── fixtures/                  # [Factory] Sanitized local dev & test mock data
└── work/                      # [Product] Active ADRs, task queue & phase tracking
    ├── decisions/
    ├── reports/               # Phase report template & PHASE-N-report.md
    ├── tasks/                 # Scoped task briefs (TASK-001 .. TASK-008)
    └── phase-log.md           # Cross-phase metrics & hygiene dashboard
```

## Agent Working Rules

1. **Single Source of Truth:** Every requirement or contract lives in one canonical file under `context/`. Point to it—do not copy-paste rules across multiple Markdown files.
2. **Respect Factory vs. Product:** Put permanent requirements, schemas, and invariants in `context/` (Factory). Put proposals, ADRs, and active task checklists in `work/` (Product).
3. **Keep `AGENTS.md` small:** Add details to the appropriate `context/` file or local `CONTEXT.md`, never here. Only update this file when top-level structure, invariants, or routing paths change.
4. **Preserve the Walk Test:** Any new agent session with zero chat history must be able to orient itself, find the right contracts, and know project status purely from files on disk.
5. **Record decisions before building:** Significant architectural or stack choices go into `work/decisions/` using `ADR-000-template.md` before implementation begins.
