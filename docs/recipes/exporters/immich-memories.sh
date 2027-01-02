#!/usr/bin/env bash
set -euo pipefail
umask 022

# Exports per-user Immich "On This Day" memories atomically to:
#   ${OUT_DIR}/<clocktower-username>.json
#
# Required env vars:
#   IMMICH_BASE_URL         e.g. https://immich.home.example.test
#   IMMICH_USER_API_KEY     Per-user Immich API key with memory.read permission
#   CLOCKTOWER_USERNAME     Clocktower username (matches ^[a-zA-Z0-9._-]+$)
#
# Optional env vars:
#   OUT_DIR                 Default: /srv/clocktower/status/widgets/immich-memories
#   ITEM_LIMIT              Default: 6
#   FILE_MODE               Default: 0644 (use 0600 if owned by UID 65532)
#
# Dependencies: curl, jq

: "${IMMICH_BASE_URL:?Set IMMICH_BASE_URL (e.g. https://immich.home.example.test)}"
: "${IMMICH_USER_API_KEY:?Set IMMICH_USER_API_KEY}"
: "${CLOCKTOWER_USERNAME:?Set CLOCKTOWER_USERNAME}"

OUT_DIR="${OUT_DIR:-/srv/clocktower/status/widgets/immich-memories}"
ITEM_LIMIT="${ITEM_LIMIT:-6}"
FILE_MODE="${FILE_MODE:-0644}"
BASE_URL="${IMMICH_BASE_URL%/}"

if [[ ! "$CLOCKTOWER_USERNAME" =~ ^[a-zA-Z0-9._-]+$ ]]; then
  echo "Invalid CLOCKTOWER_USERNAME" >&2
  exit 1
fi

today="$(date -u +%Y-%m-%dT00:00:00.000Z)"
mkdir -p "$OUT_DIR"

memories_json="$(curl -fsSL --max-time 10 \
  -H "x-api-key: ${IMMICH_USER_API_KEY}" \
  -H "Accept: application/json" \
  "${BASE_URL}/api/memories?for=${today}")"

updated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
target="${OUT_DIR}/${CLOCKTOWER_USERNAME}.json"
tmp="$(mktemp "${OUT_DIR}/.${CLOCKTOWER_USERNAME}.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

jq -n \
  --arg username "$CLOCKTOWER_USERNAME" \
  --arg updatedAt "$updated_at" \
  --arg baseUrl "$BASE_URL" \
  --argjson limit "$ITEM_LIMIT" \
  --argjson memories "$memories_json" \
  '
  [
    ($memories // [])[] |
    .data.year as $year |
    (.assets // [])[0] // empty |
    {
      id: .id,
      title: ("On This Day · " + ($year | tostring)),
      subtitle: (.originalFileName // ""),
      meta: ($year | tostring),
      url: ($baseUrl + "/photos/" + .id),
      imageUrl: ($baseUrl + "/api/assets/" + .id + "/thumbnail?size=thumbnail"),
      tone: "neutral"
    }
  ] | .[:$limit] as $items |
  {
    username: $username,
    updatedAt: $updatedAt,
    sourceState: "ok",
    badge: {
      label: "Memories",
      value: ($items | length | tostring),
      numericValue: ($items | length),
      format: "number",
      tone: "neutral"
    },
    metrics: [],
    progress: [],
    items: $items
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$target"
trap - EXIT
