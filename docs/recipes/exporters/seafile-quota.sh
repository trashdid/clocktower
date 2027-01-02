#!/usr/bin/env bash
set -euo pipefail
umask 022

# Exports per-user Seafile storage quota atomically to:
#   ${OUT_DIR}/<clocktower-username>.json
#
# Required env vars:
#   SEAFILE_BASE_URL        e.g. https://seafile.home.example.test
#   SEAFILE_API_TOKEN       Per-user Seafile API token (never commit real tokens)
#   CLOCKTOWER_USERNAME     Clocktower username (matches ^[a-zA-Z0-9._-]+$)
#
# Optional env vars:
#   OUT_DIR                 Default: /srv/clocktower/status/widgets/seafile-quota
#   FILE_MODE               Default: 0644 (use 0600 if owned by UID 65532)
#
# Dependencies: curl, jq

: "${SEAFILE_BASE_URL:?Set SEAFILE_BASE_URL (e.g. https://seafile.home.example.test)}"
: "${SEAFILE_API_TOKEN:?Set SEAFILE_API_TOKEN}"
: "${CLOCKTOWER_USERNAME:?Set CLOCKTOWER_USERNAME}"

OUT_DIR="${OUT_DIR:-/srv/clocktower/status/widgets/seafile-quota}"
FILE_MODE="${FILE_MODE:-0644}"
BASE_URL="${SEAFILE_BASE_URL%/}"

if [[ ! "$CLOCKTOWER_USERNAME" =~ ^[a-zA-Z0-9._-]+$ ]]; then
  echo "Invalid CLOCKTOWER_USERNAME" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"

account_json="$(curl -fsSL --max-time 10 \
  -H "Authorization: Token ${SEAFILE_API_TOKEN}" \
  -H "Accept: application/json" \
  "${BASE_URL}/api2/account/info/")"

updated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
target="${OUT_DIR}/${CLOCKTOWER_USERNAME}.json"
tmp="$(mktemp "${OUT_DIR}/.${CLOCKTOWER_USERNAME}.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

jq -n \
  --arg username "$CLOCKTOWER_USERNAME" \
  --arg updatedAt "$updated_at" \
  --argjson acct "$account_json" \
  '
  ($acct.usage // 0) as $used |
  ($acct.total // 0) as $total |
  (if $total > 0 then (($used / $total) * 100) else 0 end) as $pct |
  (if $pct >= 90 then "error" elif $pct >= 75 then "warn" else "ok" end) as $tone |
  {
    username: $username,
    updatedAt: $updatedAt,
    sourceState: "ok",
    badge: {
      label: "Quota",
      value: (($pct | round | tostring) + "%"),
      numericValue: $pct,
      format: "percent",
      tone: $tone
    },
    metrics: [],
    progress: [
      {
        id: "seafile-space",
        label: "Cloud Storage",
        used: $used,
        total: $total,
        percent: $pct,
        format: "bytes",
        tone: $tone
      }
    ],
    items: []
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$target"
trap - EXIT
