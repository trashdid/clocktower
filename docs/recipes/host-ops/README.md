# Host Telemetry Extra Exporter & Systemd Trigger Units

These host-side templates power both halves of `ADR-007` while keeping Clocktower itself hardened (`read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, UID/GID `65532`, zero `/dev/*` mounts, zero shell execution inside the container).

## 1. Extended Host Telemetry (`/status/telemetry-extra.json`)

- **Script:** [`export-telemetry-extra.sh`](export-telemetry-extra.sh)
- **Units:** [`clocktower-telemetry-extra.service`](clocktower-telemetry-extra.service) and [`clocktower-telemetry-extra.timer`](clocktower-telemetry-extra.timer)
- **Output schema:** Matches `backend/internal/telemetry/extra.go` (`collectedAt`, `smartDisks[]`, `gpu`).
- **Graceful behavior:** When `/status/telemetry-extra.json` is absent, stale (older than `CLOCKTOWER_TELEMETRY_EXTRA_STALE_AFTER`, default `10m`), oversized, or malformed, Clocktower omits the S.M.A.R.T. and iGPU/QSV panels cleanly without degrading core Host Vitals.

Install on the Ubuntu host:

```bash
sudo install -m 0755 export-telemetry-extra.sh /usr/local/lib/clocktower/export-telemetry-extra.sh
sudo install -m 0644 clocktower-telemetry-extra.service clocktower-telemetry-extra.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now clocktower-telemetry-extra.timer
```

## 2. Generalized Admin Trigger Actions (`/triggers/*.trigger`)

- **Units:** [`clocktower-trigger@.path`](clocktower-trigger@.path) and [`clocktower-trigger@.service`](clocktower-trigger@.service)
- **Permissions:** Ensure the host triggers directory is owned by UID/GID `65532:65532` (`distroless:nonroot`):

```bash
sudo mkdir -p /srv/clocktower/triggers
sudo chown 65532:65532 /srv/clocktower/triggers
sudo chmod 0750 /srv/clocktower/triggers
```

- **Example `services.yaml` actions (`ADR-007`, strictly `admin_only: true`):**

```yaml
actions:
  - id: "verify-backups"
    label: "Verify Backups"
    description: "Run a host backup verification drill."
    trigger_file: "backup-verify.trigger"
    cooldown: "30s"
    confirm: true
    admin_only: true
```

- **Install & enable for `backup-verify`:**

```bash
sudo install -m 0644 clocktower-trigger@.path clocktower-trigger@.service /etc/systemd/system/
sudo mkdir -p /etc/systemd/system/clocktower-trigger@backup-verify.service.d
sudo systemctl daemon-reload
sudo systemctl enable --now clocktower-trigger@backup-verify.path
```

Create a drop-in override `/etc/systemd/system/clocktower-trigger@backup-verify.service.d/override.conf` to point `ExecStart` at your real maintenance script (keep the trigger removal line intact):

```ini
[Service]
ExecStart=/usr/local/bin/my-backup-verify.sh
```

After Clocktower returns `202 Accepted` for `POST /api/v1/admin/actions/{id}`, the UI runs bounded **post-trigger burst-polling** (`2.5s` interval for up to `30s`, stopping early once status `lastUpdated` advances).
