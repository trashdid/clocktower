#!/usr/bin/env bash
set -euo pipefail
umask 022

# Host-side exporter for Clocktower extended telemetry (ADR-007).
# Atomically writes /status/telemetry-extra.json matching
# backend/internal/telemetry/extra.go:
#   - collectedAt (RFC3339 UTC)
#   - smartDisks[] (device, label, model, health, tempCelsius, powerOnHours, wearPercent)
#   - gpu (label, utilizationPercent, qsvPercent, tempCelsius, powerWatts)
#
# Run this on the Ubuntu host via systemd timer — NEVER inside the Clocktower container.
#
# Optional env vars:
#   OUT_PATH                Default: /srv/clocktower/status/telemetry-extra.json
#   SMART_DEVICES           Space-separated block devices (e.g. "/dev/sda /dev/sdb /dev/nvme0n1")
#   GPU_LABEL               Default: "Intel iGPU"
#   FILE_MODE               Default: 0644
#
# Dependencies: jq (optional: smartctl from smartmontools, intel_gpu_top)

OUT_PATH="${OUT_PATH:-/srv/clocktower/status/telemetry-extra.json}"
SMART_DEVICES="${SMART_DEVICES:-}"
GPU_LABEL="${GPU_LABEL:-Intel iGPU}"
FILE_MODE="${FILE_MODE:-0644}"

out_dir="$(dirname "$OUT_PATH")"
mkdir -p "$out_dir"

collected_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
smart_json="[]"

if command -v smartctl >/dev/null 2>&1 && [[ -n "$SMART_DEVICES" ]]; then
  entries=()
  for dev in $SMART_DEVICES; do
    [[ -b "$dev" ]] || continue
    raw="$(smartctl -j -A -H "$dev" 2>/dev/null || true)"
    [[ -n "$raw" ]] || continue
    entry="$(printf '%s' "$raw" | jq -c --arg dev "$dev" '
      {
        device: $dev,
        label: ($dev | split("/") | last),
        model: (.model_name // null),
        health: (
          if .smart_status.passed == true then "passed"
          elif .smart_status.passed == false then "failed"
          else "unknown"
          end
        ),
        tempCelsius: (.temperature.current // null),
        powerOnHours: (.power_on_time.hours // null),
        wearPercent: (.nvme_smart_health_information_log.percentage_used // null)
      }' 2>/dev/null || true)"
    [[ -n "$entry" ]] && entries+=("$entry")
  done
  if (( ${#entries[@]} > 0 )); then
    smart_json="$(printf '%s\n' "${entries[@]}" | jq -s '.')"
  fi
fi

gpu_json="null"
if command -v intel_gpu_top >/dev/null 2>&1; then
  # Single short sample (~1s). Requires CAP_PERFMON or root on the host only.
  gt_raw="$(timeout 3s intel_gpu_top -J -s 500 -o - 2>/dev/null | jq -s '.[0] // empty' 2>/dev/null || true)"
  if [[ -n "$gt_raw" ]]; then
    gpu_json="$(printf '%s' "$gt_raw" | jq -c --arg label "$GPU_LABEL" '{
      label: $label,
      utilizationPercent: ((.engines."Render/3D".busy // .engines."Render/3D/0".busy) // null),
      qsvPercent: ((.engines."Video".busy // .engines."Video/0".busy) // null),
      tempCelsius: null,
      powerWatts: (.power.Package // .power.GPU // null)
    }' 2>/dev/null || printf 'null')"
  fi
fi

# Fallback: read Intel i915/xe hwmon temperature if available and not yet populated.
if [[ "$gpu_json" != "null" ]]; then
  for hwmon in /sys/class/hwmon/hwmon*; do
    [[ -r "${hwmon}/name" && -r "${hwmon}/temp1_input" ]] || continue
    hname="$(cat "${hwmon}/name" 2>/dev/null || true)"
    if [[ "$hname" == "i915" || "$hname" == "xe" ]]; then
      millic="$(cat "${hwmon}/temp1_input" 2>/dev/null || true)"
      if [[ "$millic" =~ ^[0-9]+$ ]]; then
        gpu_json="$(printf '%s' "$gpu_json" | jq -c --argjson mc "$millic" '.tempCelsius = ($mc / 1000)')"
      fi
      break
    fi
  done
fi

tmp="$(mktemp "${out_dir}/.telemetry-extra.XXXXXX")"
trap 'rm -f "$tmp"' EXIT

jq -n \
  --arg collectedAt "$collected_at" \
  --argjson smartDisks "$smart_json" \
  --argjson gpu "$gpu_json" \
  '{
    collectedAt: $collectedAt,
    smartDisks: $smartDisks,
    gpu: $gpu
  }' >"$tmp"

chmod "$FILE_MODE" "$tmp"
sync "$tmp" 2>/dev/null || true
mv -f "$tmp" "$OUT_PATH"
trap - EXIT
