#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
cd "$REPO_ROOT"

FAIL=0

pass() {
  echo "PASS: $1"
}

fail() {
  echo "FAIL: $1" >&2
  FAIL=1
}

echo "=== Clocktower Invariants Check ==="
echo "Repository root: $REPO_ROOT"

# ------------------------------------------------------------------------------
# Check 1: No /var/run/docker.sock or network_mode: host in runtime/CI/fixture files
# ------------------------------------------------------------------------------
echo ""
echo "[1/6] Checking for forbidden docker.sock mounts or network_mode: host..."

shopt -s nullglob
check_targets=()
for candidate in deploy .github backend frontend fixtures Dockerfile* compose*.yml compose*.yaml docker-compose*.yml docker-compose*.yaml; do
  if [[ -e "$candidate" ]]; then
    check_targets+=("$candidate")
  fi
done
shopt -u nullglob

if (( ${#check_targets[@]} == 0 )); then
  pass "No target paths present to scan yet."
else
  forbidden_matches=""
  for target in "${check_targets[@]}"; do
    matches="$(
      grep -rnE \
        --exclude-dir=node_modules \
        --exclude-dir=.git \
        --exclude-dir=dist \
        --exclude-dir=.vite \
        --exclude-dir=coverage \
        '/var/run/docker\.sock|network_mode:[[:space:]]*["'\'']?host["'\'']?' \
        "$target" || true
    )"
    if [[ -n "$matches" ]]; then
      forbidden_matches+="${matches}"$'\n'
    fi
  done

  if [[ -n "$forbidden_matches" ]]; then
    fail "Forbidden /var/run/docker.sock or network_mode: host reference detected:"
    printf '%s' "$forbidden_matches" >&2
  else
    pass "No /var/run/docker.sock or network_mode: host references found outside docs."
  fi
fi

# ------------------------------------------------------------------------------
# Check 2: OpenAPI 3.1 contract validation & security invariants
# ------------------------------------------------------------------------------
echo ""
echo "[2/6] Validating api/openapi.yaml with oapi-codegen and security rules..."

if [[ ! -f api/openapi.yaml ]]; then
  fail "api/openapi.yaml does not exist."
else
  if oapi-codegen -generate types,chi-server,spec -package api api/openapi.yaml >/dev/null; then
    pass "api/openapi.yaml passes oapi-codegen validation."
  else
    fail "api/openapi.yaml failed oapi-codegen validation."
  fi

  if awk '
    function ltrim(s) { sub(/^[[:space:]]+/, "", s); return s }
    function rtrim(s) { sub(/[[:space:]]+$/, "", s); return s }
    function trim(s)  { return rtrim(ltrim(s)) }
    function strip_quotes(s) {
      s = trim(s)
      if ((s ~ /^".*"$/) || (s ~ /^\x27.*\x27$/)) {
        s = substr(s, 2, length(s) - 2)
      }
      return s
    }
    function reset_op() {
      cur_op = ""
      op_key = ""
      op_child_indent = -1
      in_responses = 0
      resp_indent = -1
      code_indent = -1
    }
    function reset_path() {
      cur_path = ""
      method_indent = -1
      reset_op()
    }
    BEGIN {
      in_paths = 0
      path_indent = -1
      op_count = 0
      reset_path()
    }
    {
      line = $0
      # Ignore blank lines and full-line comments
      if (line ~ /^[[:space:]]*$/ || line ~ /^[[:space:]]*#/) next

      # Detect top-level keys (0 leading spaces)
      if (line ~ /^[^[:space:]#]/) {
        if (line ~ /^paths:[[:space:]]*(#.*)?$/) {
          in_paths = 1
          reset_path()
          next
        } else if (in_paths) {
          in_paths = 0
          reset_path()
        }
      }

      if (!in_paths) next

      # Compute leading spaces
      match(line, /^[ ]*/)
      indent = RLENGTH

      # Detect first path key inside paths: to learn path indentation depth
      if (path_indent < 0 && indent > 0 && line ~ /^[ ]+["\x27]?\/[^:]*["\x27]?:[[:space:]]*(#.*)?$/) {
        path_indent = indent
      }

      # Transition at or above path_indent
      if (path_indent > 0 && indent <= path_indent) {
        reset_path()
        if (indent == path_indent && line ~ /^[ ]+["\x27]?\/[^:]*["\x27]?:[[:space:]]*(#.*)?$/) {
          key = line
          sub(/:[[:space:]]*(#.*)?$/, "", key)
          cur_path = strip_quotes(key)
          path_seen[cur_path] = 1
        }
        next
      }

      if (cur_path == "") next

      # Learn path-item child indentation depth (HTTP methods, parameters, etc.)
      if (method_indent < 0) {
        method_indent = indent
      }

      # Transition at or above method_indent
      if (indent <= method_indent) {
        reset_op()
        if (indent == method_indent && line ~ /^[ ]+["\x27]?(get|put|post|delete|options|head|patch|trace)["\x27]?:[[:space:]]*(#.*)?$/) {
          method = line
          sub(/:[[:space:]]*(#.*)?$/, "", method)
          cur_op = strip_quotes(method)
          op_key = cur_path SUBSEP cur_op
          if (!(op_key in op_seen)) {
            op_seen[op_key] = 1
            op_keys[++op_count] = op_key
            op_path[op_key] = cur_path
            op_method[op_key] = cur_op
            has_unauth[op_key] = 0
            has_401[op_key] = 0
            has_403[op_key] = 0
          }
          path_op_count[cur_path]++
        }
        next
      }

      if (cur_op == "") next

      # Inside an HTTP operation (indent > method_indent)
      if (op_child_indent < 0) {
        op_child_indent = indent
      }

      if (in_responses && indent <= resp_indent) {
        in_responses = 0
        resp_indent = -1
        code_indent = -1
      }

      if (indent == op_child_indent) {
        if (line ~ /^[ ]+security:[[:space:]]*\[[[:space:]]*\][[:space:]]*(#.*)?$/) {
          has_unauth[op_key] = 1
        } else if (line ~ /^[ ]+responses:[[:space:]]*(#.*)?$/) {
          in_responses = 1
          resp_indent = indent
          code_indent = -1
        }
        next
      }

      if (in_responses && indent > resp_indent) {
        if (code_indent < 0) {
          code_indent = indent
        }
        if (indent == code_indent) {
          if (line ~ /^[ ]+["\x27]?401["\x27]?:/) {
            has_401[op_key] = 1
          } else if (line ~ /^[ ]+["\x27]?403["\x27]?:/) {
            has_403[op_key] = 1
          }
        }
      }
    }
    END {
      err = 0
      unauth_paths[1] = "/healthz"
      unauth_paths[2] = "/icons/{filename}"
      unauth_paths[3] = "/custom.css"
      for (i = 1; i <= 3; i++) {
        up = unauth_paths[i]
        if (!path_seen[up]) {
          printf "Missing %s path in api/openapi.yaml\n", up > "/dev/stderr"
          err = 1
        } else if (!path_op_count[up]) {
          printf "No HTTP operations found under %s in api/openapi.yaml\n", up > "/dev/stderr"
          err = 1
        }
      }

      api_op_count = 0
      admin_op_count = 0
      for (i = 1; i <= op_count; i++) {
        ok = op_keys[i]
        p = op_path[ok]
        m = toupper(op_method[ok])
        if (p == "/healthz" || p == "/icons/{filename}" || p == "/custom.css") {
          if (!has_unauth[ok]) {
            printf "Unauthenticated operation %s %s in api/openapi.yaml must declare security: []\n", m, p > "/dev/stderr"
            err = 1
          }
        }
        if (p ~ /^\/api\/v1\//) {
          api_op_count++
          if (!has_401[ok]) {
            printf "API operation %s %s missing required 401 response\n", m, p > "/dev/stderr"
            err = 1
          }
        }
        if (p ~ /^\/api\/v1\/admin\//) {
          admin_op_count++
          if (!has_401[ok] || !has_403[ok]) {
            printf "Admin operation %s %s missing required 401/403 responses (401=%d, 403=%d)\n", m, p, has_401[ok], has_403[ok] > "/dev/stderr"
            err = 1
          }
        }
      }

      if (api_op_count == 0) {
        print "No /api/v1/* operations found in api/openapi.yaml" > "/dev/stderr"
        err = 1
      }
      if (admin_op_count == 0) {
        print "No /api/v1/admin/* operations found in api/openapi.yaml" > "/dev/stderr"
        err = 1
      }
      exit err
    }
  ' api/openapi.yaml; then
    pass "api/openapi.yaml defines security: [] on /healthz, /icons/{filename}, /custom.css operations, 401 on /api/v1/* operations, and 401/403 on all /api/v1/admin/* operations."
  else
    fail "api/openapi.yaml failed per-operation security/401/403 response checks."
  fi
fi

# ------------------------------------------------------------------------------
# Check 3: Integration contracts & TBD host-exported JSON boundary
# ------------------------------------------------------------------------------
echo ""
echo "[3/6] Checking integration contracts in context/integrations/..."

ALL_CONTRACTS=(
  "authentication.md"
  "docker-socket-proxy.md"
  "media-highlights.md"
  "host-telemetry-weather.md"
  "security-ips.md"
  "backup-dr.md"
  "service-updates.md"
  "admin-actions.md"
  "service-catalog.md"
  "widgets.md"
)

TBD_CONTRACTS=(
  "media-highlights.md"
  "security-ips.md"
  "backup-dr.md"
  "service-updates.md"
)

missing_contracts=()
for c in "${ALL_CONTRACTS[@]}"; do
  if [[ ! -s "context/integrations/${c}" ]]; then
    missing_contracts+=("context/integrations/${c}")
  fi
done

if (( ${#missing_contracts[@]} > 0 )); then
  fail "Missing or empty integration contracts: ${missing_contracts[*]}"
else
  pass "All 10 integration contracts exist in context/integrations/."
fi

missing_tbd=()
for c in "${TBD_CONTRACTS[@]}"; do
  if [[ -f "context/integrations/${c}" ]] && ! grep -q 'TBD' "context/integrations/${c}"; then
    missing_tbd+=("context/integrations/${c}")
  fi
done

if (( ${#missing_tbd[@]} > 0 )); then
  fail "Host-exported JSON contracts missing explicit TBD schema marker: ${missing_tbd[*]}"
else
  pass "Host-exported JSON contracts explicitly mark unconfirmed raw schemas as TBD."
fi

if [[ ! -f context/integrations/CONTEXT.md ]]; then
  fail "context/integrations/CONTEXT.md is missing."
else
  unregistered=()
  for c in "${ALL_CONTRACTS[@]}"; do
    if ! grep -qF "$c" context/integrations/CONTEXT.md; then
      unregistered+=("$c")
    fi
  done
  if (( ${#unregistered[@]} > 0 )); then
    fail "context/integrations/CONTEXT.md missing entries for: ${unregistered[*]}"
  else
    pass "context/integrations/CONTEXT.md registers all 10 integration contracts."
  fi
fi

# ------------------------------------------------------------------------------
# Check 4: Design system, deployment contract & product brief tokens/hooks
# ------------------------------------------------------------------------------
echo ""
echo "[4/6] Checking default theme tokens, DOM hooks, and custom.css contract..."

TOKEN_DOC_FILES=(
  "context/design-system.md"
  "context/product-brief.md"
)
TOKEN_MARKERS=(
  "--ct-"
  "data-ct-"
  'data-ct-theme="default"'
  "CLOCKTOWER_CUSTOM_CSS_PATH"
)

doc_failures=()
for doc in "${TOKEN_DOC_FILES[@]}"; do
  if [[ ! -f "$doc" ]]; then
    doc_failures+=("${doc} (missing file)")
    continue
  fi
  for marker in "${TOKEN_MARKERS[@]}"; do
    if ! grep -qF -- "$marker" "$doc"; then
      doc_failures+=("${doc} missing '${marker}'")
    fi
  done
done

if [[ ! -f context/deployment-contract.md ]]; then
  doc_failures+=("context/deployment-contract.md (missing file)")
else
  for marker in "CLOCKTOWER_CUSTOM_CSS_PATH" "/custom.css"; do
    if ! grep -qF -- "$marker" context/deployment-contract.md; then
      doc_failures+=("context/deployment-contract.md missing '${marker}'")
    fi
  done
fi

if (( ${#doc_failures[@]} > 0 )); then
  fail "Design/deployment/product contract check failed:"
  printf '  - %s\n' "${doc_failures[@]}" >&2
else
  pass "Design system, product brief, and deployment contract document default theme tokens/hooks (--ct-, data-ct-, data-ct-theme=\"default\") and CLOCKTOWER_CUSTOM_CSS_PATH (/custom.css)."
fi

# ------------------------------------------------------------------------------
# Check 5: Fixtures validation (icons, custom.css size cap, valid JSONs)
# ------------------------------------------------------------------------------
echo ""
echo "[5/6] Validating fixtures/services.yaml icons, custom.css size, and JSON fixtures..."

if [[ ! -f fixtures/services.yaml ]]; then
  fail "fixtures/services.yaml does not exist."
else
  mapfile -t referenced_icons < <(
    awk '
      {
        line = $0
        if (line ~ /^[[:space:]]*#/) next
        if (match(line, /^[[:space:]]*(-[[:space:]]*)?icon:[[:space:]]*/)) {
          val = substr(line, RLENGTH + 1)
          sub(/^[[:space:]]+/, "", val)
          if (val ~ /^"[^"]*"/) {
            match(val, /^"[^"]*"/)
            val = substr(val, 2, RLENGTH - 2)
          } else if (val ~ /^\x27[^\x27]*\x27/) {
            match(val, /^\x27[^\x27]*\x27/)
            val = substr(val, 2, RLENGTH - 2)
          } else {
            sub(/[[:space:]]*#.*$/, "", val)
            sub(/[[:space:]]+$/, "", val)
          }
          if (val != "" && val != "null" && val != "~") {
            print val
          }
        }
      }
    ' fixtures/services.yaml | sort -u
  )

  if (( ${#referenced_icons[@]} == 0 )); then
    fail "No icon: entries found in fixtures/services.yaml."
  else
    invalid_icons=()
    missing_icons=()
    for icon in "${referenced_icons[@]}"; do
      if [[ ! "$icon" =~ ^[a-zA-Z0-9._-]+$ ]] || [[ "$icon" == *".."* ]] || [[ "$icon" == *"/"* ]]; then
        invalid_icons+=("$icon")
        continue
      fi
      if [[ ! -f "fixtures/icons/${icon}" ]]; then
        missing_icons+=("fixtures/icons/${icon}")
      fi
    done
    if (( ${#invalid_icons[@]} > 0 )); then
      fail "Invalid or path-traversal icon filename(s) in fixtures/services.yaml (must match ^[a-zA-Z0-9._-]+$ with no '..' or '/'):"
      printf '  - %s\n' "${invalid_icons[@]}" >&2
    fi
    if (( ${#missing_icons[@]} > 0 )); then
      fail "Missing icon files referenced in fixtures/services.yaml:"
      printf '  - %s\n' "${missing_icons[@]}" >&2
    fi
    if (( ${#invalid_icons[@]} == 0 && ${#missing_icons[@]} == 0 )); then
      pass "All ${#referenced_icons[@]} icon(s) referenced in fixtures/services.yaml are safe filenames and exist in fixtures/icons/."
    fi
  fi
fi

if [[ ! -f fixtures/custom.css ]]; then
  fail "fixtures/custom.css does not exist."
else
  css_bytes="$(stat -c%s -- fixtures/custom.css)"
  if (( css_bytes > 524288 )); then
    fail "fixtures/custom.css exceeds 524288 bytes (${css_bytes} bytes)."
  else
    pass "fixtures/custom.css size is ${css_bytes} bytes (<= 524288)."
  fi
fi

malformed_fixture="fixtures/status/degraded/security-malformed.json"
if [[ ! -f "$malformed_fixture" ]]; then
  fail "Expected malformed fixture ${malformed_fixture} does not exist."
elif jq empty "$malformed_fixture" >/dev/null 2>&1; then
  fail "${malformed_fixture} unexpectedly passed jq empty (expected intentionally malformed JSON)."
else
  pass "${malformed_fixture} exists and intentionally fails jq empty."
fi

mapfile -t json_fixtures < <(find fixtures -type f -name '*.json' | sort)
if (( ${#json_fixtures[@]} == 0 )); then
  fail "No JSON fixture files found under fixtures/."
else
  json_checked=0
  json_failures=()
  for jf in "${json_fixtures[@]}"; do
    if [[ "$jf" == "$malformed_fixture" ]]; then
      continue
    fi
    json_checked=$((json_checked + 1))
    if ! jq empty "$jf" >/dev/null 2>&1; then
      json_failures+=("$jf")
    fi
  done

  if (( json_checked == 0 )); then
    fail "No valid JSON fixtures found to validate."
  elif (( ${#json_failures[@]} > 0 )); then
    fail "Invalid JSON in fixture files:"
    printf '  - %s\n' "${json_failures[@]}" >&2
  else
    pass "All ${json_checked} valid JSON fixtures pass jq empty."
  fi
fi

for wf in "fixtures/status/widgets/homelab-storage.json" "fixtures/status/widgets/jellyfin-continue/alice.json"; do
  if [[ ! -s "$wf" ]]; then
    fail "Required widget fixture ${wf} is missing or empty."
  fi
done
if [[ -f "fixtures/status/widgets/jellyfin-continue/bob.json" ]]; then
  fail "fixtures/status/widgets/jellyfin-continue/bob.json must remain omitted to exercise missing per-user widget state."
fi

# ------------------------------------------------------------------------------
# Check 6: No hardcoded fixtures/ default paths in backend/ or frontend/ source
# ------------------------------------------------------------------------------
echo ""
echo "[6/6] Checking backend/ and frontend/ for hardcoded fixtures/ default paths..."

hardcoded_matches=""
if [[ -d backend ]]; then
  while IFS= read -r -d '' src; do
    m="$(grep -nE '["'\''`](\.\.?/)*fixtures/' "$src" || true)"
    if [[ -n "$m" ]]; then
      while IFS= read -r line; do
        hardcoded_matches+="${src}:${line}"$'\n'
      done <<< "$m"
    fi
  done < <(
    find backend -type f \( -name '*.go' -o -name '*.yaml' -o -name '*.yml' \) \
      ! -name '*_test.go' ! -path '*/testdata/*' ! -path '*/vendor/*' ! -path '*/.git/*' -print0
  )
fi

if [[ -d frontend ]]; then
  while IFS= read -r -d '' src; do
    m="$(grep -nE '["'\''`](\.\.?/)*fixtures/' "$src" || true)"
    if [[ -n "$m" ]]; then
      while IFS= read -r line; do
        hardcoded_matches+="${src}:${line}"$'\n'
      done <<< "$m"
    fi
  done < <(
    find frontend -type f \( -name '*.ts' -o -name '*.tsx' -o -name '*.js' -o -name '*.jsx' -o -name '*.mts' -o -name '*.cts' \) \
      ! -name '*.test.*' ! -name '*.spec.*' \
      ! -path '*/node_modules/*' ! -path '*/dist/*' ! -path '*/.vite/*' \
      ! -path '*/coverage/*' ! -path '*/__tests__/*' ! -path '*/e2e/*' ! -path '*/tests/*' -print0
  )
fi

if [[ -n "$hardcoded_matches" ]]; then
  fail "Hardcoded fixtures/ default paths detected in non-test source files:"
  printf '%s' "$hardcoded_matches" >&2
elif [[ ! -d backend && ! -d frontend ]]; then
  pass "Skipped hardcoded fixtures/ check (backend/ and frontend/ not yet present)."
else
  pass "No hardcoded fixtures/ default paths found in backend/ or frontend/ source files."
fi

echo ""
if (( FAIL != 0 )); then
  echo "=== Invariants Check FAILED ===" >&2
  exit 1
fi

echo "=== Invariants Check PASSED ==="
