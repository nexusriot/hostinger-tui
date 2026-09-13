# Changelog

All notable changes to `hostinger-tui`. Versions follow
[semantic versioning](https://semver.org/); dates are ISO-8601.

## 0.2.0 — 2026-09-13

### Added

- **Catalog & purchase** (`C`): browse VPS plans and run a guided purchase
  wizard — price → template → data center → root password → confirm.
  `POST /api/vps/v1/virtual-machines`.
- **Setup / provision** an already-purchased VM from the action menu
  (`POST /{id}/setup`).
- **Domains** (`D`): portfolio list, per-domain detail, domain-lock and
  privacy-protection toggles, and an availability check.
- **DNS zone editor** (`z` from the domain screens): view records, delete a
  name/type group, reset the zone to defaults, list and restore zone snapshots.
- **Post-install scripts**: full CRUD, content read from a local file.
- **Malware scanner (Monarx)**: scan metrics, install, uninstall.
- **Set panel password** in the action menu (`PUT /{id}/panel-password`).
- **Firewall rule editing** (`e`) and **sync to VM** (`S`).
- **Docker project creation** from a local compose file (`c`).
- **Billing**: set a default payment method (`m`), delete one (`D`).
- **Metrics window switching** with `[` / `]` — 1h / 6h / 24h / 7d — plus
  sparkline history per series.
- **OS keyring** token storage: `hostinger-tui -set-token <token>`.
- `docs/API.md` — the full endpoint catalogue with per-operation status.
- Unit tests for the client and for the TUI update loop; `make test`,
  `make test-race`.

### Fixed

- **Backups restored the wrong backup.** The screen rendered the list sorted
  newest-first while the selection index addressed the API's own ordering, so
  the restored backup was not the highlighted one. The list is now sorted once
  on arrival.
- **The API token was written into `config.json`** by any in-app settings save,
  even when it came from the environment or the OS keyring. Only a token that
  was already in the file is written back.
- **`q` quit the app from text forms** — the Docker create-project form and the
  template picker's filter. `q` is now inert wherever a field has focus;
  `ctrl+c` still quits everywhere.
- **SSH did not get the terminal.** `ssh`/`mosh` ran while Bubble Tea still held
  the alt screen and stdin; they now go through `tea.ExecProcess`.
- **Mutations raced their own reloads.** Delete/create/update and the refetch
  that followed were dispatched concurrently, so a deleted row was routinely
  redisplayed. They are ordered now, and the refetch is skipped when the
  mutation fails so the error stays on screen.
- **Auto-refresh tickers multiplied.** Toggling `A` off and on before the
  in-flight tick fired left two self-rearming tickers, then four.
- **A purchase could be sent more than once.** `POST /virtual-machines` was
  retried up to 3× on `429`/`5xx`/network errors; it is now sent exactly once.
- A stale action poll could request action id `0` and surface a bogus error.
- A confirmation that dispatched no work left the spinner running forever.
- Applying a saved view dropped the selection check-marks while the selection
  itself was still live, so a later bulk stop could hit VMs that were no longer
  visible.

### Changed

- `.gitignore` patterns are anchored to the repository root. The previous
  unanchored `hostinger-tui` entry also matched the `cmd/hostinger-tui/` source
  directory, silently ignoring any new file added there.

## 0.1.0

Initial release: VM list with color-coded state, multi-select bulk power
actions, detail panel, start/stop/restart, recreate, hostname, root password,
PTR, nameservers, recovery mode, snapshot, backups, metrics, action log,
firewall groups and rules, public keys, Docker projects, SSH with per-VM
overrides, saved filter views, auto-refresh, clipboard copy.
