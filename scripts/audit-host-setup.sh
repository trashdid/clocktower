#!/usr/bin/env bash
# Read-only Clocktower Ubuntu host setup & schema audit script.
# Usage: bash scripts/audit-host-setup.sh [container_name]
# Safe to share output: secrets, tokens, IPs, and emails are redacted.

set -uo pipefail

CONTAINER="${1:-clocktower}"
PASS=0
WARN=0
FAIL=0

pass() { PASS=$((PASS + 1)); printf '  [PASS] %s\n' "$1"; }
warn() { WARN=$((WARN + 1)); printf '  [WARN] %s\n' "$1"; }
fail() { FAIL=$((FAIL + 1)); printf '  [FAIL] %s\n' "$1"; }
info() { printf '  [INFO] %s\n' "$1"; }
section() {
  printf '\n====================================================================\n%s\n====================================================================\n' "$1"
}

if ! command -v docker >/dev/null 2>&1; then
  echo "[FAIL] docker CLI not found on host."
  exit 1
fi
if ! command -v jq >/dev/null 2>&1; then
  echo "[FAIL] jq not found on host (install jq to run full audit)."
  exit 1
fi

INSPECT="$(docker inspect "$CONTAINER" 2>/dev/null || true)"
if [ -z "$INSPECT" ] || [ "$INSPECT" = "[]" ]; then
  echo "[FAIL] Container '$CONTAINER' not found. Pass container name as arg 1."
  exit 1
fi

section "1. CONTAINER RUNTIME, HARDENING & NETWORKING ($CONTAINER)"

STATUS="$(jq -r '.[0].State.Status' <<<"$INSPECT")"
HEALTH="$(jq -r '.[0].State.Health.Status // "none"' <<<"$INSPECT")"
IMAGE="$(jq -r '.[0].Config.Image' <<<"$INSPECT")"
IMAGE_ID="$(jq -r '.[0].Image' <<<"$INSPECT" | cut -c1-19)"
RO_ROOT="$(jq -r '.[0].HostConfig.ReadonlyRootfs' <<<"$INSPECT")"
CAP_DROP="$(jq -r '(.[0].HostConfig.CapDrop // []) | join(",")' <<<"$INSPECT")"
SEC_OPT="$(jq -r '(.[0].HostConfig.SecurityOpt // []) | join(",")' <<<"$INSPECT")"
NET_MODE="$(jq -r '.[0].HostConfig.NetworkMode' <<<"$INSPECT")"
NETWORKS="$(jq -r '.[0].NetworkSettings.Networks | keys | join(", ")' <<<"$INSPECT")"
PUB_PORTS="$(jq -r '[.[0].NetworkSettings.Ports // {} | to_entries[] | select(.value != null and (.value | length) > 0) | .key] | join(",")' <<<"$INSPECT")"
UID_LINE="$(docker top "$CONTAINER" -o uid,gid,comm 2>/dev/null | tail -n +2 | head -n 1 || true)"

info "Image: $IMAGE ($IMAGE_ID)"
info "Process (uid gid comm): ${UID_LINE:-unavailable}"
[ "$STATUS" = "running" ] && pass "Container status: running" || fail "Container status: $STATUS"
[ "$HEALTH" = "healthy" ] && pass "Docker healthcheck: healthy" || warn "Docker healthcheck: $HEALTH"
[ "$RO_ROOT" = "true" ] && pass "Read-only root filesystem: true" || warn "Read-only root filesystem: $RO_ROOT (contract expects true)"
[[ "$CAP_DROP" == *"ALL"* ]] && pass "cap_drop includes ALL ($CAP_DROP)" || warn "cap_drop: '${CAP_DROP:-none}' (contract expects ALL)"
[[ "$SEC_OPT" == *"no-new-privileges"* ]] && pass "security_opt includes no-new-privileges" || warn "security_opt: '${SEC_OPT:-none}' (contract expects no-new-privileges:true)"
[ -z "$PUB_PORTS" ] && pass "Zero host ports published (Invariant #6)" || fail "Published host ports detected: $PUB_PORTS (violates Invariant #6)"
[ "$NET_MODE" != "host" ] && pass "Not using network_mode: host ($NET_MODE)" || fail "network_mode is host (prohibited)"
info "Attached networks: $NETWORKS"
[[ "$NETWORKS" == *"proxy-tier"* ]] && pass "Attached to proxy-tier" || warn "Not attached to proxy-tier (found: $NETWORKS)"
[[ "$NETWORKS" == *"docker-proxynet"* ]] && pass "Attached to docker-proxynet" || warn "Not attached to docker-proxynet (found: $NETWORKS)"

if jq -e '.[0].Mounts[] | select(.Source == "/var/run/docker.sock" or .Destination == "/var/run/docker.sock")' <<<"$INSPECT" >/dev/null 2>&1; then
  fail "Direct /var/run/docker.sock mount detected (violates Invariant #3)"
else
  pass "No /var/run/docker.sock mount (Invariant #3)"
fi

if docker exec "$CONTAINER" /usr/local/bin/clocktower --healthcheck >/dev/null 2>&1; then
  pass "In-container --healthcheck exited 0"
else
  fail "In-container --healthcheck failed"
fi

section "2. ENVIRONMENT CONFIGURATION (SECRETS REDACTED)"

declare -A ENV_MAP=()
while IFS= read -r line; do
  key="${line%%=*}"
  val="${line#*=}"
  ENV_MAP["$key"]="$val"
  if [[ "$key" == CLOCKTOWER_* ]]; then
    if [[ "$key" =~ (SECRET|TOKEN|PASSWORD|PASS|KEY) ]]; then
      if [ -n "$val" ]; then
        info "$key=<REDACTED len=${#val}>"
      else
        info "$key=<UNSET>"
      fi
    else
      info "$key=$val"
    fi
  fi
done < <(jq -r '.[0].Config.Env[]' <<<"$INSPECT" | sort)

AUTH_MODE="${ENV_MAP[CLOCKTOWER_AUTH_MODE]:-forward_auth}"
SIGNOUT_URL="${ENV_MAP[CLOCKTOWER_AUTH_SIGNOUT_URL]:-}"
CUSTOM_CSS_PATH="${ENV_MAP[CLOCKTOWER_CUSTOM_CSS_PATH]:-}"
OIDC_ISSUER="${ENV_MAP[CLOCKTOWER_OIDC_ISSUER_URL]:-}"
OIDC_AVATAR_CLAIM="${ENV_MAP[CLOCKTOWER_OIDC_CLAIM_AVATAR]:-picture}"
OIDC_POST_LOGOUT="${ENV_MAP[CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL]:-}"
OIDC_SESSION_SECRET="${ENV_MAP[CLOCKTOWER_OIDC_SESSION_SECRET]:-}"

if [ "$AUTH_MODE" = "oidc" ]; then
  if [ -n "$SIGNOUT_URL" ] && [[ "$SIGNOUT_URL" != "/auth/logout" ]]; then
    warn "CLOCKTOWER_AUTH_SIGNOUT_URL='$SIGNOUT_URL' overrides native OIDC '/auth/logout'"
  else
    pass "Sign-out URL uses native OIDC '/auth/logout'"
  fi
  [ -n "$OIDC_SESSION_SECRET" ] && pass "CLOCKTOWER_OIDC_SESSION_SECRET is set (sessions persist across restarts)" || warn "CLOCKTOWER_OIDC_SESSION_SECRET is unset (ephemeral sessions)"
  [ -n "$OIDC_POST_LOGOUT" ] && info "CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL=$OIDC_POST_LOGOUT" || info "CLOCKTOWER_OIDC_POST_LOGOUT_REDIRECT_URL is unset (logout returns to '/')"
else
  if [[ "$SIGNOUT_URL" == http* ]]; then
    info "CLOCKTOWER_AUTH_SIGNOUT_URL='$SIGNOUT_URL' (consider a relative path such as /outpost.goauthentik.io/sign_out to avoid legacy-host coupling)"
  fi
fi

if [ -z "$CUSTOM_CSS_PATH" ]; then
  info "CLOCKTOWER_CUSTOM_CSS_PATH is unset (/custom.css serves 200 OK empty fallback)"
else
  info "CLOCKTOWER_CUSTOM_CSS_PATH=$CUSTOM_CSS_PATH"
fi

section "3. VOLUME MOUNTS & HOST PERMISSIONS (UID/GID 65532)"

declare -A MOUNT_SRC=()
declare -A MOUNT_RW=()
MOUNT_DESTS=()
while IFS=$'\t' read -r dest src rw mtype; do
  MOUNT_SRC["$dest"]="$src"
  MOUNT_RW["$dest"]="$rw"
  MOUNT_DESTS+=("$dest")
  mode_str="ro"
  [ "$rw" = "true" ] && mode_str="rw"
  info "Mount ($mtype, $mode_str): $src -> $dest"
done < <(jq -r '.[0].Mounts[] | [.Destination, .Source, (.RW|tostring), .Type] | @tsv' <<<"$INSPECT" | sort)

# Resolve a container path against exact or longest parent bind mount.
# Sets RESOLVED_HOST_PATH, RESOLVED_MOUNT_DEST, RESOLVED_MOUNT_RW.
resolve_container_path() {
  local target="$1"
  local best_dest=""
  RESOLVED_HOST_PATH=""
  RESOLVED_MOUNT_DEST=""
  RESOLVED_MOUNT_RW=""

  for dest in "${MOUNT_DESTS[@]}"; do
    if [ "$target" = "$dest" ] || [[ "$target" == "${dest%/}/"* ]]; then
      if [ "${#dest}" -gt "${#best_dest}" ]; then
        best_dest="$dest"
      fi
    fi
  done

  if [ -z "$best_dest" ]; then
    return 1
  fi

  local base_src="${MOUNT_SRC[$best_dest]}"
  RESOLVED_MOUNT_DEST="$best_dest"
  RESOLVED_MOUNT_RW="${MOUNT_RW[$best_dest]}"
  if [ "$target" = "$best_dest" ]; then
    RESOLVED_HOST_PATH="$base_src"
  else
    local rel="${target#"${best_dest%/}/"}"
    RESOLVED_HOST_PATH="${base_src%/}/${rel}"
  fi
  return 0
}

check_ro_mount() {
  local dest="$1" label="$2" required="$3"
  if ! resolve_container_path "$dest"; then
    [ "$required" = "yes" ] && fail "Missing mount covering $label ($dest)" || info "Optional mount not present: $label ($dest)"
    return
  fi
  local src="$RESOLVED_HOST_PATH"
  local rw="$RESOLVED_MOUNT_RW"
  if [ "$RESOLVED_MOUNT_DEST" = "$dest" ]; then
    [ "$rw" = "false" ] && pass "$label ($dest) is mounted :ro" || warn "$label ($dest) is mounted :rw (expected :ro)"
  else
    [ "$rw" = "false" ] && pass "$label ($dest) resolved via parent :ro mount ($RESOLVED_MOUNT_DEST)" || warn "$label ($dest) resolved via parent :rw mount ($RESOLVED_MOUNT_DEST; expected :ro)"
  fi
  if [ ! -e "$src" ]; then
    fail "$label host path does not exist: $src"
  else
    local perms uid mode_oct other_r
    perms="$(stat -c '%u:%g %a %sB' "$src" 2>/dev/null || echo 'stat-error')"
    info "  Host path '$src' -> $perms"
    uid="$(stat -c '%u' "$src" 2>/dev/null || echo -1)"
    mode_oct="$(stat -c '%a' "$src" 2>/dev/null || echo 000)"
    other_r=$(( 8#${mode_oct: -1} & 4 ))
    if [ "$uid" = "65532" ] || [ "$other_r" -ne 0 ]; then
      pass "  $label appears readable by container UID 65532"
    else
      warn "  $label ($perms) may NOT be readable by UID 65532 (check group/other read bits)"
    fi
  fi
}

MEDIA_CONT_DIR="${ENV_MAP[CLOCKTOWER_MEDIA_HIGHLIGHTS_DIR]:-/status/media}"
SEC_CONT_PATH="${ENV_MAP[CLOCKTOWER_SECURITY_STATUS_PATH]:-/status/security.json}"
BKP_CONT_PATH="${ENV_MAP[CLOCKTOWER_BACKUP_STATUS_PATH]:-/status/backups.json}"
UPD_CONT_PATH="${ENV_MAP[CLOCKTOWER_UPDATES_STATUS_PATH]:-/status/updates.json}"

check_ro_mount "${ENV_MAP[CLOCKTOWER_SERVICES_CONFIG_PATH]:-/config/services.yaml}" "services.yaml" "yes"
check_ro_mount "${ENV_MAP[CLOCKTOWER_ICONS_DIR]:-/config/icons}" "icons dir" "yes"
[ -n "$CUSTOM_CSS_PATH" ] && check_ro_mount "$CUSTOM_CSS_PATH" "custom.css" "no"
check_ro_mount "$MEDIA_CONT_DIR" "media highlights dir" "yes"
check_ro_mount "$SEC_CONT_PATH" "security status JSON" "yes"
check_ro_mount "$BKP_CONT_PATH" "backup status JSON" "yes"
check_ro_mount "$UPD_CONT_PATH" "updates status JSON" "yes"
check_ro_mount "/mnt/storage" "storage capacity probe" "no"
check_ro_mount "/sys/class/thermal" "thermal sysfs" "no"
check_ro_mount "/host/net-stats" "host NIC stats" "no"

# Verify /mnt/storage probe does NOT expose user data (Invariant #4)
if resolve_container_path "/mnt/storage"; then
  entry_count="$(find "$RESOLVED_HOST_PATH" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l || echo 0)"
  if [ "$entry_count" -eq 0 ]; then
    pass "/mnt/storage probe dir is empty (Invariant #4 upheld)"
  else
    fail "/mnt/storage probe dir '$RESOLVED_HOST_PATH' contains $entry_count entries (Invariant #4 requires empty probe dir like /mnt/storage/.stats)"
  fi
fi

# Verify /triggers writable by UID 65532
TRIG_DIR="$(dirname "${ENV_MAP[CLOCKTOWER_UPDATES_TRIGGER_PATH]:-/triggers/updates-refresh.trigger}")"
if ! resolve_container_path "$TRIG_DIR"; then
  warn "Trigger directory '$TRIG_DIR' is not mounted (on-demand updates refresh will fail)"
else
  TRIG_SRC="$RESOLVED_HOST_PATH"
  [ "$RESOLVED_MOUNT_RW" = "true" ] && pass "Trigger dir '$TRIG_DIR' mounted :rw" || fail "Trigger dir '$TRIG_DIR' is :ro (needs :rw)"
  if [ -d "$TRIG_SRC" ]; then
    t_uid="$(stat -c '%u' "$TRIG_SRC")"
    t_gid="$(stat -c '%g' "$TRIG_SRC")"
    t_mode="$(stat -c '%a' "$TRIG_SRC")"
    other_w=$(( 8#${t_mode: -1} & 2 ))
    info "  Host trigger dir '$TRIG_SRC' -> ${t_uid}:${t_gid} mode=${t_mode}"
    if [ "$t_uid" = "65532" ] || [ "$other_w" -ne 0 ]; then
      if [ "$other_w" -ne 0 ] && [ "$t_mode" = "777" ]; then
        warn "  Trigger dir is world-writable (777); consider tightening to chown 65532:1000 && chmod 770"
      else
        pass "  Trigger dir writable by UID 65532"
      fi
    else
      fail "  Trigger dir '${t_uid}:${t_gid} mode=${t_mode}' is NOT writable by UID 65532 (nonroot)"
    fi
  else
    fail "Host trigger dir does not exist: $TRIG_SRC"
  fi
fi

section "4. HOST STATUS JSON SCHEMA & FRESHNESS AUDIT (SANITIZED)"

# Masks IPv4, emails, and standalone IPv6 (without corrupting HH:MM:SS timestamps),
# and caps arrays at 2 entries for safe sharing.
inspect_json_file() {
  local label="$1" cont_path="$2" expected_keys="$3"
  local host_path=""
  if resolve_container_path "$cont_path"; then
    host_path="$RESOLVED_HOST_PATH"
  fi
  printf '\n--- %s (%s) ---\n' "$label" "${host_path:-unmounted}"
  if [ -z "$host_path" ] || [ ! -f "$host_path" ]; then
    fail "$label file not found on host at '${host_path:-<unmounted>}'"
    return
  fi
  local sz mtime_epoch now_epoch age_min
  sz="$(stat -c '%s' "$host_path")"
  mtime_epoch="$(stat -c '%Y' "$host_path")"
  now_epoch="$(date +%s)"
  age_min=$(( (now_epoch - mtime_epoch) / 60 ))
  info "Size: ${sz} bytes | Last modified: $(date -u -d "@$mtime_epoch" '+%Y-%m-%dT%H:%M:%SZ' 2>/dev/null || echo "$mtime_epoch") (${age_min}m ago)"

  if ! jq empty "$host_path" 2>/dev/null; then
    fail "$label is NOT valid JSON"
    return
  fi
  pass "$label is valid JSON"

  local actual_keys
  actual_keys="$(jq -r 'if type == "object" then (keys | join(", ")) else ("<" + type + ">") end' "$host_path")"
  info "Top-level keys: $actual_keys"
  info "Clocktower v1 contract keys expected: $expected_keys"

  local overlap=0
  for k in $expected_keys; do
    if jq -e --arg k "$k" 'type == "object" and has($k)' "$host_path" >/dev/null 2>&1; then
      overlap=$((overlap + 1))
    fi
  done
  if [ "$overlap" -eq 0 ]; then
    fail "ZERO overlap with Clocktower v1 contract keys -> adapter will report sourceState='error' (convert exporter output to Clocktower schema)"
  else
    info "Matched $overlap Clocktower v1 top-level key(s)"
  fi

  info "Sanitized sample (arrays capped at 2 items; IPs/emails masked; timestamps preserved):"
  jq '
    def is_timestamp:
      test("^[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}:[0-9]{2}");
    def sanitize:
      if type == "array" then (.[0:2] | map(sanitize))
      elif type == "object" then with_entries(.value |= sanitize)
      elif type == "string" then
        if is_timestamp then .
        else
          gsub("([0-9]{1,3}\\.){3}[0-9]{1,3}"; "<IPv4>")
          | gsub("(?<![0-9A-Za-z:])([0-9a-fA-F]{1,4}:){2,7}[0-9a-fA-F]{1,4}(?![0-9A-Za-z:])|::1"; "<IPv6>")
          | gsub("[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\\.[A-Za-z]{2,}"; "<EMAIL>")
          | if length > 140 then .[0:140] + "...<truncated>" else . end
        end
      else .
      end;
    sanitize
  ' "$host_path"
}

inspect_json_file "security status" "$SEC_CONT_PATH" "generatedAt status fail2ban crowdsec geoip2"
inspect_json_file "backup status"   "$BKP_CONT_PATH" "generatedAt status lastNightlyRun repositories weeklyVerifyDrill"
inspect_json_file "updates status"  "$UPD_CONT_PATH" "generatedAt status pendingCount outdatedServices"

if resolve_container_path "$MEDIA_CONT_DIR" && [ -d "$RESOLVED_HOST_PATH" ]; then
  MEDIA_HOST_DIR="$RESOLVED_HOST_PATH"
  info "Media dir '$MEDIA_HOST_DIR' JSON files: $(find "$MEDIA_HOST_DIR" -maxdepth 1 -name '*.json' -printf '%f ' 2>/dev/null || echo 'none')"
  FIRST_MEDIA="$(find "$MEDIA_HOST_DIR" -maxdepth 1 -name '*.json' 2>/dev/null | sort | head -n 1 || true)"
  if [ -n "$FIRST_MEDIA" ]; then
    MEDIA_CONT_FILE="${MEDIA_CONT_DIR%/}/$(basename "$FIRST_MEDIA")"
    inspect_json_file "media/$(basename "$FIRST_MEDIA")" "$MEDIA_CONT_FILE" "username lastUpdated hoursWatched totalPlays moviesCompleted episodesCompleted topTitle lastWatchedTitle"
  else
    warn "No *.json files found in media highlights dir '$MEDIA_HOST_DIR'"
  fi
else
  fail "Media highlights host dir not found for container path '$MEDIA_CONT_DIR'"
fi

section "5. OIDC DISCOVERY & AVATAR CLAIM CHECK (READ-ONLY)"

if [ "$AUTH_MODE" = "oidc" ] && [ -n "$OIDC_ISSUER" ]; then
  if command -v curl >/dev/null 2>&1; then
    DISC_URL="${OIDC_ISSUER%/}/.well-known/openid-configuration"
    DISC_JSON="$(curl -fsSL --max-time 5 "$DISC_URL" 2>/dev/null || true)"
    if [ -n "$DISC_JSON" ] && jq empty <<<"$DISC_JSON" 2>/dev/null; then
      pass "OIDC discovery reachable: $DISC_URL"
      END_SESS="$(jq -r '.end_session_endpoint // "<missing>"' <<<"$DISC_JSON")"
      USERINFO="$(jq -r '.userinfo_endpoint // "<missing>"' <<<"$DISC_JSON")"
      CLAIMS_SUP="$(jq -r '(.claims_supported // []) | join(", ")' <<<"$DISC_JSON")"
      info "end_session_endpoint: $END_SESS"
      info "userinfo_endpoint: $USERINFO"
      info "claims_supported: $CLAIMS_SUP"
      if jq -e --arg c "$OIDC_AVATAR_CLAIM" '(.claims_supported // []) | index($c) != null' <<<"$DISC_JSON" >/dev/null 2>&1; then
        info "Configured avatar claim '$OIDC_AVATAR_CLAIM' is listed in claims_supported"
      else
        warn "Configured avatar claim '$OIDC_AVATAR_CLAIM' is NOT in discovery claims_supported"
      fi
    else
      warn "Could not fetch/parse OIDC discovery from host at $DISC_URL"
    fi
  else
    info "curl not installed; skipping OIDC discovery check"
  fi
else
  AUTH_HDR_USER="${ENV_MAP[CLOCKTOWER_AUTH_HEADER_USER]:-Remote-User}"
  AUTH_HDR_AVATAR="${ENV_MAP[CLOCKTOWER_AUTH_HEADER_AVATAR]:-Remote-Avatar}"
  info "Forward Auth user header: $AUTH_HDR_USER"
  info "Forward Auth avatar header: $AUTH_HDR_AVATAR"
  if [[ "$AUTH_HDR_USER" != "Remote-User" && "$AUTH_HDR_AVATAR" == "Remote-Avatar" ]]; then
    warn "CLOCKTOWER_AUTH_HEADER_USER is customized ('$AUTH_HDR_USER') while CLOCKTOWER_AUTH_HEADER_AVATAR is still default 'Remote-Avatar' (avatar will fall back to initials unless your proxy injects Remote-Avatar or you configure CLOCKTOWER_AUTH_HEADER_AVATAR)"
  fi
  info "Skipping OIDC check (auth_mode=$AUTH_MODE)"
fi

section "6. RECENT CONTAINER LOGS (LAST 25 WARN/ERROR LINES)"

docker logs --tail 200 "$CONTAINER" 2>&1 | grep -iE 'warn|error|fail|panic' | tail -n 25 || info "No warn/error lines in last 200 log lines."

section "AUDIT SUMMARY"
printf '  PASS: %d | WARN: %d | FAIL: %d\n' "$PASS" "$WARN" "$FAIL"
if [ "$FAIL" -gt 0 ]; then
  echo "  Action: Review FAIL items above."
  exit 1
else
  echo "  Host setup checks passed with 0 failures."
fi
