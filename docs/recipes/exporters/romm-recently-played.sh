#!/usr/bin/env bash
set -euo pipefail
umask 022

# Exports per-user RomM recently played games atomically to:
#   ${OUT_DIR}/<clocktower-username>.json
#
# Required env vars:
#   ROMM_BASE_URL           e.g. https://romm.home.example.test
#   ROMM_API_TOKEN          Per-user RomM bearer token (never commit real tokens)
#   CLOCKTOWER_USERNAME     Clocktower username (matches ^[a-zA-Z0-9._-]+$)
#
# Optional env vars:
#   OUT_DIR                 Default: /srv/clocktower/status/widgets/romm-recent
#   ITEM_LIMIT              Default: 6
#   FILE_MODE               Default: 0644 (use 0600 if owned by UID 65532)
#
# Dependencies: curl, jq

: "${ROMM_BASE_URL:?Set ROMM_BASE_URL (e.g. https://romm.home.example.test)}"
: "${ROMM_API_TOKEN:?Set ROMM_API_TOKEN}"
: "${CLOCKTOWER_USERNAME:?Set CLOCKTOWER_USERNAME}"

OUT_DIR="${OUT_DIR:-/srv/clocktower/status/widgets/romm-recent}"
ITEM_LIMIT="${ITEM_LIMIT:-6}"
FILE_MODE="${FILE_MODE:-0644}"
BASE_URL="${ROMM_BASE_URL%/}"

if [[ ! "$CLOCKTOWER_USERNAME" =~ ^[a-zA-Z0-9._-]+$ ]]; then
  echo "Invalid CLOCKTOWER_USERNAME" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"

roms_json="$(curl -fsSL --max-time 10 \
  -H "Authorization: Bearer ${ROMM_API_TOKEN}" \
  -H "Accept: application/json" \
  "${BASE_URL}/api/roms?order_by=last_played&order_dir=desc&limit=${ITEM_LIMIT}")"

updated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
target="${OUT_DIR}/${CLOCKTOWER_USERNAME}.json"
tmp="$(mktemp "${OUT_DIR}/.${CLOCKTOWER_USERNAME}.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

jq -n \
  --arg username "$CLOCKTOWER_USERNAME" \
  --arg updatedAt "$updated_at" \
  --arg baseUrl "$BASE_URL" \
  --argjson roms "$roms_json" \
  '
  (if ($roms | type) == "array" then $roms else ($roms.items // []) end) as $list |
  {
    username: $username,
    updatedAt: $updatedAt,
    sourceState: "ok",
    badge: {
      label: "Recent",
      value: ($list | length | tostring),
      numericValue: ($list | length),
      format: "number",
      tone: "neutral"
    },
    metrics: [],
    progress: [],
    items: [
      $list[] |
      {
        id: (.id | tostring),
        title: .name,
        subtitle: (.platform_name // .platform_slug // ""),
        meta: (.fs_size_bytes // 0 | tostring),
        url: ($baseUrl + "/rom/" + (.id | tostring)),
        imageUrl: (
          if (.url_cover // "") != "" then
            (if (.url_cover | startswith("http")) then .url_cover else ($baseUrl + .url_cover) end)
          else
            null
          end
        ),
        tone: "neutral"
      }
    ]
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$target"
trap - EXIT
