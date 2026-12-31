# ap515-webui

A custom web UI for managing an Aruba AP515 (Instant) access point at
`https://10.8.0.141:4343` (`swarm.cgi`) — live status, desired-vs-actual
drift, and one-click apply of SSID/RADIUS/radio changes.
It is a single Go binary (standard library only) with an embedded
vanilla-JS frontend: no build step for the UI, no external dependencies.

> Unofficial homelab tool. Not affiliated with Aruba or HPE.

UI screenshots: TBD.

## Features

- **Live status** („Übersicht"): parsed `show network` / `show running-config`
  from the AP, plus raw output.
- **Drift view** („Drift"): desired configuration vs. what the AP actually runs.
- **SSID / RADIUS / ARM editor** („Konfiguration") with a server-rendered
  Instant CLI preview („CLI-Vorschau (Platzhalter, keine Secrets)") —
  secrets appear only as placeholders such as `__AP515_RADIUS_SECRET__`
  or `__AP515_PSK_<i>__`.
- **One-click apply** („Anwenden"): renders the CLI, substitutes secrets
  server-side from the environment, pushes via `swarm.cgi`, then verifies
  the ESSIDs actually came up. Every apply is recorded in the history („Verlauf").
- **Clients view** („Clients"): `show clients list`, parsed into a table
  with signal bars, raw text below.
- **Raw commands** („Rohbefehle"): a fixed allowlist only
  (`show network`, `show running-config`, `show version`, `show clients list`).
- **Live updates**: Server-Sent Events (`/api/events`) with a polling
  fallback if the SSE stream drops.
- **Mock mode**: a full demo with synthetic AP data — no AP needed.
- **Optional API token**: bearer token via `AP515_TOKEN` as defense-in-depth
  behind the reverse proxy.

## Quickstart (mock demo, no AP needed)

```sh
nix build
# or
go build -o ap515-webui ./cmd/ap515-webui
```

With the Go build:

```sh
AP515_MOCK=1 AP515_STATE_DIR=./state ./ap515-webui
```

With the Nix build, use `./result/bin/ap515-webui` instead. Alternatives:
`AP515_MOCK=1 nix run` or `just run`.

Then open <http://127.0.0.1:8915>.

## Real mode

All configuration is via environment variables:

| Variable | Default | Meaning |
|----------|---------|---------|
| `AP515_LISTEN` | `127.0.0.1:8915` | Listen address (loopback by default) |
| `AP515_AP_URL` | `https://10.8.0.141:4343` | AP management URL (`swarm.cgi`) |
| `AP515_AP_USER` | `admin` | AP login user |
| `AP515_MOCK` | `0` | `1` = demo mode without an AP |
| `AP515_TOKEN` | _(empty)_ | Optional bearer token; empty disables it |
| `AP515_STATE_DIR` | `.` | Directory for desired config + apply history |
| `AP515_TIMEOUT` | `20s` | Timeout for AP requests |
| `AP515_ADMIN_PASSWORD` | _(secret)_ | AP admin password |
| `AP515_RADIUS_SECRET` | _(secret)_ | RADIUS shared secret |
| `AP515_PSK_<i>` | _(secret)_ | WPA passphrase for SSID index *i* |

Secrets are **only** read from the environment — never stored on disk and
never returned to the browser. The CLI preview and API responses contain
placeholders only; substitution happens server-side right before pushing
to the AP. See `examples/ap515-webui.env.example` for a template
(`chmod 0600`).

For production deployment (systemd service + Caddy reverse proxy with
ldap-guard in front), see [docs/deployment.md](docs/deployment.md) and
[`contrib/`](contrib/) (`ap515-webui.service`, `Caddyfile.example`).

## Relationship to the homelab Nix module

In the homelab NixOS configuration, `lucy.services.ap515` is the
declarative source of truth for this AP: desired SSIDs, RADIUS, and radio
settings are declared in Nix and reconciled onto the AP every 30 minutes.

This WebUI is the interactive/manual counterpart for ad-hoc changes — it
pushes the same Instant CLI the Nix module generates. Note the interplay:
a manual change made here will show up as drift and be re-asserted back
to the Nix-declared state by the next reconciliation (within ~30 min),
unless you also update the Nix configuration.

## API & development

- HTTP API summary: [docs/api.md](docs/api.md)
- Development (`just test`, `just smoke`, `nix fmt`): [docs/development.md](docs/development.md)

## Security

See [SECURITY.md](SECURITY.md) for details. In short:

- Binds loopback (`127.0.0.1:8915`) by default; production setups put
  Caddy + ldap-guard in front for TLS and authentication — never bind LAN directly.
- Secrets only via environment variables; never persisted, never sent to
  the browser (predicate-style checks like "PSK set on server" instead).
- CLI preview and responses use placeholders; output is redacted before returning.
- Raw `show` commands are allowlisted — no arbitrary CLI execution.
- Optional `AP515_TOKEN` bearer auth as defense-in-depth behind the proxy.

## License

MIT — see [LICENSE](LICENSE).
