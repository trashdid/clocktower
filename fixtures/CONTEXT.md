# fixtures/ — Offsite Development & Test Data Contract

> **Role:** Factory shelf for sanitized local development and automated test fixtures. Because Clocktower is built offsite without direct access to the Ubuntu home server, Authentik, `docker-proxy`, or host cron jobs, every external dependency must be exercisable using fixtures stored here.

## Rules

1. **Sanitize everything:** Never commit real API tokens, private IPs, real usernames/emails, or sensitive host logs. Replace personal or sensitive values with realistic placeholders.
2. **Stay aligned with contracts:** Every fixture file added here should correspond to a documented contract in `context/integrations/` (or the service catalog format once decided).
3. **Include edge cases:** Alongside happy-path samples, include fixtures for degraded states (e.g., stale backup timestamp, missing per-user media file, unhealthy container, pending updates, empty ban list) so UI fallbacks can be verified locally.
4. **No runtime hardcoding:** Application code must read fixture paths via environment variables or test configuration—never hardcode `fixtures/` paths as production defaults.

## Fixture Index

*(Add entries here as integration contracts and config schemas are defined.)*

| Fixture Path | Mirrors Contract | Purpose / Scenario |
| :--- | :--- | :--- |
| *(none yet)* | — | — |
