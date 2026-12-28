#!/usr/bin/env bash
set -euo pipefail

echo "==> Running Clocktower devcontainer post-create setup..."

# Ensure Go workspace directories are writable by the current user
mkdir -p "${GOPATH:-$HOME/go}/bin" "${GOPATH:-$HOME/go}/pkg"

# Hydrate project dependencies automatically when modules exist
if [[ -f "backend/go.mod" ]]; then
  echo "==> Downloading Go module dependencies (backend/go.mod)..."
  (cd backend && go mod download)
elif [[ -f "go.mod" ]]; then
  echo "==> Downloading Go module dependencies (go.mod)..."
  go mod download
fi

if [[ -f "frontend/package-lock.json" ]]; then
  echo "==> Installing frontend dependencies (frontend/package-lock.json)..."
  (cd frontend && npm ci)
elif [[ -f "frontend/package.json" ]]; then
  echo "==> Installing frontend dependencies (frontend/package.json)..."
  (cd frontend && npm install)
fi

bash .devcontainer/verify-env.sh
