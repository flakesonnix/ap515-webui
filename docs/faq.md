# FAQ

## Does this replace the homelab Nix module `lucy.services.ap515`?

No. On `mireo`, the Nix-declared configuration remains the source of truth.
`ap515-apply` reconciles the AP against that desired state every 30 minutes,
so ad-hoc WebUI changes will be overwritten (and show up as drift) at the
next reconciliation.

Use the WebUI for inspection, CLI preview/dry-run, and ad-hoc tests. To make
a change last, fold it back into Nix (`data/hosts/mireo/services.nix` in the
dotfiles repo) and deploy. See also
[deployment.md](deployment.md#7-homelab-note-running-next-to-the-declarative-applier).

## Which APs and firmware versions are supported?

The design target is the Aruba Instant AP515 at `10.8.0.141`
(`https://10.8.0.141:4343/swarm.cgi`). Firmware 8.13 was observed in the
field (8.13.3.0 on the backup unit). The `sid` parser accepts both the 8.13
`<data name="sid" pn="true">…</data>` form and the older `<sid>…</sid>` form.

Other Instant APs likely expose a similar `swarm.cgi` interface, but they
are untested — AP model, firmware parsing, and CLI output may differ.

## Can I manage multiple APs with one instance?

No. Each instance manages exactly one AP via a single `AP515_AP_URL`.

As a workaround, run multiple instances with different listen ports
(`AP515_LISTEN`), state directories (`AP515_STATE_DIR`), and env files
(each pointing at a different `AP515_AP_URL`).

## Does the server speak HTTPS in the browser?

No. The server itself is plain HTTP bound to loopback
(`127.0.0.1:8915` by default). Terminate TLS at Caddy in front of it, as
described in [deployment.md](deployment.md).

The optional `AP515_TOKEN` bearer token is not TLS: it adds an auth check,
but it does not encrypt traffic. Always put the authenticated,
TLS-terminating reverse proxy in front — never bind the server to a LAN
address directly.

## Can I see or edit the PSK / RADIUS secret in the UI?

No, by design ([ADR-0002](adr/0002-secrets-never-in-desired-config.md)).
The UI and API only show whether a secret is set — a "gesetzt" (set) flag —
never its value. The CLI preview uses placeholders such as
`__AP515_RADIUS_SECRET__` and `__AP515_PSK_<i>__`, substituted server-side
from the environment (`AP515_RADIUS_SECRET`, `AP515_PSK_<i>`) at apply time.

## Does it run on ARM64 / a Raspberry Pi?

Yes. The Nix flake exposes an `aarch64-linux` package
(`nix build .#packages.aarch64-linux.ap515-webui`), and the Go binary is a
portable, dependency-free static build (there is also a `linux/arm64`
release asset).

## Does it run on Windows or macOS?

The binary builds cross-platform: the release matrix ships `darwin/amd64`
and `darwin/arm64` builds (plus the Linux ones), and the pure-Go standard
library code also builds with a plain `go build` on Windows, although
Windows is not a shipped release/Nix target. The systemd deployment parts
are Linux-only. Mock mode (`AP515_MOCK=1`, no AP needed) works anywhere.

## Why Go — why not Rust or Node?

See [ADR-0001](adr/0001-go-stdlib-only.md). Go standard library only means
one static binary with the UI embedded, zero module dependencies, no
crates/npm supply chain, fully offline builds — a good fit for a small LAN
appliance sidecar. Rust (axum) and Node/TypeScript were considered and
rejected for v1 on build/supply-chain weight, not on merit.
