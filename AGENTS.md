# AGENTS.md — Clocktower

> **Catalog (Root Entry Point):** Read this file first in every session. Keep it lean—detailed specifications live in `context/` and active work lives in `work/`. Follow the routing table below so you load only the files needed for your task.

## Project Identity

**Clocktower** is a custom, self-hosted server homepage web application designed to replace `gethomepage/homepage` with greater flexibility, richer observability, and tighter identity/RBAC integration.

- **Development model:** Built and tested offsite; deployed to an Ubuntu Linux home server as a single Docker container image with pluggable authentication (native OIDC or generic reverse-proxy Forward Auth).
- **Current stage:** Phases 0–12 (`TASK-001`–`TASK-014`, all `ADR-001`–`ADR-008` Accepted, including `v0.5.1` server-persisted per-user preferences) are complete and ready to tag **`v0.6.0`** (see `work/CONTEXT.md` and `work/phase-log.md`). Git commits, tags, and pushes are strictly human-only.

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
| API endpoints, request/response schemas, or codegen | `api/openapi.yaml` and `Makefile` |
| Docker, mounts, networks, env vars, or reverse proxy | `context/deployment-contract.md`, `Dockerfile`, and `deploy/` |
| An external data source or API integration | `context/integrations/CONTEXT.md` (then the specific contract) |
| Local dev mock data or sample configs | `fixtures/CONTEXT.md` |
| App widget presets, exporters & host systemd units | `docs/recipes/README.md` |
| Making a tech-stack or architecture choice | `work/CONTEXT.md` and `work/decisions/` |
| Planning or executing a scoped task | `work/CONTEXT.md` and `work/tasks/` |

## Repository Structure

```text
clocktower/
├── AGENTS.md                  # [Catalog] You are here — root router & rules
├── README.md                  # Human-facing overview & navigation
├── Dockerfile                 # Multi-stage Node 22 + Go 1.26.12+ -> distroless:nonroot
├── Makefile                   # Local CI, codegen, test & build targets
├── .gitignore / .dockerignore # Layered VCS & build-context exclusions
├── .devcontainer/             # Standardized Linux dev & verification environment
├── .github/workflows/         # CI (ci.yml) & Trivy-gated GHCR release (release.yml)
├── api/                       # Canonical OpenAPI 3.1 contract (openapi.yaml)
├── backend/                   # Go backend, pluggable auth/RBAC, adapters & mockserver
├── frontend/                  # React/Vite/TS/Tailwind SPA, unit tests & Playwright E2E
├── deploy/                    # Production & offsite dev Compose + .env.example
├── docs/                      # Assets & decoupled widget recipes/exporters (docs/recipes/)
├── scripts/                   # Repo hygiene, invariant checks & smoke verification
├── context/                   # [Factory] Stable requirements, invariants & contracts
│   ├── CONTEXT.md
│   ├── product-brief.md
│   ├── invariants.md
│   ├── design-system.md
│   ├── deployment-contract.md
│   └── integrations/          # [Shelf] Uniform external integration contracts
├── fixtures/                  # [Factory] Sanitized local dev & test mock data
└── work/                      # [Product] Active ADRs, task queue & phase tracking
    ├── decisions/             # Accepted ADRs (ADR-001 .. ADR-008)
    ├── reports/               # Phase report template & PHASE-0..12-report.md
    ├── tasks/                 # Scoped task briefs (TASK-001 .. TASK-014)
    └── phase-log.md           # Cross-phase metrics & hygiene dashboard
```

## Agent Working Rules

1. **Single Source of Truth:** Every requirement or contract lives in one canonical file under `context/`. Point to it—do not copy-paste rules across multiple Markdown files.
2. **Respect Factory vs. Product:** Put permanent requirements, schemas, and invariants in `context/` (Factory). Put proposals, ADRs, and active task checklists in `work/` (Product).
3. **Keep `AGENTS.md` small:** Add details to the appropriate `context/` file or local `CONTEXT.md`, never here. Only update this file when top-level structure, invariants, or routing paths change.
4. **Preserve the Walk Test:** Any new agent session with zero chat history must be able to orient itself, find the right contracts, and know project status purely from files on disk.
5. **Record decisions before building:** Significant architectural or stack choices go into `work/decisions/` using `ADR-000-template.md` before implementation begins.
