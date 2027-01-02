#!/usr/bin/env bash
set -euo pipefail
umask 022

# Exports per-user Jellyfin Continue Watching / Up Next items atomically to:
#   ${OUT_DIR}/<clocktower-username>.json
#
# Required env vars:
#   JELLYFIN_BASE_URL       e.g. https://jellyfin.home.example.test
#   JELLYFIN_API_KEY        Jellyfin API key (never commit real tokens)
#   CLOCKTOWER_USERNAME     Clocktower username (matches ^[a-zA-Z0-9._-]+$)
#   JELLYFIN_USER_ID        Corresponding Jellyfin user UUID
#
# Optional env vars:
#   OUT_DIR                 Default: /srv/clocktower/status/widgets/jellyfin-continue
#   ITEM_LIMIT              Default: 8
#   FILE_MODE               Default: 0644 (use 0600 if owned by UID 65532)
#
# Dependencies: curl, jq

: "${JELLYFIN_BASE_URL:?Set JELLYFIN_BASE_URL (e.g. https://jellyfin.home.example.test)}"
: "${JELLYFIN_API_KEY:?Set JELLYFIN_API_KEY}"
: "${CLOCKTOWER_USERNAME:?Set CLOCKTOWER_USERNAME}"
: "${JELLYFIN_USER_ID:?Set JELLYFIN_USER_ID}"

OUT_DIR="${OUT_DIR:-/srv/clocktower/status/widgets/jellyfin-continue}"
ITEM_LIMIT="${ITEM_LIMIT:-8}"
FILE_MODE="${FILE_MODE:-0644}"
BASE_URL="${JELLYFIN_BASE_URL%/}"

if [[ ! "$CLOCKTOWER_USERNAME" =~ ^[a-zA-Z0-9._-]+$ ]]; then
  echo "Invalid CLOCKTOWER_USERNAME" >&2
  exit 1
fi

mkdir -p "$OUT_DIR"

raw_json="$(curl -fsSL --max-time 10 \
  -H "X-Emby-Token: ${JELLYFIN_API_KEY}" \
  -H "Accept: application/json" \
  "${BASE_URL}/Users/${JELLYFIN_USER_ID}/Items/Resume?Limit=${ITEM_LIMIT}&Fields=SeriesName,ParentIndexNumber,IndexNumber,RunTimeTicks&MediaTypes=Video")"

updated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
target="${OUT_DIR}/${CLOCKTOWER_USERNAME}.json"
tmp="$(mktemp "${OUT_DIR}/.${CLOCKTOWER_USERNAME}.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

jq -n \
  --arg username "$CLOCKTOWER_USERNAME" \
  --arg updatedAt "$updated_at" \
  --arg baseUrl "$BASE_URL" \
  --argjson data "$raw_json" \
  '{
    username: $username,
    updatedAt: $updatedAt,
    sourceState: "ok",
    badge: {
      label: "Up Next",
      value: (($data.Items // []) | length | tostring),
      numericValue: (($data.Items // []) | length),
      format: "number",
      tone: "ok"
    },
    metrics: [],
    progress: [],
    items: [
      ($data.Items // [])[] |
      {
        id: .Id,
        title: (.SeriesName // .Name),
        subtitle: (
          if .ParentIndexNumber != null and .IndexNumber != null then
            "S" + (if .ParentIndexNumber < 10 then "0" else "" end) + (.ParentIndexNumber | tostring) +
            "E" + (if .IndexNumber < 10 then "0" else "" end) + (.IndexNumber | tostring) +
            " · " + .Name
          else
            (.ProductionYear // "" | tostring)
          end
        ),
        meta: (
          if (.RunTimeTicks // 0) > 0 and (.UserData.PlaybackPositionTicks // 0) >= 0 then
            ((((.RunTimeTicks - (.UserData.PlaybackPositionTicks // 0)) / 600000000) | floor | tostring) + "m left")
          else
            ""
          end
        ),
        url: ($baseUrl + "/web/index.html#!/details?id=" + .Id),
        imageUrl: ($baseUrl + "/Items/" + .Id + "/Images/Primary?maxWidth=320&quality=80"),
        progressPercent: (
          if (.UserData.PlayedPercentage // null) != null then
            (.UserData.PlayedPercentage | round)
          else
            0
          end
        ),
        tone: "ok"
      }
    ]
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$target"
trap - EXIT
