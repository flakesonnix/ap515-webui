# ADR 0002 — Secrets Never in Desired Config

## Status

Accepted, 2026-12-31

## Context

In the homelab Nix deployment, `lucy.services.ap515` keeps secrets out of the
Nix store via placeholders (`__AP515_RADIUS_SECRET__`, `__AP515_PSK_<i>__`)
substituted from systemd credentials at apply time.

The WebUI, by contrast, persists the desired config to disk
(`desired.json`) and serves it to the browser. A naive secret field on
`DesiredConfig` would therefore persist WLAN (PSK) and RADIUS secrets to
disk and leak them to the browser/API surface.

## Decision

`DesiredConfig` carries **no secret values**. For PSK SSIDs it carries only
`passphraseSet bool`, indicating whether a passphrase is configured in the
server environment.

Real secrets live solely in the server process environment:

- `AP515_ADMIN_PASSWORD`
- `AP515_RADIUS_SECRET`
- `AP515_PSK_<i>`

These are substituted in-memory during Apply. A missing secret fails Apply
before any network/device action, with an error naming only the index
(e.g. the PSK index) — never the value.

Supporting invariants:

- `Render()` output always contains placeholders, never secret values.
- `ParseRunningConfig` ignores `key`/`wpa-passphrase` values read back from
  the device.
- All logs, errors, and CLI `show` output pass through
  `Redact`/`RedactSecrets`.
- State files are written `0600` as defense-in-depth (not as the primary
  control).

## Consequences

### Positive

- The browser can edit and display everything except secret values; for a
  PSK passphrase it shows only the "gesetzt" (set) state.
- Rotating secrets is an environment change plus restart/re-apply — no
  desired-config edit, and nothing secret ever touches disk.
- The CLI trust boundary (local operator vs. browser user) is documented in
  `ARCHITECTURE`/`SECURITY`.

### Negative / Accepted

- Secrets cannot be rotated from the UI; an env change and restart/re-apply
  are required.
- The running config cannot be round-tripped through `DesiredConfig` with
  secret values intact; `passphraseSet` is the only signal.

### Rejected alternatives

- **Encrypted-at-rest secret store:** rejected for now due to key-management
  complexity for a single-host appliance.
- **Browser-supplied secrets per apply:** rejected — risks landing in disk
  state or browser history. Left open for future discussion if the threat
  model changes.
