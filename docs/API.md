# Hostinger API Reference

A practical reference for the [Hostinger API](https://developers.hostinger.com/),
scoped to what `hostinger-tui` uses (and could use). Generated from the official
OpenAPI spec at [github.com/hostinger/api](https://github.com/hostinger/api/blob/main/openapi.json)
(`openapi: 3.0.0`, spec version **0.19.1**).

The full API exposes **133 operations across 36 tags**. This TUI is VPS-focused:
it covers the whole VPS and Billing surface plus DNS zones and the domain
portfolio — 76 operations reachable from the UI and 8 more implemented in the
client but not yet bound to a key (see [Coverage](#coverage)).

---

## Conventions

| | |
|---|---|
| **Base URL** | `https://developers.hostinger.com` |
| **Auth** | `Authorization: Bearer <API_TOKEN>` (HTTP bearer). Tokens are created at <https://hpanel.hostinger.com/profile/api> and inherit the owning user's permissions. They may optionally expire. |
| **Content type** | All requests must send `Content-Type: application/json`. `POST`/`PUT`/`PATCH` may carry a JSON body. |
| **Pagination** | List endpoints return **50 items/page**. Use `?page=N` to page (e.g. `/api/vps/v1/public-keys?page=2`). |
| **Rate limiting** | Over-limit returns `429 Too Many Requests`. Rate-limit headers are included on responses. Repeated abuse can temporarily block your IP. |
| **Errors** | Non-2xx responses return JSON with an `error` (human-readable) field and a `correlation_id` field (quote it when contacting support). |
| **Async ops** | Mutating VPS calls return an **action** record (`id`, `state` = `pending`/`completed`/`failed`). Poll `GET .../actions/{actionId}` until terminal. |

> **TUI client behaviour** (`internal/hostinger/client.go`): 20 s default timeout;
> up to 3 attempts with truncated exponential back-off (500 ms → 1 s) on `429`
> and `5xx`; bails immediately on other `4xx`. Collection responses are unwrapped
> from either a bare array or a `{ "data": [...] }` envelope.
>
> **`POST /virtual-machines` is the one exception** — it goes through `doOnce`
> and is never retried, because replaying an accepted order would bill twice.

---

## Coverage

Legend:

- ✅ **wired to the UI** — there is a key binding or screen that reaches it.
- 🔌 **client only** — `internal/hostinger` implements it, but nothing in
  `internal/tui` calls it yet. Usable as a library, not from the TUI.
- ⛔ not implemented at all.

| Category | Endpoints | UI | Client only | Missing |
|---|---:|---:|---:|---:|
| VPS: Virtual machine | 15 | 13 | 2 | 0 |
| VPS: Snapshots | 4 | 4 | 0 | 0 |
| VPS: Backups | 2 | 2 | 0 | 0 |
| VPS: Actions | 2 | 2 | 0 | 0 |
| VPS: Recovery | 2 | 2 | 0 | 0 |
| VPS: PTR records | 2 | 1 | 1 | 0 |
| VPS: Public Keys | 4 | 4 | 0 | 0 |
| VPS: Firewall | 10 | 10 | 0 | 0 |
| VPS: Docker Manager | 10 | 10 | 0 | 0 |
| VPS: OS Templates | 2 | 1 | 1 | 0 |
| VPS: Data centers | 1 | 1 | 0 | 0 |
| VPS: Post-install scripts | 5 | 4 | 1 | 0 |
| VPS: Malware scanner (Monarx) | 3 | 3 | 0 | 0 |
| Billing: Subscriptions | 3 | 3 | 0 | 0 |
| Billing: Payment methods | 3 | 3 | 0 | 0 |
| Billing: Catalog | 1 | 1 | 0 | 0 |
| DNS: Zone | 5 | 3 | 2 | 0 |
| DNS: Snapshot | 3 | 2 | 0 | 1 |
| Domains (Portfolio / Availability) | 9 | 7 | 1 | 1 |
| Domains (WHOIS / Forwarding) | 8 | 0 | 0 | 8 |
| Hosting (Websites / Databases / WordPress / NodeJS / …) | 23 | 0 | 0 | 23 |
| Reach (Contacts / Segments / Profiles) | 11 | 0 | 0 | 11 |
| Ecommerce: Stores | 2 | 0 | 0 | 2 |
| Horizons: Websites | 2 | 0 | 0 | 2 |
| Domain Access Verifier | 1 | 0 | 0 | 1 |
| **Total** | **133** | **76** | **8** | **49** |

The eight 🔌 client-only calls, in one place: `ResetHostname`,
`ListVMPublicKeys`, `DeletePTR`, `GetTemplate`, `GetPostInstallScript`,
`UpdateDNSRecords`, `ValidateDNSRecords`, `UpdateDomainNameservers`.

---

## VPS

All VPS paths are prefixed `/api/vps/v1`. `{id}` below is `{virtualMachineId}`.

### Virtual machine
| Method | Path | Summary | TUI |
|---|---|---|---|
| GET | `/virtual-machines` | List VMs | ✅ `ListVMs` |
| POST | `/virtual-machines` | **Purchase** a new VM — body `{item_id*, payment_method_id, setup*, coupons}` | ✅ `PurchaseVM` (`C`) |
| GET | `/virtual-machines/{id}` | VM details | ✅ `GetVM` |
| POST | `/virtual-machines/{id}/setup` | Setup a purchased VM — `{template_id*, data_center_id*, post_install_script_id, password, hostname, install_monarx, enable_backups, ns1, ns2, public_key}` | ✅ `SetupVM` (`a` → Setup) |
| POST | `/virtual-machines/{id}/start` | Start | ✅ `StartVM` |
| POST | `/virtual-machines/{id}/stop` | Stop | ✅ `StopVM` |
| POST | `/virtual-machines/{id}/restart` | Restart | ✅ `RestartVM` |
| POST | `/virtual-machines/{id}/recreate` | Reinstall OS — `{template_id*, password, panel_password, post_install_script_id}` | ✅ `RecreateVM` |
| PUT | `/virtual-machines/{id}/hostname` | Set hostname — `{hostname*}` | ✅ `SetHostname` |
| DELETE | `/virtual-machines/{id}/hostname` | Reset hostname | 🔌 `ResetHostname` |
| PUT | `/virtual-machines/{id}/root-password` | Set root password — `{password*}` | ✅ `SetRootPassword` |
| PUT | `/virtual-machines/{id}/panel-password` | Set panel password — `{password*}` | ✅ `SetPanelPassword` |
| PUT | `/virtual-machines/{id}/nameservers` | Set NS — `{ns1*, ns2, ns3}` | ✅ `UpdateNameservers` |
| GET | `/virtual-machines/{id}/metrics` | Time-bucketed usage — query `date_from*`, `date_to*` (RFC3339) | ✅ `GetMetrics` |
| GET | `/virtual-machines/{id}/public-keys` | Keys attached to VM | 🔌 `ListVMPublicKeys` |

### Snapshots — singular (one per VM)
| Method | Path | TUI |
|---|---|---|
| GET | `/virtual-machines/{id}/snapshot` (404 ⇒ none) | ✅ `GetSnapshot` |
| POST | `/virtual-machines/{id}/snapshot` | ✅ `CreateSnapshot` |
| DELETE | `/virtual-machines/{id}/snapshot` | ✅ `DeleteSnapshot` |
| POST | `/virtual-machines/{id}/snapshot/restore` | ✅ `RestoreSnapshot` |

### Backups
| Method | Path | TUI |
|---|---|---|
| GET | `/virtual-machines/{id}/backups` | ✅ `ListBackups` |
| POST | `/virtual-machines/{id}/backups/{backupId}/restore` | ✅ `RestoreBackup` |

> The API does not promise an order. The TUI sorts the list newest-first on
> arrival so the highlighted row and the restore target are always the same
> backup.

### Actions (async op log)
| Method | Path | TUI |
|---|---|---|
| GET | `/virtual-machines/{id}/actions` | ✅ `ListActions` |
| GET | `/virtual-machines/{id}/actions/{actionId}` | ✅ `GetAction` |

### Recovery
| Method | Path | Body | TUI |
|---|---|---|---|
| POST | `/virtual-machines/{id}/recovery` | `{root_password*}` | ✅ `StartRecovery` |
| DELETE | `/virtual-machines/{id}/recovery` | — | ✅ `StopRecovery` |

### PTR records (reverse DNS)
| Method | Path | Body | TUI |
|---|---|---|---|
| POST | `/virtual-machines/{id}/ptr/{ipAddressId}` | `{domain*}` | ✅ `SetPTR` |
| DELETE | `/virtual-machines/{id}/ptr/{ipAddressId}` | — | 🔌 `DeletePTR` |

> `{ipAddressId}` is the **IPv4 address id** from `GET /virtual-machines/{id}`, not the IP string.

### Public Keys (account-level)
| Method | Path | Body | TUI |
|---|---|---|---|
| GET | `/public-keys` | — | ✅ `ListPublicKeys` |
| POST | `/public-keys` | `{name*, key*}` | ✅ `CreatePublicKey` |
| POST | `/public-keys/attach/{id}` | `{ids*: int[]}` | ✅ `AttachPublicKeys` |
| DELETE | `/public-keys/{publicKeyId}` | — | ✅ `DeletePublicKey` |

### Firewall
| Method | Path | Body | TUI |
|---|---|---|---|
| GET | `/firewall` | — | ✅ `ListFirewalls` |
| POST | `/firewall` | `{name*}` | ✅ `CreateFirewall` |
| GET | `/firewall/{firewallId}` | — | ✅ `GetFirewall` |
| DELETE | `/firewall/{firewallId}` | — | ✅ `DeleteFirewall` |
| POST | `/firewall/{firewallId}/activate/{id}` | — | ✅ `AttachFirewall` |
| POST | `/firewall/{firewallId}/deactivate/{id}` | — | ✅ `DetachFirewall` |
| POST | `/firewall/{firewallId}/rules` | rule body (below) | ✅ `CreateFirewallRule` |
| PUT | `/firewall/{firewallId}/rules/{ruleId}` | rule body (below) | ✅ `UpdateFirewallRule` (`e`) |
| DELETE | `/firewall/{firewallId}/rules/{ruleId}` | — | ✅ `DeleteFirewallRule` |
| POST | `/firewall/{firewallId}/sync/{id}` | — | ✅ `SyncFirewall` (`S`) |

**Firewall rule body** (POST/PUT `/rules`):
```jsonc
{
  "protocol": "TCP",      // enum: TCP UDP ICMP GRE any ESP AH ICMPv6 SSH HTTP HTTPS MySQL PostgreSQL
  "port": "443",          // single port or range "80-443"
  "source": "any",        // enum: any | custom
  "source_detail": "351.15.24.0/24"  // CIDR when source = custom
}
```

> The rule form accepts loose input (`tcp`, `anywhere`, `ipv4`, …);
> `normalizeFirewallRule` maps it onto these enums before the request goes out.

### Docker Manager
| Method | Path | Body | TUI |
|---|---|---|---|
| GET | `/virtual-machines/{id}/docker` | — | ✅ `ListDockerProjects` |
| POST | `/virtual-machines/{id}/docker` | `{project_name*, content* (compose YAML), environment}` | ✅ `CreateDockerProject` (`c`) |
| GET | `/virtual-machines/{id}/docker/{projectName}` | — | ✅ `GetDockerProject` |
| GET | `/virtual-machines/{id}/docker/{projectName}/containers` | — | ✅ `ListDockerContainers` |
| GET | `/virtual-machines/{id}/docker/{projectName}/logs` | — | ✅ `GetDockerLogs` |
| POST | `/virtual-machines/{id}/docker/{projectName}/start` | — | ✅ `StartDockerProject` |
| POST | `/virtual-machines/{id}/docker/{projectName}/stop` | — | ✅ `StopDockerProject` |
| POST | `/virtual-machines/{id}/docker/{projectName}/restart` | — | ✅ `RestartDockerProject` |
| POST | `/virtual-machines/{id}/docker/{projectName}/update` | — | ✅ `UpdateDockerProject` |
| DELETE | `/virtual-machines/{id}/docker/{projectName}/down` | — | ✅ `DownDockerProject` |

### OS Templates / Data centers
| Method | Path | TUI |
|---|---|---|
| GET | `/templates` | ✅ `ListTemplates` |
| GET | `/templates/{templateId}` | 🔌 `GetTemplate` |
| GET | `/data-centers` | ✅ `ListDataCenters` |

### Post-install scripts
| Method | Path | Body | TUI |
|---|---|---|---|
| GET | `/post-install-scripts` | — | ✅ `ListPostInstallScripts` |
| POST | `/post-install-scripts` | `{name*, content*}` | ✅ `CreatePostInstallScript` (`n`) |
| GET | `/post-install-scripts/{postInstallScriptId}` | — | 🔌 `GetPostInstallScript` |
| PUT | `/post-install-scripts/{postInstallScriptId}` | `{name*, content*}` | ✅ `UpdatePostInstallScript` (`e`) |
| DELETE | `/post-install-scripts/{postInstallScriptId}` | — | ✅ `DeletePostInstallScript` (`d`) |

> Script content is read from a local file path at save time; editing without
> giving a path keeps the stored content.

### Malware scanner — Monarx
| Method | Path | Note | TUI |
|---|---|---|---|
| GET | `/virtual-machines/{id}/monarx` | Scan metrics (404 ⇒ agent not installed) | ✅ `GetMonarx` |
| POST | `/virtual-machines/{id}/monarx` | Install Monarx agent | ✅ `InstallMonarx` (`i`) |
| DELETE | `/virtual-machines/{id}/monarx` | Uninstall | ✅ `UninstallMonarx` (`u`) |

---

## Billing

All paths prefixed `/api/billing/v1`.

| Method | Path | Summary | TUI |
|---|---|---|---|
| GET | `/subscriptions` | List subscriptions | ✅ `ListSubscriptions` |
| PATCH | `/subscriptions/{subscriptionId}/auto-renewal/enable` | Enable auto-renew | ✅ `EnableAutoRenewal` |
| DELETE | `/subscriptions/{subscriptionId}/auto-renewal/disable` | Disable auto-renew | ✅ `DisableAutoRenewal` |
| GET | `/payment-methods` | List payment methods | ✅ `ListPaymentMethods` |
| POST | `/payment-methods/{paymentMethodId}` | Set default | ✅ `SetDefaultPaymentMethod` (`m`) |
| DELETE | `/payment-methods/{paymentMethodId}` | Delete | ✅ `DeletePaymentMethod` (`D`) |
| GET | `/catalog` | Catalog item list (plans/prices — drives the purchase wizard) | ✅ `ListCatalog` (`C`) |

---

## DNS — `/api/dns/v1`

Reached with `z` from the domain list or a domain's detail screen.

| Method | Path | Body | TUI |
|---|---|---|---|
| GET | `/zones/{domain}` | — | ✅ `GetDNSRecords` |
| PUT | `/zones/{domain}` | `{overwrite, zone*: [{name*, type*, ttl, records*}]}` | 🔌 `UpdateDNSRecords` |
| DELETE | `/zones/{domain}` | `{filters*: [{name*, type*}]}` | ✅ `DeleteDNSRecords` (`d`) |
| POST | `/zones/{domain}/reset` | — | ✅ `ResetDNS` (`x`) |
| POST | `/zones/{domain}/validate` | same as PUT | 🔌 `ValidateDNSRecords` |
| GET | `/snapshots/{domain}` | — | ✅ `ListDNSSnapshots` (`s`) |
| GET | `/snapshots/{domain}/{snapshotId}` | — | ⛔ |
| POST | `/snapshots/{domain}/{snapshotId}/restore` | — | ✅ `RestoreDNSSnapshot` (`r`) |

> Records are grouped by name+type: deleting a row deletes **every** value under
> that name/type pair, which is what the confirmation prompt says.

---

## Domains — `/api/domains/v1`

Reached with `D` from the list screen.

| Method | Path | Body | TUI |
|---|---|---|---|
| GET | `/portfolio` | — | ✅ `ListDomains` |
| POST | `/portfolio` | Purchase a domain | ⛔ |
| GET | `/portfolio/{domain}` | — | ✅ `GetDomain` (`enter`) |
| PUT | `/portfolio/{domain}/domain-lock` | — | ✅ `EnableDomainLock` (`l`) |
| DELETE | `/portfolio/{domain}/domain-lock` | — | ✅ `DisableDomainLock` (`l`) |
| PUT | `/portfolio/{domain}/privacy-protection` | — | ✅ `EnableDomainPrivacy` (`p`) |
| DELETE | `/portfolio/{domain}/privacy-protection` | — | ✅ `DisableDomainPrivacy` (`p`) |
| PUT | `/portfolio/{domain}/nameservers` | `{ns1*, ns2*, ns3, ns4}` | 🔌 `UpdateDomainNameservers` |
| POST | `/availability` | `{domain*, tlds*, with_alternatives}` | ✅ `CheckDomainAvailability` (`c`) |

> The availability check queries a fixed TLD set
> (`com net org io dev co`) with alternatives enabled.

---

## Other categories (not in TUI scope)

Full surface, for reference / future expansion.

### Domains: Forwarding / WHOIS — `/api/domains/v1`
- **Forwarding**: `POST /forwarding`, `GET|DELETE /forwarding/{domain}`
- **WHOIS**: `GET|POST /whois`, `GET|DELETE /whois/{whoisId}`, `GET /whois/{whoisId}/usage`

### Hosting — `/api/hosting/v1`
- **Websites**: `GET|POST /websites`
- **Databases**: list/create/delete, `change-password`, `repair`, `phpmyadmin-link`
- **WordPress**: install, list installations
- **NodeJS**: builds list / from-archive / logs
- **Domains**: parked domains, subdomains, free subdomain, verify-ownership
- **Orders**: `GET /orders` · **Datacenters**: `GET /datacenters`

### Reach (email marketing) — `/api/reach/v1`
- Contacts, contact groups, profiles, segments + segment contacts

### Ecommerce — `/api/ecommerce/v1/stores` · Horizons — `/api/horizons/v1/websites` · Domain Access Verifier — `/api/v2/direct/verifications/active`

---

## Correctness notes (implemented)

1. **Firewall rule enums** — `normalizeFirewallRule` (in `client_vps.go`) now maps
   loose TUI input to the spec enums before POST/PUT: `tcp→TCP`, `udp→UDP`,
   `icmp→ICMP`, …; `anywhere→any`, `ipv4/ipv6→custom`. Prompt labels updated.
2. **Firewall rule update** — `PUT /firewall/{id}/rules/{ruleId}` is wired
   (`e` in the rules screen).
3. **Firewall sync** — `POST /firewall/{id}/sync/{vmId}` is wired (`S` in the
   rules screen, when opened from a VM).
4. **Pagination** — `listPaged` walks `?page=N` until a short page; applied to
   VMs, public keys, firewalls, subscriptions, payment methods, actions,
   post-install scripts, catalog and domains.
5. **Mutations are ordered before their reload** — `mutateThen` runs the write,
   then the refetch, and skips the refetch entirely on failure. Batching the two
   (the earlier behaviour) let the refetch win the race and redisplay the row
   that had just been deleted.
6. **Purchase is never retried** — see [Safety note](#safety-note--purchasing).

## Safety note — purchasing

`POST /virtual-machines` **spends real money** on the account's default payment
method. Two guards:

- The purchase wizard (`C` on the list) ends in an explicit confirmation that
  names the plan, price, template and data center before the call goes out.
- `PurchaseVM` uses `doOnce`, so a `429`, a `5xx`, or a dropped connection
  surfaces as an error instead of being retried into a second order.

---

*Spec source: `https://raw.githubusercontent.com/hostinger/api/main/openapi.json`
(v0.19.1). Regenerate this table when the spec version changes.*
