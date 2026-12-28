# ADR-001: Application Tech Stack, Packaging, and CI/CD Strategy

- **Status:** Accepted
- **Date:** 2026-12-28

## Context

Clocktower must replace `gethomepage/homepage` as a single-container, self-hosted server homepage deployed on Ubuntu Linux behind Nginx Proxy Manager and Authentik Forward Auth. See `context/product-brief.md`, `context/invariants.md`, and `context/deployment-contract.md`.

Key constraints:
- Minimal production Docker image size and very low idle RAM/CPU footprint on the home server.
- Single container exposing one HTTP port with zero-rebuild mounted config (`:ro`) and dynamic runtime icons (`:ro`).
- Clean, strongly typed boundaries that support parallel multi-agent development (primary: Antigravity) while remaining 100% standard and agent-agnostic for external Git contributors.
- Automated verification, security scanning, and release image publishing via GitHub Actions.

## Decision

1. **Backend:** **Go** (`net/http` / `chi`) compiling to a static Linux binary (`CGO_ENABLED=0` for production builds).
   - Serves `/api/*`, `/healthz`, runtime-mounted custom icons, and the compiled frontend static assets embedded via `//go:embed`.
   - Includes a built-in `--healthcheck` flag so container healthchecks work inside `distroless`/`scratch` without installing `curl` or `wget`.
2. **Frontend:** **React + Vite + TypeScript + Tailwind CSS**, compiled to static HTML/CSS/JS at Docker build time (adding zero server runtime memory overhead).
   - Uses accessible headless primitives (e.g., Radix UI, `cmdk`) and CSS design tokens matching `context/design-system.md`.
3. **API Contract:** **OpenAPI 3.1** specification as the canonical backend/frontend contract, generating typed Go (`oapi-codegen`) and TypeScript (`openapi-typescript`) bindings.
4. **Production Container Packaging:** Multi-stage Docker build (`node` frontend builder -> `golang` static binary builder -> `gcr.io/distroless/static-debian12:nonroot`), targeting ~15–25 MB image size and ~10–25 MB idle RAM.
5. **Development Environment & CI/CD:**
   - Standard `.devcontainer/` providing Linux-native Go, Node/React, Playwright, Docker-outside-of-Docker, OpenAPI codegen, and security scanners (`govulncheck`, `trivy`, `hadolint`, `actionlint`) so local/agent runs match CI.
   - GitHub Actions pipelines (to be implemented once inside the devcontainer) for PR checks (lint, unit/RBAC tests, Playwright E2E, vulnerability/Dockerfile/container scans) and tagged release builds published to GHCR.

## Alternatives Considered

- **Rust (`Axum`) + React:** Slightly lower idle RAM (~5–15 MB), but slower compile cycles and async/borrow-checker friction reduce multi-agent iteration speed for an I/O-bound homepage BFF.
- **TypeScript (`Hono` on Bun or Node Alpine) + React:** Single-language stack with shared Zod schemas, but ships a heavier runtime (~60–180 MB image, ~35–90 MB idle RAM).
- **Go `templ` + HTMX:** Ultra-minimal client JS, but rich interactive features (command palette over large groups, instant client filtering, dark glassmorphic admin modals) are cleaner and easier to test in a typed SPA.

## Consequences & Contract Updates

- **Positive:** Tiny single-container production footprint, fast compile/test loops (`go test`, `vitest`, Playwright), strict typing across agent boundaries, and standard Git/GitHub Actions workflow independent of any specific agent runner.
- **Trade-offs / Risks:** Two languages (Go + TypeScript) in one repository; mitigated by generating both sides' API types from a single OpenAPI spec.
- **Files in `context/` to update (if any):** None yet (all existing `context/` contracts remain satisfied).
