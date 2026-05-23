# hostinger-tui

Golang TUI (Bubble Tea) for the [Hostinger VPS API](https://developers.hostinger.com/).

## Features

- List VMs with color-coded `state`
- Structured detail panel (toggle raw JSON with `J`)
- Start / Stop / Restart with confirmation prompts
- Action menu (`a`): recreate (reinstall OS), set root password, set hostname, set PTR, start/stop recovery mode, snapshot, backups, metrics, ssh-opts
- Snapshot screen (`n`): one snapshot per VM — create / restore / delete
- Backups screen (`b`): list and restore
- Metrics screen (`m`): CPU/RAM/disk bars, net totals, uptime — pulled from the time-bucketed `/metrics` endpoint
- Auto-refresh toggle (`A`) with configurable interval
- SSH (`e`) with per-VM overrides (user, port, identity, jump host, mosh, extra args)
- Per-VM SSH options editor (`o`)
- Saved filter views (`V` to open, `S` to save)
- Copy IPv4 (`y`) or VM ID (`Y`) to clipboard

## Keybindings (list screen)

```
r  refresh           a  actions menu        A  toggle auto-refresh
s  start             n  snapshot            o  edit SSH options
x  stop  (confirm)   b  backups             V  saved views
R  restart (confirm) m  metrics             S  save current filter
e  ssh               enter  details         y/Y  copy ip / id
q  quit              esc/backspace  back
```

## Config

Default path: `~/.config/hostinger-tui/config.json` (respects `XDG_CONFIG_HOME`).

```json
{
  "api": {
    "token": "YOUR_TOKEN",
    "base_url": "https://developers.hostinger.com"
  },
  "ssh": {
    "user": "root",
    "port": 22,
    "identity_file": "~/.ssh/id_ed25519",
    "jump_host": "user@bastion.example.com",
    "use_mosh": false,
    "extra_args": ["-o", "StrictHostKeyChecking=accept-new"]
  },
  "ssh_by_vm": {
    "17923":  { "user": "deploy", "port": 2222 },
    "srv17923.hstgr.cloud": { "identity_file": "~/.ssh/srv17923" }
  },
  "ui": {
    "auto_refresh": true,
    "refresh_seconds": 30
  },
  "saved_views": [
    { "name": "running",  "filter": "running" },
    { "name": "kvm4",     "filter": "KVM 4"   }
  ]
}
```

Env overrides: `HAPI_API_TOKEN` / `HOSTINGER_API_KEY`, `HOSTINGER_API_BASE_URL`, `HOSTINGER_SSH_USER`.

## API reference

All endpoints are aligned with the official OpenAPI spec at
[github.com/hostinger/api](https://github.com/hostinger/api). Base URL is
`https://developers.hostinger.com`.

Implemented paths (`/api/vps/v1/...`):

- `GET virtual-machines`, `GET virtual-machines/{id}`
- `POST {id}/start`, `POST {id}/stop`, `POST {id}/restart`
- `POST {id}/recreate` (reinstall OS — requires `template_id`)
- `PUT {id}/hostname`, `PUT {id}/root-password`
- `POST {id}/recovery` (body `root_password`), `DELETE {id}/recovery`
- `POST {id}/ptr/{ipAddressId}` (body `domain`), `DELETE {id}/ptr/{ipAddressId}`
- `GET/POST/DELETE {id}/snapshot`, `POST {id}/snapshot/restore`
- `GET {id}/backups`, `POST {id}/backups/{backupId}/restore`
- `GET {id}/metrics?date_from=...&date_to=...`
- `GET templates`, `GET data-centers`

Notes:

- **Snapshot is singular** — a VM has at most one snapshot at a time.
- **Recreate destroys data**. The TUI prompts for a template ID, then a
  password, then a confirm step.
- **PTR uses the IPv4 address ID** (returned in `GET virtual-machines/{id}`),
  not the raw IP string. Open Details first to populate it.
- **Metrics** is time-bucketed; the TUI shows the latest sample of each series
  for the last hour.

## Run

```
go run ./cmd/hostinger-tui
```

## Build

```
make help                   # list targets
make x86_64                 # linux/amd64 -> dist/
make x86_64-static          # CGO off, fully static
make uconsole pizero2w      # arm64 builds for ClockworkPi / Pi Zero 2 W
make darwin windows         # macOS + Windows
make all                    # everything into dist/

make debs                   # deb-amd64 + deb-arm64 + deb-armhf -> build/
make deb-amd64 VERSION=0.1.1
```

`make debs` requires `dpkg-deb`. There is also a shell-script equivalent
(`./build-deb.sh [amd64|arm64]`, `./build-deb-arm64.sh`) that produces the
same output.
