#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "$REPO_ROOT"

echo "=== Clocktower Repository Hygiene Check ==="
echo "Repository root: $REPO_ROOT"

# Collect tracked and non-ignored untracked paths (deduplicated, NUL-safe)
mapfile -d '' -t REPO_FILES < <(
  { git ls-files -z; git ls-files -z --others --exclude-standard; } | sort -zu
)

# ------------------------------------------------------------------------------
# Check 1: Secret Scan (Trivy)
# ------------------------------------------------------------------------------
echo ""
echo "[1/5] Running Trivy secret scan..."
trivy fs --scanners secret --exit-code 1 --skip-dirs '**/node_modules' .
echo "PASS: Trivy secret scan found no secrets."

# ------------------------------------------------------------------------------
# Check 2: Forbidden Tracked or Unignored Paths
# ------------------------------------------------------------------------------
echo ""
echo "[2/5] Checking for forbidden tracked or unignored paths..."
forbidden_failures=()

for file in "${REPO_FILES[@]}"; do
  [[ -z "$file" ]] && continue
  # Skip staged/working-tree deletions so deleted files do not false-fail
  [[ -f "$file" || -L "$file" ]] || continue

  is_forbidden=0
  if [[ "$file" =~ (^|/)\.env$ ]] || [[ "$file" =~ (^|/)\.env\..* ]]; then
    if [[ ! "$file" =~ ^\.env\.example$ ]] && [[ ! "$file" =~ ^deploy/\.env\.example$ ]]; then
      is_forbidden=1
    fi
  elif [[ "$file" =~ \.(pem|key|p12|pfx)$ ]]; then
    is_forbidden=1
  elif [[ "$file" =~ (^|/)node_modules(/|$) ]]; then
    is_forbidden=1
  elif [[ "$file" =~ ^frontend/dist(/|$) ]]; then
    is_forbidden=1
  elif [[ "$file" =~ ^backend/internal/webui/dist/.+ ]]; then
    if [[ ! "$file" =~ ^backend/internal/webui/dist/\.gitkeep$ ]]; then
      is_forbidden=1
    fi
  elif [[ "$file" =~ (^|/)playwright-report(/|$) ]] || [[ "$file" =~ (^|/)test-results(/|$) ]]; then
    is_forbidden=1
  elif [[ "$file" =~ (^|/)coverage(/|$) ]] || [[ "$file" =~ (^|/)coverage\..* ]]; then
    is_forbidden=1
  elif [[ "$file" =~ (^|/)\.vite(/|$) ]]; then
    is_forbidden=1
  elif [[ "$file" =~ \.sarif$ ]]; then
    is_forbidden=1
  fi

  if (( is_forbidden == 1 )); then
    forbidden_failures+=("$file")
  fi
done

if (( ${#forbidden_failures[@]} > 0 )); then
  echo "FAIL: Forbidden tracked or unignored paths detected:" >&2
  printf '  - %s\n' "${forbidden_failures[@]}" >&2
  exit 1
fi
echo "PASS: No forbidden tracked or unignored paths found."

# ------------------------------------------------------------------------------
# Check 3: Oversized Non-Ignored Regular Files (> 1,048,576 bytes / 1 MiB)
# ------------------------------------------------------------------------------
echo ""
echo "[3/5] Checking for non-ignored regular files > 1,048,576 bytes..."
max_bytes=1048576
oversized_failures=()

for file in "${REPO_FILES[@]}"; do
  [[ -z "$file" ]] && continue
  [[ ! -L "$file" && -f "$file" ]] || continue

  size="$(stat -c%s -- "$file")"
  if (( size > max_bytes )); then
    oversized_failures+=("$file (${size} bytes)")
  fi
done

if (( ${#oversized_failures[@]} > 0 )); then
  echo "FAIL: Non-ignored files exceeding ${max_bytes} bytes detected:" >&2
  printf '  - %s\n' "${oversized_failures[@]}" >&2
  exit 1
fi
echo "PASS: No non-ignored regular files exceed 1,048,576 bytes."

# ------------------------------------------------------------------------------
# Check 4: CRLF Line Endings in Linux-Targeted Text Files (.gitattributes eol=lf)
# ------------------------------------------------------------------------------
echo ""
echo "[4/5] Checking Linux-targeted text files for CRLF line endings..."
crlf_failures=()

for file in "${REPO_FILES[@]}"; do
  [[ -z "$file" ]] && continue
  [[ ! -L "$file" && -f "$file" ]] || continue

  base="${file##*/}"
  case "$base" in
    *.sh|*.bash|*.go|go.mod|go.sum|*.ts|*.tsx|*.js|*.jsx|*.mjs|*.cjs|*.css|*.html|*.json|*.jsonc|*.yml|*.yaml|*.md|Dockerfile*|Makefile|.dockerignore|.gitignore|.gitattributes)
      if LC_ALL=C grep -qa $'\r' -- "$file"; then
        crlf_failures+=("$file")
      fi
      ;;
  esac
done

if (( ${#crlf_failures[@]} > 0 )); then
  echo "FAIL: CRLF line endings detected in Linux-targeted text files:" >&2
  printf '  - %s\n' "${crlf_failures[@]}" >&2
  exit 1
fi
echo "PASS: All Linux-targeted text files use LF line endings."

# ------------------------------------------------------------------------------
# Check 5: Ignored Path Audit
# ------------------------------------------------------------------------------
echo ""
echo "[5/5] Auditing ignored paths (git status --ignored --short)..."
ignored_paths="$(git status --ignored --short | grep '^!!' || true)"
if [[ -n "$ignored_paths" ]]; then
  echo "Ignored paths currently present in workspace (audit):"
  printf '%s\n' "$ignored_paths"
else
  echo "No ignored paths currently present in workspace."
fi

echo ""
echo "=== Repository Hygiene Check PASSED ==="
