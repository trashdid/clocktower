#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d)"
MOCK_PID=""
CT_PID=""
MOCK_LOG="$TMP_DIR/mockserver.log"
CT_LOG="$TMP_DIR/clocktower.log"
SMOKE_PASSED=0

stop_process() {
  local pid="${1:-}"
  if [[ -z "$pid" ]]; then
    return 0
  fi
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null || true
    for _ in $(seq 1 30); do
      if ! kill -0 "$pid" 2>/dev/null; then
        break
      fi
      sleep 0.1
    done
    if kill -0 "$pid" 2>/dev/null; then
      kill -9 "$pid" 2>/dev/null || true
    fi
  fi
  wait "$pid" 2>/dev/null || true
}

cleanup() {
  local rc=$?
  stop_process "$CT_PID"
  CT_PID=""
  stop_process "$MOCK_PID"
  MOCK_PID=""

  if (( rc != 0 || SMOKE_PASSED == 0 )); then
    if [[ -s "$MOCK_LOG" ]]; then
      echo "--- mockserver.log (tail) ---" >&2
      tail -n 30 "$MOCK_LOG" >&2 || true
    fi
    if [[ -s "$CT_LOG" ]]; then
      echo "--- clocktower.log (tail) ---" >&2
      tail -n 40 "$CT_LOG" >&2 || true
    fi
  fi

  rm -rf "$TMP_DIR"
  exit "$rc"
}
trap cleanup EXIT

for cmd in go jq curl python3; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "FAIL: required tool '$cmd' not found in PATH" >&2
    exit 1
  fi
done

fail() {
  echo "FAIL: $1" >&2
  exit 1
}

pass() {
  echo "PASS: $1"
}

assert_eq() {
  local label="$1"
  local actual="$2"
  local expected="$3"
  if [[ "$actual" != "$expected" ]]; then
    fail "$label (expected '$expected', got '$actual')"
  fi
  pass "$label"
}

assert_jq() {
  local label="$1"
  local file="$2"
  local expr="$3"
  if ! jq -e "$expr" "$file" >/dev/null 2>&1; then
    echo "--- response body ($file) ---" >&2
    cat "$file" >&2 || true
    echo "" >&2
    fail "$label (jq assertion failed: $expr)"
  fi
  pass "$label"
}

wait_for_healthz() {
  local name="$1"
  local url="$2"
  local pid="$3"
  for _ in $(seq 1 50); do
    if ! kill -0 "$pid" 2>/dev/null; then
      fail "$name exited before becoming healthy"
    fi
    if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
      pass "$name ready at $url"
      return 0
    fi
    sleep 0.1
  done
  fail "$name did not become ready at $url within 5s"
}

http_request() {
  local method="$1"
  local url="$2"
  local out_body="$3"
  shift 3
  curl -sS --max-time 5 -X "$method" -o "$out_body" -w '%{http_code}' "$@" "$url"
}

extract_location() {
  local headers_file="$1"
  awk 'BEGIN{IGNORECASE=1} /^Location:/{sub(/^[^:]*:[[:space:]]*/, ""); gsub(/\r/, ""); print; exit}' "$headers_file"
}

rewrite_json_field() {
  local file="$1"
  local filter="$2"
  local ts="$3"
  local tmp_file="${file}.tmp"
  jq --arg ts "$ts" "$filter" "$file" > "$tmp_file"
  mv "$tmp_file" "$file"
}

echo "=== Clocktower Phase 3 Smoke Check ==="

mkdir -p "$TMP_DIR/bin" "$TMP_DIR/triggers" "$TMP_DIR/resp"

echo "[1/5] Building temporary clocktower and mockserver binaries..."
(
  cd "$REPO_ROOT/backend"
  go build -o "$TMP_DIR/bin/clocktower" ./cmd/clocktower
  go build -o "$TMP_DIR/bin/mockserver" ./cmd/mockserver
)
pass "Built temporary binaries in $TMP_DIR/bin"

echo "[2/5] Allocating ephemeral localhost ports and preparing status fixtures..."
read -r MOCK_PORT CT_PORT < <(python3 -c '
import socket
s1 = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s1.bind(("127.0.0.1", 0))
s2 = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s2.bind(("127.0.0.1", 0))
print(s1.getsockname()[1], s2.getsockname()[1])
s1.close()
s2.close()
')

cp -R "$REPO_ROOT/fixtures/status" "$TMP_DIR/status"
NOW_UTC="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
rewrite_json_field "$TMP_DIR/status/media/alice.json" '.lastUpdated = $ts' "$NOW_UTC"
rewrite_json_field "$TMP_DIR/status/security-ok.json" '.generatedAt = $ts' "$NOW_UTC"
rewrite_json_field "$TMP_DIR/status/backups-ok.json" '.generatedAt = $ts' "$NOW_UTC"
rewrite_json_field "$TMP_DIR/status/updates-ok.json" '.generatedAt = $ts' "$NOW_UTC"
pass "Prepared date-independent happy-path status copies (ts=$NOW_UTC) and preserved degraded fixtures"

echo "[3/5] Starting mockserver on 127.0.0.1:${MOCK_PORT}..."
"$TMP_DIR/bin/mockserver" \
  --addr "127.0.0.1:${MOCK_PORT}" \
  --issuer-url "http://127.0.0.1:${MOCK_PORT}" \
  --auth-dir "$REPO_ROOT/fixtures/auth" \
  --docker-containers "$REPO_ROOT/fixtures/docker/containers.json" \
  --weather-file "$REPO_ROOT/fixtures/weather/openmeteo-forecast.json" \
  --client-id "clocktower-oidc" \
  --redirect-uri "http://127.0.0.1:${CT_PORT}/auth/callback" \
  >"$MOCK_LOG" 2>&1 &
MOCK_PID=$!
wait_for_healthz "mockserver" "http://127.0.0.1:${MOCK_PORT}/healthz" "$MOCK_PID"

start_clocktower() {
  local auth_mode="$1"
  local sec_path="$2"
  local bkp_path="$3"
  local upd_path="$4"
  shift 4

  env \
    CLOCKTOWER_ADDR="127.0.0.1:${CT_PORT}" \
    CLOCKTOWER_AUTH_MODE="$auth_mode" \
    CLOCKTOWER_ADMIN_GROUP="admins" \
    CLOCKTOWER_SERVICES_CONFIG_PATH="$REPO_ROOT/fixtures/services.yaml" \
    CLOCKTOWER_ICONS_DIR="$REPO_ROOT/fixtures/icons" \
    CLOCKTOWER_CUSTOM_CSS_PATH="$REPO_ROOT/fixtures/custom.css" \
    CLOCKTOWER_DOCKER_PROXY_URL="http://127.0.0.1:${MOCK_PORT}" \
    CLOCKTOWER_DOCKER_CACHE_TTL="15s" \
    CLOCKTOWER_TELEMETRY_JSON_PATH="$REPO_ROOT/fixtures/telemetry/host-metrics.json" \
    CLOCKTOWER_WEATHER_URL="http://127.0.0.1:${MOCK_PORT}/v1/forecast" \
    CLOCKTOWER_WEATHER_LAT="40.7128" \
    CLOCKTOWER_WEATHER_LON="-74.0060" \
    CLOCKTOWER_WEATHER_LOCATION_NAME="Home Server" \
    CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR="$TMP_DIR/status/media" \
    CLOCKTOWER_MEDIA_STATS_URL="https://stats.home.example.test" \
    CLOCKTOWER_MEDIA_WRAPPED_URL="https://stats.home.example.test/wrapped" \
    CLOCKTOWER_SECURITY_STATUS_PATH="$sec_path" \
    CLOCKTOWER_BACKUP_STATUS_PATH="$bkp_path" \
    CLOCKTOWER_UPDATES_STATUS_PATH="$upd_path" \
    CLOCKTOWER_UPDATES_TRIGGER_PATH="$TMP_DIR/triggers/updates-refresh.trigger" \
    CLOCKTOWER_UPDATES_TRIGGER_COOLDOWN="60s" \
    CLOCKTOWER_ADMIN_METRICS_URL="https://metrics.home.example.test" \
    CLOCKTOWER_ADMIN_LOGS_URL="https://logs.home.example.test" \
    "$@" \
    "$TMP_DIR/bin/clocktower" >>"$CT_LOG" 2>&1 &
  CT_PID=$!
  wait_for_healthz "clocktower (${auth_mode})" "http://127.0.0.1:${CT_PORT}/healthz" "$CT_PID"
}

echo "[4/5] Exercising forward_auth mode..."
TRIGGER_FILE="$TMP_DIR/triggers/updates-refresh.trigger"
rm -f "$TRIGGER_FILE"

start_clocktower \
  "forward_auth" \
  "$TMP_DIR/status/security-ok.json" \
  "$TMP_DIR/status/backups-ok.json" \
  "$TMP_DIR/status/updates-ok.json"

CT_BASE="http://127.0.0.1:${CT_PORT}"

# Unauthenticated checks
code="$(http_request GET "${CT_BASE}/healthz" "$TMP_DIR/resp/healthz.json")"
assert_eq "forward_auth unauth GET /healthz status" "$code" "200"
assert_jq "forward_auth GET /healthz body" "$TMP_DIR/resp/healthz.json" '.status == "ok"'

code="$(http_request GET "${CT_BASE}/icons/jellyfin.svg" "$TMP_DIR/resp/jellyfin.svg")"
assert_eq "forward_auth unauth GET /icons/jellyfin.svg status" "$code" "200"
[[ -s "$TMP_DIR/resp/jellyfin.svg" ]] || fail "jellyfin.svg body is empty"
pass "forward_auth GET /icons/jellyfin.svg non-empty"

code="$(http_request GET "${CT_BASE}/custom.css" "$TMP_DIR/resp/custom.css")"
assert_eq "forward_auth unauth GET /custom.css status" "$code" "200"
grep -q "Midnight Teal" "$TMP_DIR/resp/custom.css" || fail "custom.css missing 'Midnight Teal'"
grep -q -- "--ct-" "$TMP_DIR/resp/custom.css" || fail "custom.css missing '--ct-'"
pass "forward_auth GET /custom.css contains Midnight Teal & --ct-"

code="$(http_request GET "${CT_BASE}/api/v1/me" "$TMP_DIR/resp/unauth_me.json")"
assert_eq "forward_auth unauth GET /api/v1/me status" "$code" "401"

# Standard user: bob
BOB_HEADERS=(
  -H "Remote-User: bob"
  -H "Remote-Groups: media-users"
  -H "Remote-Name: Bob Member"
  -H "Remote-Email: bob@example.test"
)

code="$(http_request GET "${CT_BASE}/api/v1/me" "$TMP_DIR/resp/bob_me.json" "${BOB_HEADERS[@]}")"
assert_eq "forward_auth bob GET /api/v1/me status" "$code" "200"
assert_jq "forward_auth bob isAdmin == false" "$TMP_DIR/resp/bob_me.json" '.username == "bob" and .isAdmin == false'

code="$(http_request GET "${CT_BASE}/api/v1/services" "$TMP_DIR/resp/bob_services.json" "${BOB_HEADERS[@]}")"
assert_eq "forward_auth bob GET /api/v1/services status" "$code" "200"
assert_jq "forward_auth bob RBAC stripped & container health live" "$TMP_DIR/resp/bob_services.json" '
  ([.groups[].services[]] | length) == 8 and
  ([.groups[].services[].id] | index("restic-browser") == null) and
  ([.groups[].services[].container // ""] | all(startswith("artcraft-") | not)) and
  ([.groups[].services[] | select(.id == "jellyfin")][0].containerStatus == "healthy") and
  ([.groups[].services[] | select(.id == "audiobookshelf")][0].containerStatus == "unhealthy")
'

code="$(http_request GET "${CT_BASE}/api/v1/telemetry" "$TMP_DIR/resp/bob_telemetry.json" "${BOB_HEADERS[@]}")"
assert_eq "forward_auth bob GET /api/v1/telemetry status" "$code" "403"

code="$(http_request GET "${CT_BASE}/api/v1/weather" "$TMP_DIR/resp/bob_weather.json" "${BOB_HEADERS[@]}")"
assert_eq "forward_auth bob GET /api/v1/weather status" "$code" "200"
assert_jq "forward_auth bob weather conditionLabel == Partly cloudy" "$TMP_DIR/resp/bob_weather.json" '.sourceState == "ok" and .conditionLabel == "Partly cloudy"'

code="$(http_request GET "${CT_BASE}/api/v1/media/highlights" "$TMP_DIR/resp/bob_media.json" "${BOB_HEADERS[@]}")"
assert_eq "forward_auth bob GET /api/v1/media/highlights status" "$code" "200"
assert_jq "forward_auth bob media highlights sourceState == missing" "$TMP_DIR/resp/bob_media.json" '.sourceState == "missing" and .username == "bob"'

for admin_ep in security backups updates shortcuts; do
  code="$(http_request GET "${CT_BASE}/api/v1/admin/${admin_ep}" "$TMP_DIR/resp/bob_${admin_ep}.json" "${BOB_HEADERS[@]}")"
  assert_eq "forward_auth bob GET /api/v1/admin/${admin_ep} status" "$code" "403"
done
code="$(http_request POST "${CT_BASE}/api/v1/admin/updates/refresh" "$TMP_DIR/resp/bob_refresh.json" "${BOB_HEADERS[@]}")"
assert_eq "forward_auth bob POST /api/v1/admin/updates/refresh status" "$code" "403"

# Admin user: alice
ALICE_HEADERS=(
  -H "Remote-User: alice"
  -H "Remote-Groups: admins,artcraft"
  -H "Remote-Name: Alice Admin"
  -H "Remote-Email: alice@example.test"
)

code="$(http_request GET "${CT_BASE}/api/v1/me" "$TMP_DIR/resp/alice_me.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/me status" "$code" "200"
assert_jq "forward_auth alice isAdmin == true and canViewTelemetry == true" "$TMP_DIR/resp/alice_me.json" '.username == "alice" and .isAdmin == true and .canViewTelemetry == true'

code="$(http_request GET "${CT_BASE}/api/v1/telemetry" "$TMP_DIR/resp/alice_telemetry.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/telemetry status" "$code" "200"
assert_jq "forward_auth alice telemetry sourceState == ok" "$TMP_DIR/resp/alice_telemetry.json" '.sourceState == "ok"'

code="$(http_request GET "${CT_BASE}/api/v1/services" "$TMP_DIR/resp/alice_services.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/services status" "$code" "200"
assert_jq "forward_auth alice sees all 25 services" "$TMP_DIR/resp/alice_services.json" '([.groups[].services[]] | length) == 25'

code="$(http_request GET "${CT_BASE}/api/v1/media/highlights" "$TMP_DIR/resp/alice_media.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/media/highlights status" "$code" "200"
assert_jq "forward_auth alice media highlights ok & hoursWatched == 42.5" "$TMP_DIR/resp/alice_media.json" '.sourceState == "ok" and .hoursWatched == 42.5'

code="$(http_request GET "${CT_BASE}/api/v1/admin/security" "$TMP_DIR/resp/alice_security.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/admin/security status" "$code" "200"
assert_jq "forward_auth alice security sourceState == ok" "$TMP_DIR/resp/alice_security.json" '.sourceState == "ok"'

code="$(http_request GET "${CT_BASE}/api/v1/admin/backups" "$TMP_DIR/resp/alice_backups.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/admin/backups status" "$code" "200"
assert_jq "forward_auth alice backups sourceState == ok" "$TMP_DIR/resp/alice_backups.json" '.sourceState == "ok"'

code="$(http_request GET "${CT_BASE}/api/v1/admin/updates" "$TMP_DIR/resp/alice_updates.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/admin/updates status" "$code" "200"
assert_jq "forward_auth alice updates sourceState == ok" "$TMP_DIR/resp/alice_updates.json" '.sourceState == "ok"'

code="$(http_request GET "${CT_BASE}/api/v1/admin/shortcuts" "$TMP_DIR/resp/alice_shortcuts.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice GET /api/v1/admin/shortcuts status" "$code" "200"
assert_jq "forward_auth alice shortcuts populated" "$TMP_DIR/resp/alice_shortcuts.json" '(.shortcuts | length) == 2'

code="$(http_request POST "${CT_BASE}/api/v1/admin/updates/refresh" "$TMP_DIR/resp/alice_refresh1.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice 1st POST /api/v1/admin/updates/refresh status" "$code" "202"
assert_jq "forward_auth alice 1st refresh status == accepted" "$TMP_DIR/resp/alice_refresh1.json" '.status == "accepted"'
[[ -s "$TRIGGER_FILE" ]] || fail "trigger file was not created or is empty at $TRIGGER_FILE"
pass "forward_auth trigger file exists and is non-empty on disk"

code="$(http_request POST "${CT_BASE}/api/v1/admin/updates/refresh" "$TMP_DIR/resp/alice_refresh2.json" "${ALICE_HEADERS[@]}")"
assert_eq "forward_auth alice 2nd immediate POST /api/v1/admin/updates/refresh cooldown status" "$code" "429"

stop_process "$CT_PID"
CT_PID=""

# Quick degraded status pass
echo "[4b/5] Exercising degraded status files (backups-stale, security-malformed, updates-pending)..."
start_clocktower \
  "forward_auth" \
  "$TMP_DIR/status/degraded/security-malformed.json" \
  "$TMP_DIR/status/degraded/backups-stale.json" \
  "$TMP_DIR/status/degraded/updates-pending.json"

code="$(http_request GET "${CT_BASE}/api/v1/admin/security" "$TMP_DIR/resp/deg_security.json" "${ALICE_HEADERS[@]}")"
assert_eq "degraded security status" "$code" "200"
assert_jq "degraded security malformed -> sourceState == error" "$TMP_DIR/resp/deg_security.json" '.sourceState == "error" and .threatLevel == "unknown"'

code="$(http_request GET "${CT_BASE}/api/v1/admin/backups" "$TMP_DIR/resp/deg_backups.json" "${ALICE_HEADERS[@]}")"
assert_eq "degraded backups status" "$code" "200"
assert_jq "degraded backups stale -> sourceState == stale" "$TMP_DIR/resp/deg_backups.json" '.sourceState == "stale" and .overallStatus == "stale"'

code="$(http_request GET "${CT_BASE}/api/v1/admin/updates" "$TMP_DIR/resp/deg_updates.json" "${ALICE_HEADERS[@]}")"
assert_eq "degraded updates status" "$code" "200"
assert_jq "degraded updates pendingCount == 3" "$TMP_DIR/resp/deg_updates.json" '.pendingCount == 3 and (.items | length) == 3'

stop_process "$CT_PID"
CT_PID=""

echo "[5/5] Exercising native OIDC mode (PKCE login for bob and alice)..."
start_clocktower \
  "oidc" \
  "$TMP_DIR/status/security-ok.json" \
  "$TMP_DIR/status/backups-ok.json" \
  "$TMP_DIR/status/updates-ok.json" \
  CLOCKTOWER_OIDC_ISSUER_URL="http://127.0.0.1:${MOCK_PORT}" \
  CLOCKTOWER_OIDC_CLIENT_ID="clocktower-oidc" \
  CLOCKTOWER_OIDC_REDIRECT_URL="http://127.0.0.1:${CT_PORT}/auth/callback" \
  CLOCKTOWER_OIDC_SESSION_SECRET="smoke-test-secret-do-not-use-in-prod"

code="$(http_request GET "${CT_BASE}/api/v1/me" "$TMP_DIR/resp/oidc_unauth_me.json")"
assert_eq "oidc unauth GET /api/v1/me status" "$code" "401"

oidc_login() {
  local user="$1"
  local jar="$2"
  local login_hdrs="$TMP_DIR/resp/oidc_login_${user}.hdrs"
  local auth_hdrs="$TMP_DIR/resp/oidc_auth_${user}.hdrs"
  local cb_hdrs="$TMP_DIR/resp/oidc_cb_${user}.hdrs"

  local status
  status="$(curl -sS --max-time 5 -D "$login_hdrs" -c "$jar" -o /dev/null -w '%{http_code}' "${CT_BASE}/auth/login")"
  assert_eq "oidc ${user} GET /auth/login status" "$status" "302"

  local auth_url
  auth_url="$(extract_location "$login_hdrs")"
  [[ "$auth_url" == http://127.0.0.1:${MOCK_PORT}/authorize* ]] || fail "oidc ${user} unexpected authorize Location: $auth_url"
  grep -qE $'\tclocktower_session_tx\t[^[:space:]]+' "$jar" || fail "oidc ${user} missing clocktower_session_tx cookie"

  status="$(curl -sS --max-time 5 -D "$auth_hdrs" -o /dev/null -w '%{http_code}' "${auth_url}&user=${user}")"
  assert_eq "oidc ${user} GET /authorize status" "$status" "302"

  local cb_url
  cb_url="$(extract_location "$auth_hdrs")"
  [[ "$cb_url" == http://127.0.0.1:${CT_PORT}/auth/callback* ]] || fail "oidc ${user} unexpected callback Location: $cb_url"

  status="$(curl -sS --max-time 5 -D "$cb_hdrs" -b "$jar" -c "$jar" -o /dev/null -w '%{http_code}' "$cb_url")"
  assert_eq "oidc ${user} GET /auth/callback status" "$status" "302"
  grep -qE $'\tclocktower_session\t[^[:space:]]+' "$jar" || fail "oidc ${user} missing clocktower_session cookie"
  pass "oidc ${user} PKCE login completed"
}

BOB_JAR="$TMP_DIR/cookies-bob.txt"
ALICE_JAR="$TMP_DIR/cookies-alice.txt"

oidc_login "bob" "$BOB_JAR"
code="$(http_request GET "${CT_BASE}/api/v1/me" "$TMP_DIR/resp/oidc_bob_me.json" -b "$BOB_JAR")"
assert_eq "oidc bob GET /api/v1/me status" "$code" "200"
assert_jq "oidc bob isAdmin == false" "$TMP_DIR/resp/oidc_bob_me.json" '.username == "bob" and .isAdmin == false'

code="$(http_request GET "${CT_BASE}/api/v1/services" "$TMP_DIR/resp/oidc_bob_services.json" -b "$BOB_JAR")"
assert_eq "oidc bob GET /api/v1/services status" "$code" "200"
assert_jq "oidc bob RBAC stripped (8 services, no restic-browser or artcraft-*)" "$TMP_DIR/resp/oidc_bob_services.json" '
  ([.groups[].services[]] | length) == 8 and
  ([.groups[].services[].id] | index("restic-browser") == null) and
  ([.groups[].services[].container // ""] | all(startswith("artcraft-") | not))
'

code="$(http_request GET "${CT_BASE}/api/v1/admin/security" "$TMP_DIR/resp/oidc_bob_security.json" -b "$BOB_JAR")"
assert_eq "oidc bob GET /api/v1/admin/security status" "$code" "403"

oidc_login "alice" "$ALICE_JAR"
code="$(http_request GET "${CT_BASE}/api/v1/me" "$TMP_DIR/resp/oidc_alice_me.json" -b "$ALICE_JAR")"
assert_eq "oidc alice GET /api/v1/me status" "$code" "200"
assert_jq "oidc alice isAdmin == true" "$TMP_DIR/resp/oidc_alice_me.json" '.username == "alice" and .isAdmin == true'

code="$(http_request GET "${CT_BASE}/api/v1/services" "$TMP_DIR/resp/oidc_alice_services.json" -b "$ALICE_JAR")"
assert_eq "oidc alice GET /api/v1/services status" "$code" "200"
assert_jq "oidc alice sees all 25 services" "$TMP_DIR/resp/oidc_alice_services.json" '([.groups[].services[]] | length) == 25'

code="$(http_request GET "${CT_BASE}/api/v1/admin/security" "$TMP_DIR/resp/oidc_alice_security.json" -b "$ALICE_JAR")"
assert_eq "oidc alice GET /api/v1/admin/security status" "$code" "200"
assert_jq "oidc alice security sourceState == ok" "$TMP_DIR/resp/oidc_alice_security.json" '.sourceState == "ok"'

SMOKE_PASSED=1
echo ""
echo "=== Clocktower Phase 3 Smoke Check PASSED ==="
