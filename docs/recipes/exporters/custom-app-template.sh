#!/usr/bin/env bash
set -euo pipefail
umask 022

# Generic custom-app widget exporter template for Clocktower (type: file).
# Use this as a starting point for bespoke apps such as Rankd.
#
# Output path:
#   Per-user widget: ${OUT_DIR}/<clocktower-username>.json
#   Global widget:   ${OUT_DIR}.json (omit username or leave empty)
#
# Required env vars:
#   APP_BASE_URL            e.g. https://rankd.home.example.test
#   OUT_DIR                 e.g. /srv/clocktower/status/widgets/rankd-summary
#
# Optional env vars:
#   APP_API_TOKEN           Optional bearer token (never commit real tokens)
#   CLOCKTOWER_USERNAME     If set, writes per-user <username>.json
#   FILE_MODE               Default: 0644 (use 0600 if owned by UID 65532)
#
# Dependencies: jq (and curl when fetching from an app API)

: "${APP_BASE_URL:?Set APP_BASE_URL (e.g. https://rankd.home.example.test)}"
: "${OUT_DIR:?Set OUT_DIR (e.g. /srv/clocktower/status/widgets/rankd-summary)}"

CLOCKTOWER_USERNAME="${CLOCKTOWER_USERNAME:-}"
FILE_MODE="${FILE_MODE:-0644}"
BASE_URL="${APP_BASE_URL%/}"

if [[ -n "$CLOCKTOWER_USERNAME" ]]; then
  if [[ ! "$CLOCKTOWER_USERNAME" =~ ^[a-zA-Z0-9._-]+$ ]]; then
    echo "Invalid CLOCKTOWER_USERNAME" >&2
    exit 1
  fi
  mkdir -p "$OUT_DIR"
  target="${OUT_DIR}/${CLOCKTOWER_USERNAME}.json"
  tmp="$(mktemp "${OUT_DIR}/.${CLOCKTOWER_USERNAME}.XXXXXX")"
else
  parent_dir="$(dirname "$OUT_DIR")"
  mkdir -p "$parent_dir"
  target="${OUT_DIR}.json"
  tmp="$(mktemp "${parent_dir}/.$(basename "$OUT_DIR").XXXXXX")"
fi
trap 'rm -f "$tmp"' EXIT

# Replace the placeholder variables below with a real curl + jq query against your app:
# curl_args=(-fsSL --max-time 10 -H "Accept: application/json")
# if [[ -n "${APP_API_TOKEN:-}" ]]; then
#   curl_args+=(-H "Authorization: Bearer ${APP_API_TOKEN}")
# fi
# raw_json="$(curl "${curl_args[@]}" "${BASE_URL}/api/summary")"

updated_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

jq -n \
  --arg username "$CLOCKTOWER_USERNAME" \
  --arg updatedAt "$updated_at" \
  --arg baseUrl "$BASE_URL" \
  '{
    username: (if $username != "" then $username else null end),
    updatedAt: $updatedAt,
    sourceState: "ok",
    badge: {
      label: "Status",
      value: "OK",
      format: "text",
      tone: "ok"
    },
    metrics: [
      {
        id: "metric-one",
        label: "Ranked Items",
        value: "42",
        numericValue: 42,
        format: "number",
        tone: "neutral"
      }
    ],
    progress: [],
    items: [
      {
        id: "item-1",
        title: "Sample Entry",
        subtitle: "Replace with live exporter fields",
        meta: "Updated",
        url: $baseUrl,
        tone: "neutral"
      }
    ]
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$target"
trap - EXIT
