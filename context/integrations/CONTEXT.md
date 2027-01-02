# context/integrations/ — Shelf Contract

> **Role:** Uniform Shelf holding one contract file per external data source, API, or host-exported file that Clocktower integrates with. Agents working on a single feature should read **only** this file plus the relevant integration contract.

## How to Add or Update an Integration Contract

1. Copy `_template.md` to `<integration-name>.md` (lowercase kebab-case).
2. Fill in only verified details (endpoint/mount path, auth/RBAC visibility, exact payload schema, staleness/error rules, and corresponding mock fixture path in `fixtures/`).
3. Mark any unconfirmed fields or JSON keys explicitly as `TBD`—never guess undocumented shapes (Invariant #12).
4. Register the new file in the **Planned & Active Integrations** table below.

## Planned & Active Integrations

| Integration | Status | Visibility Scope | Contract File |
| :--- | :--- | :--- | :--- |
| Authentication & Identity (OIDC / Forward Auth) | Active (`ADR-003`) | Authenticated User / Admin | [`authentication.md`](./authentication.md) |
| Service Catalog & Custom Icons (`services.yaml`) | Active | Authenticated User (RBAC-filtered) | [`service-catalog.md`](./service-catalog.md) |
| Docker Socket Proxy (Container Health) | Active | Authenticated User | [`docker-socket-proxy.md`](./docker-socket-proxy.md) |
| Host Telemetry & Weather (OpenMeteo) | Active | Admin + optional `CLOCKTOWER_TELEMETRY_GROUPS` (Telemetry) / Authenticated User (Weather) | [`host-telemetry-weather.md`](./host-telemetry-weather.md) |
| Per-User Media Highlights (Streamystats/Jellyfin) | Active (`TBD` raw input behind `MediaHighlightsAdapter`) | Per-User (matched by username) | [`media-highlights.md`](./media-highlights.md) |
| Security & IPS Monitor (Fail2Ban / CrowdSec / GeoIP2) | Active (`TBD` raw input behind `SecurityAdapter`) | Admin-Only | [`security-ips.md`](./security-ips.md) |
| Backup & DR Monitor (Restic) | Active (`TBD` raw input behind `BackupAdapter`) | Admin-Only | [`backup-dr.md`](./backup-dr.md) |
| Service Update Monitor & Refresh Trigger | Active (`TBD` raw input behind `UpdatesAdapter`) | Admin-Only | [`service-updates.md`](./service-updates.md) |
| Generalized Admin Trigger Actions | Active (`ADR-007`) | Admin-Only | [`admin-actions.md`](./admin-actions.md) |
| Pluggable Widget Engine & Media Proxy | Active (`ADR-005`) | Authenticated User / Per-User / Admin-Only (strict RBAC intersection) | [`widgets.md`](./widgets.md) |
