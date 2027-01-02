#!/usr/bin/env bash
set -euo pipefail
umask 077

# Exports a per-user Firefly III finance snapshot atomically to:
#   ${OUT_DIR}/<clocktower-username>.json
# Pair with `sensitive: true` in services.yaml so values stay blurred by default.
#
# Required env vars:
#   FIREFLY_BASE_URL        e.g. https://firefly.home.example.test
#   FIREFLY_PAT             Firefly III Personal Access Token (never commit real tokens)
#   CLOCKTOWER_USERNAME     Clocktower username (matches ^[a-zA-Z0-9._-]+$)
#
# Optional env vars:
#   OUT_DIR                 Default: /srv/clocktower/status/widgets/finance-snapshot
#   CURRENCY                Default: USD
#   FILE_MODE               Default: 0644 (use 0600 if owned by UID 65532)
#
# Dependencies: curl, jq

: "${FIREFLY_BASE_URL:?Set FIREFLY_BASE_URL (e.g. https://firefly.home.example.test)}"
: "${FIREFLY_PAT:?Set FIREFLY_PAT}"
: "${CLOCKTOWER_USERNAME:?Set CLOCKTOWER_USERNAME}"

OUT_DIR="${OUT_DIR:-/srv/clocktower/status/widgets/finance-snapshot}"
CURRENCY="${CURRENCY:-USD}"
FILE_MODE="${FILE_MODE:-0644}"
BASE_URL="${FIREFLY_BASE_URL%/}"

if [[ ! "$CLOCKTOWER_USERNAME" =~ ^[a-zA-Z0-9._-]+$ ]]; then
  echo "Invalid CLOCKTOWER_USERNAME" >&2
  exit 1
fi

month_start="$(date -u +%Y-%m-01)"
month_end="$(date -u +%Y-%m-%d)"

mkdir -p "$OUT_DIR"

summary_json="$(curl -fsSL --max-time 10 \
  -H "Authorization: Bearer ${FIREFLY_PAT}" \
  -H "Accept: application/vnd.api+json" \
  "${BASE_URL}/api/v1/summary/basic?start=${month_start}&end=${month_end}")"

updated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
target="${OUT_DIR}/${CLOCKTOWER_USERNAME}.json"
tmp="$(mktemp "${OUT_DIR}/.${CLOCKTOWER_USERNAME}.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

jq -n \
  --arg username "$CLOCKTOWER_USERNAME" \
  --arg updatedAt "$updated_at" \
  --arg currency "$CURRENCY" \
  --argjson summary "$summary_json" \
  '
  def pick_num($prefix):
    ([$summary | to_entries[] | select(.key | startswith($prefix)) | .value.monetary_value][0] // "0") | tonumber;
  {
    username: $username,
    updatedAt: $updatedAt,
    sourceState: "ok",
    badge: {
      label: "Net Worth",
      value: (pick_num("net-worth-in-") | tostring),
      numericValue: pick_num("net-worth-in-"),
      format: "currency",
      currency: $currency,
      tone: "neutral"
    },
    metrics: [
      {
        id: "net-worth",
        label: "Net Worth",
        value: (pick_num("net-worth-in-") | tostring),
        numericValue: pick_num("net-worth-in-"),
        format: "currency",
        currency: $currency,
        tone: "neutral"
      },
      {
        id: "balance",
        label: "Liquid Balance",
        value: (pick_num("balance-in-") | tostring),
        numericValue: pick_num("balance-in-"),
        format: "currency",
        currency: $currency,
        tone: "ok"
      },
      {
        id: "spent",
        label: "Spent MTD",
        value: (pick_num("spent-in-") | tostring),
        numericValue: pick_num("spent-in-"),
        format: "currency",
        currency: $currency,
        tone: "warn"
      },
      {
        id: "earned",
        label: "Earned MTD",
        value: (pick_num("earned-in-") | tostring),
        numericValue: pick_num("earned-in-"),
        format: "currency",
        currency: $currency,
        tone: "ok"
      }
    ],
    progress: [],
    items: []
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$target"
trap - EXIT
