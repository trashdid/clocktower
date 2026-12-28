#!/usr/bin/env bash
set -euo pipefail

echo "==> Verifying Clocktower devcontainer toolchain..."

FAIL=0

check_cmd() {
  local name="$1"
  local cmd="$2"
  if command -v "${name}" >/dev/null 2>&1; then
    local version
    version="$(eval "${cmd}" 2>&1 | head -n 1 || true)"
    printf "  [OK]   %-15s %s\n" "${name}" "${version}"
  else
    printf "  [FAIL] %-15s not found on PATH\n" "${name}"
    FAIL=1
  fi
}

check_cmd "go" "go version"
check_cmd "golangci-lint" "golangci-lint --version"
check_cmd "govulncheck" "govulncheck -version"
check_cmd "oapi-codegen" "oapi-codegen -version"
check_cmd "node" "node --version"
check_cmd "npm" "npm --version"
check_cmd "npx" "npx --version"
check_cmd "trivy" "trivy --version"
check_cmd "hadolint" "hadolint --version"
check_cmd "actionlint" "actionlint --version"
check_cmd "jq" "jq --version"
check_cmd "rg" "rg --version"
check_cmd "make" "make --version"

# Optional host-integrated tools (provided by Dev Container Features)
for opt in docker gh; do
  if command -v "${opt}" >/dev/null 2>&1; then
    version="$("${opt}" --version 2>&1 | head -n 1 || true)"
    printf "  [OK]   %-15s %s\n" "${opt}" "${version}"
  else
    printf "  [INFO] %-15s installed via Dev Container Feature at container launch\n" "${opt}"
  fi
done

# Verify Playwright Chromium cache exists
PW_DIR="${PLAYWRIGHT_BROWSERS_PATH:-/ms-playwright}"
if [[ -d "${PW_DIR}" ]] && find "${PW_DIR}" -maxdepth 2 -name "chromium*" | grep -q .; then
  printf "  [OK]   %-15s Chromium present in %s\n" "playwright" "${PW_DIR}"
else
  printf "  [FAIL] %-15s Chromium missing in %s\n" "playwright" "${PW_DIR}"
  FAIL=1
fi

if [[ "${FAIL}" -ne 0 ]]; then
  echo "==> Environment verification FAILED."
  exit 1
fi

echo "==> All required devcontainer tools verified."
