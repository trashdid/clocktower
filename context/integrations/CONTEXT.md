# context/integrations/ — Shelf Contract

> **Role:** Uniform Shelf holding one contract file per external data source, API, or host-exported file that Clocktower integrates with. Agents working on a single feature should read **only** this file plus the relevant integration contract.

## How to Add or Update an Integration Contract

1. Copy `_template.md` to `<integration-name>.md` (lowercase kebab-case).
2. Fill in only verified details (endpoint/mount path, auth/RBAC visibility, exact payload schema, staleness/error rules, and corresponding mock fixture path in `fixtures/`).
3. Mark any unconfirmed fields or JSON keys explicitly as `TBD`—never guess undocumented shapes.
4. Register the new file in the **Planned & Active Integrations** table below.

## Planned & Active Integrations

| Integration | Status | Visibility Scope | Contract File |
| :--- | :--- | :--- | :--- |
| Authentik (Forward-Auth + Core API) | Pending | Authenticated User / Admin | *(create from `_template.md`)* |
| Docker Socket Proxy (Container Health) | Pending | Authenticated User | *(create from `_template.md`)* |
| Per-User Media Highlights (Streamystats/Jellyfin) | Pending | Per-User (matched by username) | *(create from `_template.md`)* |
| Host Telemetry & Weather (OpenMeteo) | Pending | Authenticated User | *(create from `_template.md`)* |
| Security & IPS Monitor (Fail2Ban / CrowdSec / GeoIP2) | Pending | Admin-Only | *(create from `_template.md`)* |
| Backup & DR Monitor (Restic) | Pending | Admin-Only | *(create from `_template.md`)* |
| Service Update Monitor & Refresh Trigger | Pending | Admin-Only | *(create from `_template.md`)* |

*(Keep contracts unprefilled until each integration's real source format or API contract is ready to be defined.)*
