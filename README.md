# hostinger-tui

Golang TUI (Bubble Tea) for the [Hostinger VPS API](https://developers.hostinger.com/).

Current version: **0.2.0** — see [CHANGELOG.md](CHANGELOG.md).

## Features

- List VMs with color-coded `state`
- **Multi-select** (`space`, `ctrl+a`) for bulk start / stop / restart
- Structured detail panel (toggle raw JSON with `J`)
- Start (immediate); Stop / Restart behind a confirmation prompt
- Action menu (`a`): recreate (reinstall OS), setup / provision a purchased VM, set root/panel password, set hostname, set PTR, nameservers, start/stop recovery mode, snapshot, backups, metrics, action log, firewall, public keys, docker, **Monarx malware scanner**, **post-install scripts**, ssh-opts
- Snapshot screen (`n`): one snapshot per VM — create / restore / delete
- Backups screen (`b`): list (newest first) and restore
- Metrics screen (`m`): CPU/RAM/disk bars **+ sparkline history**, net totals, uptime — from the time-bucketed `/metrics` endpoint; `[` / `]` switch the window between 1h / 6h / 24h / 7d
- Firewall: groups + rules, **add / edit / delete**, attach / detach, **sync** to VM (enum-correct protocol & source)
- Docker: list projects/containers, logs, start/stop/restart/update/down, **create from a compose file** (`c`)
- Post-install scripts: full CRUD, content loaded from a local file
- Malware scanner (Monarx): scan metrics, install / uninstall
- **Catalog & purchase** (`C`): browse VPS plans and run a guided purchase wizard (price → template → data center → password → confirm)
- **Domains** (`D`): portfolio list, lock & privacy toggles, nameservers (shown, not editable), availability check, and per-domain **DNS zone** editor (view / delete records, reset, snapshots restore)
- Billing (`$`): subscriptions (auto-renewal), payment methods (set default / delete)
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
space  select        ctrl+a  select all     $  billing
D  domains           C  catalog / purchase  q  quit
/  filter            esc/backspace  back    ctrl+c  quit (any screen)
```

With one or more VMs selected (`space`), `s` / `x` / `R` apply to the whole
selection.

`q` quits from the list and from read-only screens. It is inert while a text
field or a filter is focused — there it is just the letter `q`. `ctrl+c` always
quits.

## Config

Default path: `~/.config/hostinger-tui/config.json` (respects `XDG_CONFIG_HOME`);
override with `-config /path/to/config.json`.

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

**Token resolution order:** env → `config.json` → OS keyring. To keep the token
out of plaintext config, store it in the system keyring once:

```
hostinger-tui -set-token YOUR_TOKEN
```

(Uses the OS secret service — Secret Service/DBus on Linux, Keychain on macOS,
Credential Manager on Windows.)

The app rewrites `config.json` when you toggle auto-refresh, save a view, or
edit SSH options. It only ever writes back the token that was already in the
file, so a token supplied by the environment or the keyring is never persisted
to disk.

## API reference

All endpoints are aligned with the official OpenAPI spec at
[github.com/hostinger/api](https://github.com/hostinger/api). Base URL is
`https://developers.hostinger.com`.

The full endpoint catalogue, request bodies and the implemented/not-implemented
status of every operation live in [docs/API.md](docs/API.md). In short: 76 of the
API's 133 operations are reachable from the UI — the **entire VPS and Billing
surface**, plus **DNS zone management** and a **domain portfolio** view — and 8
more are implemented in `internal/hostinger` without a key binding yet.
Core VPS paths (`/api/vps/v1/...`):

- `GET virtual-machines`, `GET virtual-machines/{id}`
- `POST virtual-machines` (purchase), `POST {id}/setup` (provision)
- `POST {id}/start`, `POST {id}/stop`, `POST {id}/restart`
- `POST {id}/recreate` (reinstall OS — requires `template_id`)
- `PUT {id}/hostname`, `PUT {id}/root-password`, `PUT {id}/panel-password`
- `POST {id}/recovery` (body `root_password`), `DELETE {id}/recovery`
- `POST {id}/ptr/{ipAddressId}` (body `domain`), `DELETE {id}/ptr/{ipAddressId}`
- `GET/POST/DELETE {id}/snapshot`, `POST {id}/snapshot/restore`
- `GET {id}/backups`, `POST {id}/backups/{backupId}/restore`
- `GET {id}/metrics?date_from=...&date_to=...`
- `GET/POST/PUT/DELETE firewall...` incl. `rules/{ruleId}` and `sync/{vmId}`
- `GET/POST {id}/docker...` incl. compose `POST {id}/docker`
- `GET/POST/PUT/DELETE post-install-scripts`, `GET/POST/DELETE {id}/monarx`
- `GET templates`, `GET templates/{id}`, `GET data-centers`
- Billing: `GET catalog`, `subscriptions`, `payment-methods` (+ default/delete)
- DNS: `GET/PUT/DELETE zones/{domain}`, `reset`, snapshots
- Domains: `GET portfolio[/{domain}]`, lock, privacy, nameservers, availability

Notes:

- **Snapshot is singular** — a VM has at most one snapshot at a time.
- **Recreate destroys data**. The TUI opens the OS template picker (`/` filters
  it), then asks for a root password, then shows a confirm step naming the
  template.
- **PTR uses the IPv4 address ID** (returned in `GET virtual-machines/{id}`),
  not the raw IP string. Open Details first to populate it.
- **Metrics** is time-bucketed; the TUI shows the latest sample of each series
  plus a sparkline of the whole window. `[` / `]` change the window
  (1h / 6h / 24h / 7d).
- **Purchasing is never retried.** Every other call retries up to 3× on 429/5xx,
  but `POST /virtual-machines` is sent exactly once so a transient failure can't
  turn into a second order.

## Run

```
go run ./cmd/hostinger-tui
```

Flags: `-config <path>` (alternate config file), `-set-token <token>` (store the
API token in the OS keyring and exit).

## Test

```
make test                   # go test ./...
make test-race              # -race -count=1
make vet fmt tidy
```

## Build

```
make help                   # list targets
make x86_64                 # linux/amd64 -> dist/
make x86_64-static          # CGO off, fully static
make freebsd-x86_64         # freebsd/amd64, static
make uconsole pizero2w      # arm64 builds for ClockworkPi / Pi Zero 2 W
make pizero2w-armhf         # linux/arm v7 (32-bit Raspberry Pi OS)
make darwin windows         # macOS + Windows
make all                    # everything into dist/

make debs                   # deb-amd64 + deb-arm64 + deb-armhf -> build/
make deb-amd64 VERSION=0.2.1
```

`make debs` requires `dpkg-deb`. There is also a shell-script equivalent
(`./build-deb.sh [amd64|arm64]`, `./build-deb-arm64.sh`) that produces the
same output.
