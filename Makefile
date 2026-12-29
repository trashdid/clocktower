SHELL := /usr/bin/env bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

.PHONY: help hygiene invariants openapi-validate actionlint hadolint ci-local codegen-go codegen-ts test-go test-fe build

help: ## Show available Make targets
	@echo "Clocktower developer & CI tasks:"
	@echo ""
	@grep -E '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

hygiene: ## Run repository hygiene and Trivy secret checks
	bash scripts/check-repo-hygiene.sh

invariants: ## Run architecture and contract invariant checks
	bash scripts/check-invariants.sh

openapi-validate: ## Validate api/openapi.yaml with oapi-codegen
	@if [[ ! -f api/openapi.yaml ]]; then \
		echo "FAIL: api/openapi.yaml not found." >&2; \
		exit 1; \
	fi
	oapi-codegen -generate types,chi-server,spec -package api api/openapi.yaml >/dev/null
	@echo "PASS: api/openapi.yaml validated with oapi-codegen."

actionlint: ## Lint GitHub Actions workflows with actionlint
	actionlint
	@echo "PASS: GitHub Actions workflows validated with actionlint."

hadolint: ## Lint Dockerfile with hadolint (if Dockerfile exists)
	@if [[ ! -f Dockerfile ]]; then \
		echo "SKIP: Dockerfile not present yet (Phase 6+); skipping hadolint."; \
	else \
		hadolint Dockerfile; \
		echo "PASS: Dockerfile validated with hadolint."; \
	fi

ci-local: hygiene invariants openapi-validate actionlint hadolint ## Run full local CI verification suite
	@echo "PASS: All ci-local checks succeeded."

codegen-go: ## Generate Go API bindings from api/openapi.yaml (if backend/ exists)
	@if [[ ! -f backend/go.mod ]]; then \
		echo "SKIP: backend/go.mod not present yet (Phase 2+); skipping Go codegen."; \
	elif [[ -f backend/internal/api/oapi-codegen.yaml ]]; then \
		(cd backend && oapi-codegen -config internal/api/oapi-codegen.yaml ../api/openapi.yaml); \
	else \
		mkdir -p backend/internal/api; \
		oapi-codegen -generate types,chi-server,spec -package api -o backend/internal/api/openapi.gen.go api/openapi.yaml; \
	fi

codegen-ts: ## Generate TypeScript OpenAPI types (if frontend/ exists)
	@if [[ ! -f frontend/package.json ]]; then \
		echo "SKIP: frontend/package.json not present yet (Phase 4+); skipping TypeScript codegen."; \
	else \
		mkdir -p frontend/src/api; \
		(cd frontend && npx openapi-typescript ../api/openapi.yaml -o src/api/schema.d.ts); \
	fi

test-go: ## Run Go backend tests with race detector (if backend/ exists)
	@if [[ ! -f backend/go.mod ]]; then \
		echo "SKIP: backend/go.mod not present yet (Phase 2+); skipping Go tests."; \
	else \
		(cd backend && go test -race -cover ./...); \
	fi

test-fe: ## Run frontend tests (if frontend/ exists)
	@if [[ ! -f frontend/package.json ]]; then \
		echo "SKIP: frontend/package.json not present yet (Phase 4+); skipping frontend tests."; \
	else \
		(cd frontend && npm run test); \
	fi

build: ## Build frontend and backend artifacts (skips components not yet present)
	@if [[ ! -f frontend/package.json ]]; then \
		echo "SKIP: frontend/package.json not present yet (Phase 4+); skipping frontend build."; \
	else \
		(cd frontend && npm run build); \
	fi
	@if [[ ! -f backend/go.mod ]]; then \
		echo "SKIP: backend/go.mod not present yet (Phase 2+); skipping backend build."; \
	else \
		(cd backend && go build ./...); \
	fi
