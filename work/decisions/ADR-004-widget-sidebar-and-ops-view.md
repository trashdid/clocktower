# ADR-004: Personal Widget Sidebar & Unified System/Ops View with Telemetry RBAC

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

In Phases 4 and 5, Clocktower placed low-level Linux host telemetry (`TelemetryBar`: CPU/RAM oscilloscopes, `/mnt/storage` vernier bars, NIC flux) in the Left Tower sidebar for all authenticated users, while placing Admin Operations (`AdminBar` pills + detail modals) at the bottom of the same narrow sidebar. Two issues emerged:

1. **Audience mismatch & least privilege:** Non-admin household or team users do not need host-level system telemetry cluttering their personal sidebar, and exposing host vitals to every authenticated user is unnecessarily broad (see `context/invariants.md` Invariant #1).
2. **Fragmented operations vs. personal customization:** Operators had server observability split across the sidebar and modal popups, while regular users lacked a dedicated, customizable widget rail for personal insights (weather, personal media stats, pinned favorite services, and future insight widgets).

## Decision

1. **Server-Side Telemetry RBAC (`CLOCKTOWER_TELEMETRY_GROUPS`):**
   - Host telemetry (`GET /api/v1/telemetry`) is restricted to **admins by default** (`isAdmin === true`).
   - Operators may optionally grant telemetry access to additional groups via `CLOCKTOWER_TELEMETRY_GROUPS` (comma/pipe/whitespace-delimited group list, or `*` for all authenticated users).
   - `GET /api/v1/me` exposes `canViewTelemetry: boolean`, and `GET /api/v1/telemetry` fails closed with `403 Forbidden` when the caller lacks permission.
   - All `/api/v1/admin/*` endpoints remain strictly `isAdmin`-only (`403` even for telemetry-only group members).
2. **Masthead View Switcher Dropdown (`data-ct-view-switcher`):**
   - Authorized users (`me.canViewTelemetry || me.isAdmin`) get a compact Radix dropdown switcher on the `CLOCKTOWER` masthead to toggle the right-hand Courtyard workspace between **Dashboard** (Services) and **System & Ops** (with a live aggregate status indicator dot for admins).
   - Standard users without telemetry or admin privileges see the static `CLOCKTOWER` masthead with zero switcher UI and trigger zero `/api/v1/telemetry` or `/api/v1/admin/*` network requests.
3. **Unified Tabular System & Ops Workspace (`data-ct-ops-view`):**
   - Merges **Host Vitals** and **Admin Operations** into one spacious tabbed workspace in the main Courtyard canvas:
     - **Host Vitals** (`canViewTelemetry || isAdmin`): full-width CPU/RAM oscilloscopes, thermal readout, vernier storage bars, NIC throughput, and uptime (`data-ct-telemetry-bar`).
     - **Security & IPS**, **Backup & DR**, **Service Updates** (`isAdmin` only): full inline operational panels (jails, ban history, CrowdSec, GeoIP2, Restic repos, verify drill, pending updates + **Refresh Now** trigger) plus summary status pills (`data-ct-admin-bar`, `data-ct-admin-pill`) and configured external admin tool shortcuts (`data-ct-admin-shortcut`).
4. **Modular Personal Widget Rail (`data-ct-widget-rail`):**
   - Refactors the Left Tower body into a customizable widget-style rail (`data-ct-widget="<id>"`) focused on live user-insight widgets sourced from services (starting with **Weather** and **Personal Media**, designed to add future app-backed insight widgets) plus a per-user **Customize** dialog (show/hide and reorder persisted in `localStorage` keyed by `me.username`).

## Alternatives Considered

- **Option B — Keep System & Ops inside the Left Tower sidebar:** Swapping the narrow 312–360px sidebar between Widgets and System & Ops would keep Services visible on the right, but leaves Fail2Ban tables, Restic repositories, and update release notes cramped or still reliant on modal popups. Option A gives System & Ops full Courtyard width while keeping the Tower clock and personal widgets anchored.

## Consequences & Contract Updates

- **Positive:** Cleaner least-privilege default for host telemetry; cohesive single-pane observability for admins; extensible widget-first sidebar tailored to end users.
- **Trade-offs / Risks:** Existing operators expecting every user to see Host Vitals must explicitly set `CLOCKTOWER_TELEMETRY_GROUPS=*` (or their target group names).
- **Files in `context/` and `api/` to update:**
  - `api/openapi.yaml` (`MeResponse.canViewTelemetry`, `403` on `GET /api/v1/telemetry`)
  - `context/deployment-contract.md` (`CLOCKTOWER_TELEMETRY_GROUPS`)
  - `context/product-brief.md` (Personal Widget Sidebar + unified System & Ops view)
  - `context/design-system.md` (new `data-ct-view-switcher`, `data-ct-ops-view`, `data-ct-widget-rail`, `data-ct-widget` hooks)
