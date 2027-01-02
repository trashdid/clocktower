# Companion Exporter Scheduling: `services.yaml`, Systemd Timers & Sidecar Compose

All per-user scripts in this directory keep API tokens **completely outside Clocktower** (`type: file`, zero-credential default per `ADR-005`).

## 1. Matching `services.yaml` Declarations

Paste the snippets you use into your mounted `/config/services.yaml` (top-level `widgets:`). On `ADR-008`, `sidebar`, `top`, `above-groups`, and `below-groups` all consolidate onto the responsive **Home Widget Canvas** (`/`).

```yaml
widgets:
  - id: "jellyfin-continue"
    title: "Continue Watching"
    type: "file"
    template: "media-row"
    placement: "above-groups"
    per_user: true
    stale_after: "2h"
    allowed_groups: []
    media_proxy:
      allowed_origins:
        - "https://jellyfin.home.example.test"

  - id: "finance-snapshot"
    title: "Finance Snapshot"
    type: "file"
    template: "kv"
    placement: "sidebar"
    per_user: true
    stale_after: "24h"
    sensitive: true
    allowed_groups: []

  - id: "immich-memories"
    title: "On This Day"
    type: "file"
    template: "media-row"
    placement: "below-groups"
    per_user: true
    stale_after: "24h"
    allowed_groups: []
    media_proxy:
      allowed_origins:
        - "https://immich.home.example.test"

  - id: "seafile-quota"
    title: "Cloud Quota"
    type: "file"
    template: "progress"
    placement: "sidebar"
    per_user: true
    stale_after: "6h"
    allowed_groups: []

  - id: "romm-recent"
    title: "Recently Played"
    type: "file"
    template: "media-row"
    placement: "below-groups"
    per_user: true
    stale_after: "24h"
    allowed_groups: []
    media_proxy:
      allowed_origins:
        - "https://romm.home.example.test"

  - id: "rankd-summary"
    title: "Rankd"
    type: "file"
    template: "list"
    placement: "below-groups"
    per_user: false
    stale_after: "6h"
    allowed_groups: []
```

## 2. Host Systemd `.service` + `.timer` Template

Store secrets in a root-only file outside the repo (for example `/etc/clocktower-exporters/jellyfin-alice.conf`, mode `0600`).

`/etc/systemd/system/clocktower-export@.service`:

```ini
[Unit]
Description=Clocktower widget exporter (%i)
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
EnvironmentFile=/etc/clocktower-exporters/%i.conf
ExecStart=/usr/local/lib/clocktower-exporters/${EXPORTER_SCRIPT}
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ReadWritePaths=/srv/clocktower/status/widgets
```

`/etc/systemd/system/clocktower-export@.timer`:

```ini
[Unit]
Description=Run Clocktower widget exporter (%i) every 10 minutes

[Timer]
OnBootSec=1m
OnUnitActiveSec=10m
RandomizedDelaySec=30s
Persistent=true

[Install]
WantedBy=timers.target
```

Example `/etc/clocktower-exporters/jellyfin-alice.conf` (`chmod 0600`):

```ini
EXPORTER_SCRIPT=jellyfin-continue-watching.sh
JELLYFIN_BASE_URL=https://jellyfin.home.example.test
JELLYFIN_API_KEY=replace-with-jellyfin-api-key
CLOCKTOWER_USERNAME=alice
JELLYFIN_USER_ID=replace-with-jellyfin-user-uuid
OUT_DIR=/srv/clocktower/status/widgets/jellyfin-continue
FILE_MODE=0644
```

Enable:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now clocktower-export@jellyfin-alice.timer
```

## 3. Optional Sidecar Compose Snippet

If you prefer running exporters in a dedicated container rather than host systemd timers, mount `/status/widgets` `:rw` **only** into the sidecar (keep Clocktower's `/status` mount `:ro`):

```yaml
services:
  clocktower-exporter:
    image: alpine:3.21
    restart: unless-stopped
    read_only: true
    cap_drop: [ALL]
    security_opt:
      - no-new-privileges:true
    environment:
      FIREFLY_BASE_URL: https://firefly.home.example.test
      FIREFLY_PAT: ${FIREFLY_PAT_ALICE}
      CLOCKTOWER_USERNAME: alice
      OUT_DIR: /status/widgets/finance-snapshot
      FILE_MODE: "0644"
    volumes:
      - ./exporters:/exporters:ro
      - ${CLOCKTOWER_STATUS_HOST_DIR:-./status}/widgets:/status/widgets:rw
    command:
      - /bin/sh
      - -c
      - |
        apk add --no-cache bash curl jq >/dev/null
        while true; do
          bash /exporters/firefly-iii.sh || true
          sleep 600
        done
```
