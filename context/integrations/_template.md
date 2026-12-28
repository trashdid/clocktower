# Integration Contract: <Integration Name>

> **Status:** Draft | Active
> **Last Updated:** YYYY-MM-DD

## 1. Purpose & Visibility Scope

- **Purpose:** <!-- One-sentence summary of what this integration provides to Clocktower. -->
- **Visibility / RBAC:** <!-- Public | Authenticated User | Per-User | Admin-Only (server-enforced) -->

## 2. Source, Transport & Configuration

- **Transport:** <!-- HTTP API | Mounted JSON file | Filesystem probe | Trigger file -->
- **Endpoint / Mount Path:** <!-- Exact env var name, default URL, or container path -->
- **Refresh / Caching Strategy:** <!-- Polling interval, TTL, or on-demand read -->
- **Write Side-Effects:** <!-- None (read-only) | Describe exact trigger/write path if applicable -->

## 3. Input / Payload Schema

<!-- Document the exact verified JSON keys, headers, or API fields. Mark unverified fields explicitly as TBD. -->

```json
{
  "_note": "TBD — replace with sanitized sample payload from the server"
}
```

## 4. Stale, Missing & Error Behavior

- **Stale threshold:** <!-- e.g., timestamp older than X hours -> Stale status -->
- **Missing file / unreachable upstream:** <!-- Exact graceful fallback behavior -->
- **Malformed data:** <!-- Logging + safe fallback without crashing UI -->

## 5. Offsite Local Mock Fixture

- **Fixture path:** <!-- e.g., fixtures/<name>.json -->
- **How to exercise locally:** <!-- Brief note on how local dev/tests consume this fixture -->
