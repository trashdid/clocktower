# fixtures/ — Offsite Development & Test Data Contract

> **Role:** Factory shelf for sanitized local development and automated test fixtures. Because Clocktower is built offsite without direct access to the Ubuntu home server, OIDC/Forward Auth IdP, `docker-proxy`, or host cron jobs, every external dependency must be exercisable using fixtures stored here.

## Rules

1. **Sanitize everything:** Never commit real API tokens, private IPs, real usernames/emails, or sensitive host logs. Replace personal or sensitive values with realistic placeholders (`*.example.test`, RFC 5737 test IP ranges `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`).
2. **Stay aligned with contracts:** Every fixture file added here corresponds to a documented contract in `context/integrations/` or `context/design-system.md`.
3. **Include edge cases:** Alongside happy-path samples, include fixtures for degraded states (stale backup timestamp, missing per-user media file, unhealthy/exited containers, active bans, pending updates, malformed JSON) so UI and adapter fallbacks can be verified locally.
4. **No runtime hardcoding:** Application code must read fixture paths via environment variables or test configuration—never hardcode `fixtures/` paths as production defaults.
5. **Provisional `status/` Adapter Samples (Invariant #12):** All host-exported JSON fixtures under `fixtures/status/**` represent **provisional sample shapes** exercising pluggable `TBD` Go adapters (`MediaHighlightsAdapter`, `SecurityAdapter`, `BackupAdapter`, `UpdatesAdapter`) until real Ubuntu server export samples are supplied. Each valid sample includes an explicit `_note` reminder.

## Fixture Index

| Fixture Path | Mirrors Contract | Purpose / Scenario |
| :--- | :--- | :--- |
| `fixtures/services.yaml` | `context/integrations/service-catalog.md` | Canonical v1 YAML catalog with 25 services across 3 groups: *Media* (5, `collapsed: false`), *Cloud & Storage* (4, `collapsed: false`, includes `admins`-only `restic-browser`), and *ArtCraft Creative Suite* (16, `collapsed: true`, scoped to `["artcraft", "admins"]`). |
| `fixtures/icons/*.svg` | `context/integrations/service-catalog.md` | 28 lightweight SVG icons covering every `icon:` referenced by all 3 groups (`group-*.svg`) and all 25 services in `fixtures/services.yaml`. |
| `fixtures/custom.css` | `context/design-system.md`, `context/deployment-contract.md` | Sample alternate theme ("Midnight Teal") overriding `--ct-*` CSS custom properties and `data-ct-*` semantic DOM hooks (`<= 512 KiB`) for `CLOCKTOWER_CUSTOM_CSS_PATH`. |
| `fixtures/auth/userinfo-alice.json` | `context/integrations/authentication.md` | Standard OIDC UserInfo/claims fixture for admin user `alice` (`admins` + `artcraft` groups, `picture` URL present). |
| `fixtures/auth/userinfo-bob.json` | `context/integrations/authentication.md` | Standard OIDC UserInfo/claims fixture for standard user `bob` (`media-users` group only, `picture: null` to exercise initials/SVG avatar fallback and RBAC stripping). |
| `fixtures/docker/containers.json` | `context/integrations/docker-socket-proxy.md` | Docker Engine `/containers/json?all=true` payload matching containers in `fixtures/services.yaml`, exercising `healthy`, `unhealthy`, `running` (no healthcheck), and `exited` states. |
| `fixtures/weather/openmeteo-forecast.json` | `context/integrations/host-telemetry-weather.md` | OpenMeteo `/v1/forecast` current weather JSON payload (`temperature_2m`, `relative_humidity_2m`, `weather_code`, `wind_speed_10m`, `is_day`). |
| `fixtures/telemetry/host-metrics.json` | `context/integrations/host-telemetry-weather.md` | Optional host telemetry JSON fallback (`CLOCKTOWER_TELEMETRY_JSON_PATH`) when direct sysfs/NIC counters are unmounted offsite. |
| `fixtures/telemetry/host-metrics-extra.json` | `context/integrations/host-telemetry-weather.md` | Optional extended telemetry JSON (`CLOCKTOWER_TELEMETRY_EXTRA_JSON_PATH`) with sanitized `smartDisks[]` and `gpu` sample values. |
| `fixtures/status/media/alice.json` | `context/integrations/media-highlights.md` | Happy-path provisional sample for `alice` (`MediaHighlightsAdapter`, raw host schema `TBD` per Invariant #12). Note: `media/bob.json` is **intentionally omitted** to exercise missing per-user media JSON (`sourceState: "missing"`). |
| `fixtures/status/security-ok.json` | `context/integrations/security-ips.md` | Happy-path provisional sample (`SecurityAdapter`, raw host schema `TBD`): Fail2Ban jails healthy, 0 active bans, CrowdSec connected, GeoIP2 active. |
| `fixtures/status/backups-ok.json` | `context/integrations/backup-dr.md` | Happy-path provisional sample (`BackupAdapter`, raw host schema `TBD`): recent nightly Restic run succeeded across HDD & NVMe repositories with passing weekly verify drill. |
| `fixtures/status/updates-ok.json` | `context/integrations/service-updates.md` | Happy-path provisional sample (`UpdatesAdapter`, raw host schema `TBD`): 0 pending updates; all services pinned and current. |
| `fixtures/status/degraded/security-active-bans.json` | `context/integrations/security-ips.md` | Degraded provisional sample (`SecurityAdapter`, raw host schema `TBD`): active Fail2Ban bans, CrowdSec decisions, and flagged GeoIP2 probes (uses RFC 5737 test IPs). |
| `fixtures/status/degraded/security-malformed.json` | `context/integrations/security-ips.md` | **Intentionally invalid/truncated JSON** to exercise parser resilience and `sourceState: "error"` graceful degradation. |
| `fixtures/status/degraded/backups-stale.json` | `context/integrations/backup-dr.md` | Stale provisional sample (`BackupAdapter`, raw host schema `TBD`): timestamp older than `CLOCKTOWER_BACKUP_STALE_AFTER` (`26h`) to trigger `sourceState: "stale"`. |
| `fixtures/status/degraded/backups-error.json` | `context/integrations/backup-dr.md` | Error provisional sample (`BackupAdapter`, raw host schema `TBD`): failed nightly Restic snapshot and weekly verify error. |
| `fixtures/status/degraded/updates-pending.json` | `context/integrations/service-updates.md` | Pending updates provisional sample (`UpdatesAdapter`, raw host schema `TBD`): outdated pinned releases and an unpinned `:latest` container with release URLs and notes. |
| `fixtures/status/widgets/homelab-storage.json` | `context/integrations/widgets.md` | Global `progress` file widget fixture (`CLOCKTOWER_WIDGETS_DIR`). |
| `fixtures/status/widgets/jellyfin-continue/alice.json` | `context/integrations/widgets.md` | Per-user `media-row` widget fixture for `alice` with mockserver raster PNG thumbnails (`bob.json` intentionally omitted). |
| `fixtures/status/widgets/finance-snapshot/alice.json` | `context/integrations/widgets.md` | Per-user `sensitive: true` `kv` widget fixture for `alice` using placeholder amounts. |
| `fixtures/status/widgets/admin-ops-queue.json` | `context/integrations/widgets.md` | Admin-only `list` widget fixture. |
| `fixtures/status/widgets/restic-summary.json` | `context/integrations/widgets.md` | Global file widget attached as `service.widget` on admin-only `restic-browser` to verify RBAC intersection. |
| `fixtures/status/widgets/stale-sample.json` | `context/integrations/widgets.md` | Intentionally stale widget fixture (`updatedAt` older than `24h`) for staleness tests. |
