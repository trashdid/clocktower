# TASK-001: Create Standardized Dev Container Environment

- **Status:** Done
- **Owner:** AI Agent
- **Related ADRs:** ADR-001, ADR-002

## Context to Read First

- `AGENTS.md`
- `context/invariants.md`
- `context/deployment-contract.md`
- `work/decisions/ADR-001-tech-stack-and-packaging.md`
- `work/decisions/ADR-002-telemetry-and-data-sources.md`

## Scope

- **In scope:**
  - `.gitattributes` enforcing LF line endings for Linux scripts, configs, and source files.
  - `.devcontainer/Dockerfile` with Go, Node.js 22 LTS, Playwright + Chromium deps, OpenAPI codegen (`oapi-codegen`), Go linters/scanners (`golangci-lint`, `govulncheck`), CI/container scanners (`trivy`, `hadolint`, `actionlint`), and standard CLI utilities (`jq`, `ripgrep`, `make`).
  - `.devcontainer/devcontainer.json` with Docker-outside-of-Docker, GitHub CLI, port forwarding, and VS Code/Antigravity extensions.
  - `.devcontainer/post-create.sh` and `.devcontainer/verify-env.sh` to validate the full toolchain consistently for Antigravity agents and external contributors.
  - Build and verify the devcontainer image locally via Docker.
- **Out of scope:**
  - Future application implementation plans, app scaffolding (`backend/`, `frontend/`), and GitHub Actions workflow files (held off until operating inside the devcontainer).

## Definition of Done

- [x] `.gitattributes` added to prevent Windows CRLF script failures in Linux containers.
- [x] `.devcontainer/devcontainer.json`, `.devcontainer/Dockerfile`, `.devcontainer/post-create.sh`, and `.devcontainer/verify-env.sh` created.
- [x] Devcontainer image builds cleanly with Docker and `.devcontainer/verify-env.sh` passes inside the built container.

## Verification Check (Quality Gate)

- **Check type:** Automated Script
- **How to verify:** Build `.devcontainer/Dockerfile` and run `bash /tmp/verify-env.sh` (or workspace `.devcontainer/verify-env.sh`) inside the container, confirming exit code `0` and all expected tool versions reported.
