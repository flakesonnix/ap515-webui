# Deployment

`ap515-webui` is a single static Go binary (pure standard library, no
runtime dependencies, no bundled frontend build step — the UI is embedded).
Deployment consists of building that binary, installing it under a hardened
`systemd` unit bound to loopback, and putting a TLS-terminating,
authenticated reverse proxy (Caddy + ldap-guard) in front of it.

```
browser ──HTTPS──▶ Caddy (+ ldap-guard forward_auth, TLS)
                        │
                        │ plain HTTP, loopback only
                        ▼
                   ap515-webui  127.0.0.1:8915
                        │
                        │ HTTPS to the AP management API only
                        ▼
                   Aruba AP515  (e.g. https://10.8.0.141:4343)
```

## 1. Build options

### 1a. Nix (recommended)

```sh
nix build            # or: nix build .#ap515-webui
./result/bin/ap515-webui --help   # binary at result/bin/ap515-webui
```

The package (`pkgs/ap515-webui.nix`) runs `go vet ./...` and
`go test ./...` in its `checkPhase`, so a failing test fails the build.
The binary is built with `CGO_ENABLED=0`, `-trimpath`, and the package
version stamped in via `-ldflags`. The real store path is printed by
`nix build --print-out-paths` (or readlink `result`) and is what you put
in `ExecStart=` for a Nix-based install (see §2).

### 1b. Go build from the devShell

```sh
nix develop          # provides go, just, nodejs, alejandra
go build -o ap515-webui ./cmd/ap515-webui
# equivalently: just build
```

### 1c. `just package`

```sh
just package         # wraps `nix build .#default`, verifies result/bin/ap515-webui is executable
```

All three produce the same single binary; pick one and install it as in §2.

## 2. Install

Copy the binary to a stable location, install the unit and the
environment file, lock the env file down, then enable the service:

```sh
# 1. Binary — either copy it, or reference the Nix store path directly:
sudo install -Dm0755 ./result/bin/ap515-webui /usr/local/bin/ap515-webui
#    …or skip the copy and point ExecStart at the store path instead:
#    ExecStart=/nix/store/<hash>-ap515-webui-0.1.0/bin/ap515-webui
#    (for a manual/user-profile run without systemd, ~/.nix-profile/bin
#     or ./result/bin/ap515-webui work just as well)

# 2. Unit and env file
sudo cp contrib/ap515-webui.service /etc/systemd/system/ap515-webui.service
sudo cp examples/ap515-webui.env.example /etc/ap515-webui.env

# 3. Edit both before first start:
#    - ExecStart= in the unit (store path vs. /usr/local/bin/…)
#    - secrets and AP address in /etc/ap515-webui.env (see §3)
sudoedit /etc/ap515-webui.env
sudoedit /etc/systemd/system/ap515-webui.service

# 4. The env file holds WLAN/RADIUS secrets — root-only:
sudo chown root:root /etc/ap515-webui.env
sudo chmod 0600 /etc/ap515-webui.env

# 5. Enable and start
sudo systemctl daemon-reload
sudo systemctl enable --now ap515-webui

# 6. Smoke-check on loopback
curl -fsS http://127.0.0.1:8915/healthz
systemctl status ap515-webui
journalctl -u ap515-webui -f
```

Do not depend on the `./result` symlink for a long-lived install — it is
moved/deleted by the next build or `just clean`. Either copy the binary
to `/usr/local/bin/` or reference the immutable `/nix/store/…` path in
`ExecStart=` (the latter is what makes rollback in §6 trivial).

## 3. Configuration: env file and state directory

Configuration is by environment variables only. For the full list of
variables, defaults, and which ones are secrets, see the
environment-variable table in the [README](../README.md). The template
`examples/ap515-webui.env.example` is the starting point — copy it to
`/etc/ap515-webui.env`, fill in the real values, and never commit the
edited file. At minimum set:

- `AP515_AP_URL` / `AP515_AP_USER` — address of the AP's management API
  (default `https://10.8.0.141:4343`, user `admin`).
- `AP515_MOCK=0` for real operation (leave `1` only for demo/offline use).
- Secrets: `AP515_ADMIN_PASSWORD`, `AP515_RADIUS_SECRET`, and any
  `AP515_PSK_<index>` per SSID. These are read from the environment at
  call time and are never stored in the state directory or returned by
  the API.

> **Why `0600 root:root` works with `DynamicUser=yes`:** systemd reads
> `EnvironmentFile=` as root *before* dropping privileges to the
> dynamic user, so a root-owned, `0600` env file is both required
> (secrets) and sufficient (the service user never needs to read it).
> Never make it group- or world-readable.

### State directory

The shipped unit sets:

```ini
StateDirectory=ap515-webui
Environment=AP515_STATE_DIR=%S/ap515-webui
```

For a system service `%S` resolves to `/var/lib`, so state lives in
`/var/lib/ap515-webui/` (created by systemd, owned by the dynamic user).
It holds two files, both written `0600` (directory `0700`):

- `desired.json` — last desired configuration applied via the WebUI.
  By design it contains placeholders/flags only, no secrets.
- `history.jsonl` — append-only, one JSON action entry per line.

**Backup = copy the state directory** (plus the env file, stored
separately):

```sh
sudo systemctl stop ap515-webui
sudo cp -a /var/lib/ap515-webui /root/ap515-webui-backup-$(date +%F)
sudo systemctl start ap515-webui
```

To restore, stop the service, copy the directory back, and start again.
Take a backup before every upgrade (§6).

## 4. Front door: loopback + Caddy + ldap-guard

The server defaults to `127.0.0.1:8915` (`AP515_LISTEN`) and speaks
plain HTTP — it does not terminate TLS.

> **Do not bind the server to a LAN or WAN address directly**
> (no `0.0.0.0:8915`, no LAN IP). Exposure is always via the reverse
> proxy on the same host.

`contrib/Caddyfile.example` ships two variants of the Caddy vhost:

1. **Plain** — trusted LAN/Tailscale only; network reachability is the
   trust boundary.
2. **LDAP guard (recommended)** — the whole vhost is gated by homelab
   ldap-guard via Caddy `forward_auth`, following the homelab netwatch
   pattern (`guard.home.arpa:9091`, `uri /auth`; adapt host/port/URI and
   any `copy_headers` to your ldap-guard). Uncomment this variant in
   production.

Details that matter:

- **TLS:** replace `ap515.home.arpa` with your name; for internal names
  configure Caddy TLS explicitly (`tls internal` or cert/key paths).
- **SSE:** `GET /api/events` is a long-lived Server-Sent Events stream.
  The example gives it a dedicated `handle /api/events` block with
  `flush_interval -1` so Caddy does not buffer events. Keep that block
  (and the `flush_interval -1`) in whichever variant/handle proxies it.
- **Auth scope:** the homelab pattern guards the whole vhost, so static
  assets and `/healthz` sit behind auth too. If your monitoring needs
  unauthenticated `/healthz`, narrow the `forward_auth` to `/api/*`
  instead — that deviates from the homelab default.

### Optional second layer: `AP515_TOKEN`

Empty (the default) disables token auth — acceptable only behind the
trusted, authenticated proxy above. Setting `AP515_TOKEN` adds a
defense-in-depth bearer check in the server itself: clients present it
as `X-AP515-Token: …` or `Authorization: Bearer …`. The frontend prompts
for the token on demand and keeps it only in `sessionStorage` (never
`localStorage`, cookies, or logs; it is gone when the tab closes). Set
it in `/etc/ap515-webui.env` and restart; it complements, but does not
replace, TLS + ldap-guard in front.

## 5. Egress restriction (firewall / `IPAddressAllow`)

The shipped unit already restricts the service at the cgroup/BPF level:

```ini
IPAddressDeny=any
IPAddressAllow=localhost
IPAddressAllow=10.8.0.141/32   # AP management only — adjust
```

Everything is denied except loopback (the Caddy proxy hop) and the AP's
management address. Adjust the `/32` line to match the host in
`AP515_AP_URL` if your AP lives elsewhere; do not broaden it to a subnet
without need. The service has no business reaching the internet, cloud
metadata endpoints, or other LAN hosts.

At the host firewall, additionally: expose only the Caddy vhost port
(443/80) as intended, and **do not open 8915** — it is loopback-only by
design and needs no firewall rule at all.

## 6. Update and rollback

The state format (`desired.json` / `history.jsonl`) is stable and
additive across versions: new fields may appear, existing ones are not
removed or repurposed, so an older binary can normally still read a
state directory written by a newer one. Still, back up state (§3)
before upgrading.

**Plain binary install** — replace and restart:

```sh
sudo install -Dm0755 ./ap515-webui /usr/local/bin/ap515-webui   # new build
sudo systemctl restart ap515-webui
curl -fsS http://127.0.0.1:8915/healthz
```

Rollback: reinstall the previous binary over `/usr/local/bin/ap515-webui`
(keep a copy of the old one before overwriting) and restart.

**Nix install** — store paths are immutable and coexist side-by-side,
so rollback is a one-line `ExecStart=` change:

```sh
nix build                      # new version appears at a new store path
nix build --print-out-paths    # note the new /nix/store/… path
sudoedit /etc/systemd/system/ap515-webui.service   # ExecStart=<new store path>/bin/ap515-webui
sudo systemctl daemon-reload && sudo systemctl restart ap515-webui
```

To roll back, point `ExecStart=` back at the previous store path,
`daemon-reload`, and restart. Do not garbage-collect the old store
path until the new version has been verified in production.

## 7. Homelab note: running next to the declarative applier

On **mireo**, this WebUI would run *next to* the declarative
`lucy.services.ap515` setup, not instead of it. The declarative side's
`ap515-apply` reconciles the AP against the Nix-declared desired state
every 30 minutes.

Consequently, changes made in the WebUI are **ad-hoc**: they take effect
immediately, but the next 30-minute reconciliation re-asserts the Nix
desired state and will drift/revert them. A WebUI change only becomes
permanent once the same change is folded back into the Nix
configuration in dotfiles and deployed. Treat the WebUI as a
diagnostics/preview tool (and emergency manual override) in that
topology, and avoid running a WebUI apply simultaneously with a
declarative reconciliation.
