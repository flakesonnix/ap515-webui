# Aruba Instant Web API (`swarm.cgi`)

This document describes the unofficial Aruba Instant web API as used by
this project. It is **not** a vendor-supported API. The behaviour below
was reverse-engineered / observed from the homelab declarative
`ap515-apply` shell service (`modules/nixos/ap515.nix` in the homelab
repo) and from firmware 8.13 behaviour, and may change between firmware
releases without notice.

## Endpoint

All operations go to a single CGI endpoint on the access point:

```
https://<ap>:4343/swarm.cgi
```

- The AP serves a **self-signed certificate**. The shell service used
  `curl -k`; the Go client uses `InsecureSkipVerify` — the equivalent
  of `curl -k`.
- Because certificate verification is disabled, this endpoint must only
  be used on the **LAN management network**, never over untrusted
  networks or the internet.
- Every operation is selected by an `opcode` parameter (see below).
  Most requests also carry `ip=127.0.0.1` and `refresh=false`. The
  `ip` value is the literal loopback string observed in the shell
  service, not the AP's own IP address.

## Operations

### Login

```
POST https://<ap>:4343/swarm.cgi
Content-Type: application/x-www-form-urlencoded

opcode=login&user=<user>&passwd=<passwd>&ip=127.0.0.1&refresh=false
```

On success the response body contains a session id (`sid`), in one of
two shapes depending on firmware:

- Firmware 8.13:
  `<data name="sid" pn="true">...</data>`
- Older firmware:
  `<sid>...</sid>`

The client must parse **both** forms. A failed login (wrong password)
does not necessarily produce an HTTP error; it yields an **empty sid**
or a `<re></re>` element with no session id. Login success is therefore
determined by extracting a non-empty sid from the body, not by HTTP
status alone. The returned `sid` authenticates all subsequent
operations and should be treated as a credential (see
[Security](#security)).

### Config (apply Instant CLI text)

```
POST https://<ap>:4343/swarm.cgi
Content-Type: multipart/form-data

opcode=config
sid=<sid>
ip=127.0.0.1
refresh=false
nocache=<rand>
cmd=<file upload, filename "config.txt">
```

- The `cmd` file field (filename `config.txt`) carries Instant CLI
  text, exactly as it would be entered on the Instant CLI. This project
  generates that text with its renderer (see
  [Instant CLI semantics](#instant-cli-semantics-implemented-by-the-renderer)).
- `nocache=<rand>` is a random cache-busting value.
- Errors are detected from the **response body**, not the HTTP status:
  a body containing `<error>` or `Invalid Session` means the apply
  failed. `Invalid Session` indicates the `sid` is no longer valid
  (e.g. expired), so the caller should log in again before retrying.

### Show

```
GET https://<ap>:4343/swarm.cgi?opcode=show&cmd=<show ...>&sid=<sid>&ip=127.0.0.1&refresh=false&nocache=<rand>
```

Returns plain text output for the requested `show` command. Used by
this project for:

- **Verify after apply**: the APPLY path checks that each configured
  ESSID appears as a substring in the `show network` output.
- **Status page**: `show network` and `show running-config`.

Note the `sid` travels in the query string for `show`; it is still a
secret and must not be logged (see [Security](#security)).

### Logout

```
POST https://<ap>:4343/swarm.cgi
Content-Type: application/x-www-form-urlencoded

opcode=logout&sid=<sid>&ip=127.0.0.1
```

Ends the session. The client should log out when it is done with a
session.

### Parameter summary

| Parameter   | Used by            | Meaning                                          |
|-------------|--------------------|--------------------------------------------------|
| `opcode`    | all                | `login`, `config`, `show`, or `logout`           |
| `sid`       | config/show/logout | Session id returned by login                     |
| `user`      | login              | AP username                                      |
| `passwd`    | login              | AP password (POST body only)                     |
| `ip`        | all                | Literal `127.0.0.1`                              |
| `refresh`   | login/config/show  | `false`                                          |
| `nocache`   | config/show        | Random cache-busting value                       |
| `cmd`       | config, show       | Uploaded CLI file (config) / show command (show) |

## Transport quirk: connection reset (RST)

The AP closes responses with a **TCP RST instead of a FIN**. Clients
therefore see a connection-reset error while reading the response body
even when the response is complete — the shell service saw this as
curl exit code 56 ("Failure receiving network data").

The shell implementation ignored that exit code and judged the
operation by the response **body**. The Go client mirrors this in its
tolerant body reader (`readBodyTolerant`): if reading fails but the
body collected so far is non-empty, the body is used as the result and
the read error is discarded. Conversely, an error with an empty body
is a real failure.

Practical consequences:

- Do not treat a reset error after a non-empty body as failure.
- Judge login/config success from body content (non-empty sid; absence
  of `<error>` / `Invalid Session`), not from transport status alone.

## Instant CLI semantics implemented by the renderer

The renderer emits Instant CLI text for the `config` opcode. The
following semantics were observed from the shell service / firmware
and are implemented by this project's renderer:

### Auth server

- Emitted as an `auth-server` block.
- Includes `no radsec` (RadSec is disabled for this profile).
- The shared-secret/key line uses a **placeholder** value rather than a
  real credential, matching the declarative shell service's behaviour;
  the actual RADIUS secret is not carried in the generated CLI text.

### SSID profiles

- Emitted as `ssid-profile` blocks.
- Enterprise security uses **`opmode wpa2-aes`** (802.1X against an
  auth-server profile); PSK security uses **`opmode wpa2-psk-aes`**
  (no auth server).
- **Quoting rule**: values (names, ESSIDs, passphrases) matching
  `^[A-Za-z0-9_.-]+$` are emitted bare; anything else is emitted
  quoted. This avoids CLI parse errors on names containing spaces or
  special characters.

### ARM (radio resource management)

- ARM settings live in an `arm` ... `exit` block, and are only valid
  **inside** that context.
- The input/configuration name is `band-steering`, but the CLI line
  inside the `arm...exit` block (and the form seen in
  `show running-config`) is **`band-steering-mode`**. The renderer
  emits `band-steering-mode`; status parsing must likewise only
  interpret `band-steering-mode` within an `arm...exit` context.

### Channel widths (`wide-bands`)

- `wide-bands` accepts `all`, `none`, or a comma-separated list of
  allowed widths (csv).
- Gating: **80 MHz is only available on 5 GHz / 6 GHz bands** (never
  on 2.4 GHz), and **160 MHz is only available when 80 MHz is also
  allowed**. The renderer enforces these constraints rather than
  emitting widths the band cannot use.

### Transmit power

- `tx-power 127` is a **sentinel meaning "unrestricted"** (no power
  cap), not a literal power of 127 dBm. The renderer uses it to
  represent an unrestricted setting.

## Security

- TLS certificate verification is disabled (`curl -k` /
  `InsecureSkipVerify`) because the AP uses a self-signed certificate.
  Only use this API on the trusted LAN management network.
- Credentials (AP username/password, and any keys/PSKs in generated
  CLI text) exist only in:
  - POST bodies sent to the AP over that LAN connection, and
  - environment variables on the server running this project.
- **Never log request or response bodies**, and never log URLs: bodies
  contain credentials/PSKs, and `show` URLs contain the `sid`, which is
  credential-equivalent. Apply redaction to anything that could reach
  logs (errors, debug output, status/diagnostic dumps).
- The `sid` is a bearer credential for the session: handle and dispose
  of it like a password, and log out when the session ends.
