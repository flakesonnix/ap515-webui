# Security Policy

## Supported versions

| Version | Supported |
| ------- | --------- |
| 0.1.x   | Yes       |
| Others  | Best-effort |

Security fixes are applied to the latest 0.1.x release. Older versions and
unreleased development state may receive fixes on a best-effort basis, but
upgrading to the current 0.1.x release is recommended.

## Reporting a vulnerability

Do **not** open a public issue for a vulnerability or for leaked/compromised
secrets. Public issues make exploitation and credential abuse easier for
everyone else.

Report privately instead:

1. Preferred: GitHub Private Vulnerability Reporting on this repository
   (the **Security** tab → **Advisories** → "Report a vulnerability"), or
2. Contact the maintainer via their GitHub profile (**flakesonnix**).

Do not include real secrets (AP admin password, RADIUS shared secret, PSKs,
tokens) in a report. Redact them; describe impact and reproduction using
placeholder values instead.

Acknowledgement is best-effort — this is a small homelab-oriented project,
not a product with an SLA. Reports are handled under coordinated disclosure:
please do not publicly disclose details until a fix is available or the
maintainer agrees otherwise.

Useful report details: affected version/commit, deployment shape (bind
address, reverse proxy, auth in front), steps to reproduce, observed impact,
and redacted logs or responses.

## Threat model

This tool is powerful by design. Manage it accordingly.

- **Full WLAN trust.** ap515-webui can read and push AP configuration,
  including the RADIUS server settings and PSK-backed SSIDs. Anyone who can
  operate it — or read its environment file — effectively controls WLAN
  trust: they can point clients at a rogue RADIUS server, change PSKs, or
  reconfigure SSIDs. Treat the **server host and its env file as
  high-value assets**, equivalent to the AP admin credential itself.

- **Default deployment: loopback behind a trusted proxy.** The service
  binds to loopback (`127.0.0.1:8915`) by default and does not terminate
  TLS or authenticate users itself. The intended pattern is a local
  reverse proxy in front of it — Caddy terminating TLS plus LDAP auth via
  ldap-guard `forward_auth` (the homelab pattern; see
  `contrib/Caddyfile.example`). The proxy is the trust boundary; the
  loopback listener assumes only local processes and that proxy can reach
  it.

- **Optional `AP515_TOKEN` is defense in depth only.** When set, callers
  must present a bearer token. It adds a second barrier if the proxy is
  misconfigured or bypassed, but it is **not** a substitute for proxy
  authentication and TLS: it provides no user identity, no TLS encryption
  of its own, and is a single shared secret. Keep proxy auth/TLS on; use
  the token in addition, not instead.

- **Secret-handling invariants.** The code is built around these rules;
  reports that break them are security bugs:

  - Secrets live in the environment only: `AP515_ADMIN_PASSWORD`,
    `AP515_RADIUS_SECRET`, `AP515_PSK_<i>`, and `AP515_TOKEN` (via a
    systemd `EnvironmentFile` or systemd credentials). They are read at
    call time via `Config.Secrets()` and are never stored in the state
    directory or returned by the API.
  - Rendered configuration contains placeholders only
    (`__AP515_RADIUS_SECRET__`, `__AP515_PSK_<i>__`), never real values.
  - Real values are substituted **in memory, at apply time**, immediately
    before the config is sent to the AP, and are not persisted.
  - API responses, error messages, logs, and history/UI output pass
    through redaction (`RedactSecrets`) so a real AP echoing `key <value>`
    or a passphrase cannot leak secrets into the UI or logs.
  - The state directory holds no secret values by design (desired config
    is placeholders/flags only). State files are written `0600` and the
    directory `0700` as defense in depth.
  - The AP-output parser ignores secret values: it skips the RADIUS
    `key` line entirely and records only *that* a `wpa-passphrase` is set,
    never its value.

- **AP client TLS (`InsecureSkipVerify`).** The client talks to the AP's
  LAN management interface on `:4343`, which presents a self-signed
  certificate, so certificate verification is currently skipped — the same
  trust level as the previous shell implementation's `curl -k`. This is a
  known limitation, not an oversight: on a hostile or mis-segmented LAN
  management network, a man-in-the-middle could impersonate the AP and
  capture the admin login or pushed configuration. Mitigations today:
  keep AP management on a trusted/segmented network and restrict egress
  with `IPAddressAllow` (below). Pinning/verifying the AP certificate
  (fingerprint pin or a real CA) is future work.

- **Systemd hardening.** Run the shipped unit (`contrib/ap515-webui.service`)
  as a baseline and adjust the AP address:

  ```ini
  [Service]
  DynamicUser=yes
  EnvironmentFile=-/etc/ap515-webui.env
  Environment=AP515_STATE_DIR=%S/ap515-webui
  StateDirectory=ap515-webui
  ProtectSystem=strict
  ProtectHome=yes
  PrivateTmp=yes
  NoNewPrivileges=yes
  IPAddressDeny=any
  IPAddressAllow=localhost
  IPAddressAllow=10.8.0.141/32   # AP management only — adjust to your AP
  UMask=0077
  ```

  `DynamicUser` + `ProtectSystem=strict` limit what a compromised process
  can touch, `IPAddressAllow` limits network egress to loopback, the proxy,
  and the AP only, and `UMask=0077` keeps created files private. Note
  systemd reads the `EnvironmentFile` as root before dropping privileges,
  so the env file must be `root:root`, mode `0600`.

## Operator checklist

- [ ] Env file is `0600`, owned by `root:root` (e.g.
      `/etc/ap515-webui.env`) and never world-readable, committed to git,
      or copied into tickets/logs.
- [ ] Service binds loopback only; it is **not** exposed directly on a
      LAN or the internet. Front it with Caddy + ldap-guard (TLS + LDAP
      auth), per `contrib/Caddyfile.example`.
- [ ] On any shared network, keep proxy authentication on and set
      `AP515_TOKEN` as an additional barrier.
- [ ] If the env file (or a host holding it) may have leaked, **rotate
      everything it contained**: AP admin password, RADIUS shared secret,
      and every PSK (`AP515_PSK_<i>`), then update the AP and the env file.
      Rotating only the token is not sufficient.
- [ ] Back up the state directory securely (encrypted, access-controlled).
      It holds no secrets by design, but it does reveal topology/config
      chosen and action history.
- [ ] Restrict egress (`IPAddressAllow`) so the service can reach only
      loopback, the proxy, and the AP management address.

## Out of scope

- **Compromised server host or env file.** If an attacker already controls
  the host running ap515-webui or can read its environment file, the game
  is over by design: that position is equivalent to AP admin. No in-tool
  control can defend against it; host hardening, disk/key protection, and
  rotation (above) are the operator's responsibility.
- **Physical access to the AP.** Console/reset-button access, factory
  reset, and firmware-level attacks on the AP itself are out of scope.
