% ap515-webui(1)
% ap515-webui 0.1.0
% ap515-webui manual

<!--
Build to ROFF man page with pandoc:
  pandoc -s -t man docs/ap515-webui.1.md -o ap515-webui.1
Install (optional):
  install -Dm0644 ap515-webui.1 /usr/share/man/man1/ap515-webui.1
-->

# NAME

ap515-webui - custom web UI for an Aruba AP515 (Instant) access point

# SYNOPSIS

**ap515-webui** [*OPTIONS*]

**ap515-webui** **-once** [*OPTIONS*]

**ap515-webui** **-version**

# DESCRIPTION

**ap515-webui** is a single-binary (Go, standard library only) custom
web UI for managing an Aruba AP515 running Aruba Instant. The frontend
is embedded in the binary (no separate frontend build step) and served
by the same process that talks to the access point.

In real mode it talks to the AP management API at
`https://<ap>:4343/swarm.cgi` (the `swarm.cgi` web API: session login,
then CLI `show` / config commands), by default
`https://10.8.0.141:4343`. From there it provides:

- Live status parsed from `show network` and `show running-config`,
  plus the raw output.
- A drift view comparing the desired configuration stored by the WebUI
  against what the AP actually runs.
- An editor for SSID, RADIUS, and radio/ARM settings with a
  server-rendered Instant CLI preview. Secrets appear in the preview
  only as placeholders (for example `__AP515_RADIUS_SECRET__` or
  `__AP515_PSK_<i>__`).
- One-click apply: the rendered CLI has its secret placeholders
  substituted server-side from the environment, is pushed via
  `swarm.cgi`, and the result is verified by checking that the ESSIDs
  actually came up. Every apply is recorded in the history.
- A clients view parsed from `show clients list`.
- Raw commands restricted to a fixed allowlist only:
  `show network`, `show running-config`, `show version`, and
  `show clients list`. There is no arbitrary CLI execution.
- Live updates over Server-Sent Events (`/api/events`), with a polling
  fallback if the SSE stream drops.

Secrets (AP admin password, RADIUS shared secret, and per-SSID PSKs)
are read only from the process environment (for example a systemd
`EnvironmentFile=` or systemd credentials) at call time. They are
never stored in the state directory, never returned to the browser,
and are redacted from API output; the UI and CLI preview only carry
placeholders.

**Mock mode** (`-mock` / `AP515_MOCK=1`) serves the full UI backed by
an in-memory mock AP client with synthetic data, starting from the
stored desired configuration if present. No AP is needed; this is the
demo/offline mode.

The server speaks plain HTTP and binds loopback (`127.0.0.1:8915`) by
default. It does not terminate TLS: production deployments put an
authenticated reverse proxy (Caddy + ldap-guard) in front of it and
must not bind it to a LAN/WAN address directly.

Unofficial homelab tool. Not affiliated with Aruba or HPE.

# OPTIONS

Configuration comes from the environment first; command-line flags
override it, because each flag's default is the value derived from
the environment (see ENVIRONMENT). Flags use Go `flag` syntax
(`-flag`, `-flag=value`, `-flag value`); boolean flags may be given
as `-mock` or `-mock=true`.

**-listen** *addr*
:   Listen address for the HTTP server. Default: value of
    `AP515_LISTEN`, or `127.0.0.1:8915` (loopback only).

**-ap-url** *url*
:   Base URL of the AP management API (`swarm.cgi`; a trailing
    `/swarm.cgi` is accepted, otherwise it is appended). Default:
    value of `AP515_AP_URL`, or `https://10.8.0.141:4343`.

**-ap-user** *user*
:   AP administrator login user. Default: value of `AP515_AP_USER`,
    or `admin`.

**-state-dir** *dir*
:   Directory holding `desired.json` and `history.jsonl`
    (see FILES). Default: value of `AP515_STATE_DIR`, or `.`
    (the current directory).

**-token** *token*
:   Optional API bearer token; empty disables token auth. Default:
    value of `AP515_TOKEN`, or empty. This is a secret: prefer
    `AP515_TOKEN` from the environment over passing it here, since a
    flag value is visible in the process list and shell history.
    Only safe behind a trusted reverse proxy when empty.

**-mock**
:   Use the in-memory mock AP client (demo mode, no AP needed).
    Default: value of `AP515_MOCK`, or `false`.

**-timeout** *duration*
:   Per-request timeout for AP requests, as a Go duration
    (for example `20s`, `500ms`). Default: value of `AP515_TIMEOUT`,
    or `20s`.

**-once**
:   Run a single status check instead of serving: fetch
    `show network` and `show running-config` once, print one JSON
    object to stdout (`reachable`, `mock`, `apUrl`, `checkedAt`,
    `error`, `showNetwork`, `network`, `running`; secrets redacted),
    and exit. Exit status is 0 if the AP was reachable and both
    commands succeeded, 1 otherwise. Has no environment-variable
    equivalent; default `false`.

**-version**
:   Print `ap515-webui <version>` and exit with status 0.
    Has no environment-variable equivalent; default `false`.

# ENVIRONMENT

All variables are read by `config.FromEnv` / `Secrets` in
`internal/config/config.go`. Unset or empty string variables fall
back to the defaults shown. Variables marked **secret** must be kept
in a `0600` root-only env file (see EXAMPLES) and never committed,
logged, or pasted into bug reports.

**AP515_LISTEN**=*addr*
:   Default listen address. Default `127.0.0.1:8915`.

**AP515_AP_URL**=*url*
:   AP management base URL. Default `https://10.8.0.141:4343`.

**AP515_AP_USER**=*user*
:   AP login user. Default `admin`.

**AP515_MOCK**=*bool*
:   `1`, `true`, `yes`, or `on` (case-insensitive) enables mock mode;
    anything else leaves it disabled. Default `0` (disabled).

**AP515_TOKEN**=*token* [**secret**]
:   Optional API bearer token. Default empty = token auth disabled.

**AP515_STATE_DIR**=*dir*
:   State directory (see FILES). Default `.` (current directory).

**AP515_TIMEOUT**=*duration*
:   Per-request AP timeout: a Go duration such as `20s`, or a bare
    integer meaning seconds. Invalid or non-positive values fall
    back to the default `20s`.

**AP515_ADMIN_PASSWORD**=*password* [**secret**]
:   AP administrator password used to log in to `swarm.cgi`.
    Default empty.

**AP515_RADIUS_SECRET**=*secret* [**secret**]
:   RADIUS shared secret substituted into applied configuration.
    Default empty.

**AP515_PSK_<i>**=*passphrase* [**secret**]
:   WPA passphrase for the SSID at index `i`, for `i` = 0..15
    (for example `AP515_PSK_0`, `AP515_PSK_1`). Only non-empty
    values are loaded. Default empty for every index.

# FILES

**<state-dir>/desired.json**
:   Last desired configuration saved via the WebUI, as indented JSON.
    Written atomically (temp file in the same directory, then rename)
    with mode `0600`; the state directory is created with mode `0700`
    if needed. By design it contains placeholders and flags only —
    no secrets — but is still kept owner-only as defense in depth.
    Default location `./desired.json`; under the shipped systemd unit
    (`StateDirectory=ap515-webui`,
    `Environment=AP515_STATE_DIR=%S/ap515-webui`) it is
    `/var/lib/ap515-webui/desired.json`.

**<state-dir>/history.jsonl**
:   Append-only apply/action history, one JSON object per line
    (time, action, ok, message, ESSIDs), created with mode `0600`
    (directory `0700`). Default location `./history.jsonl`; under the
    shipped systemd unit, `/var/lib/ap515-webui/history.jsonl`.

Backing up means copying the state directory (plus the env file,
stored separately). See `docs/deployment.md`.

# EXIT STATUS

**0**
:   With `-once`: the AP was reachable and both `show network` and
    `show running-config` succeeded. With `-version`: version
    printed. In server mode, clean shutdown on `SIGINT`/`SIGTERM`.

**1**
:   With `-once`: the AP was unreachable or either show command
    failed (`reachable` is `false` in the JSON output, and `error`
    holds the first, redacted, error). In server mode: a fatal error
    before or during serving (for example the listen address is
    already in use) causes exit status 1 after logging the error.

**2**
:   Invalid command-line flags (Go `flag` package usage error).

# EXAMPLES

Mock demo (no AP needed):

```sh
AP515_MOCK=1 AP515_STATE_DIR=./state ap515-webui
# equivalently: ap515-webui -mock -state-dir ./state
# then open http://127.0.0.1:8915
```

Real, systemd-managed operation via an env file (see
`contrib/ap515-webui.service` and `examples/ap515-webui.env.example`):

```sh
sudo cp examples/ap515-webui.env.example /etc/ap515-webui.env
sudo chown root:root /etc/ap515-webui.env
sudo chmod 0600 /etc/ap515-webui.env   # holds WLAN/RADIUS secrets
sudoedit /etc/ap515-webui.env         # set AP515_ADMIN_PASSWORD,
                                      # AP515_RADIUS_SECRET,
                                      # AP515_PSK_<i>, AP515_AP_URL, ...
sudo cp contrib/ap515-webui.service /etc/systemd/system/ap515-webui.service
sudoedit /etc/systemd/system/ap515-webui.service   # fix ExecStart= path
sudo systemctl daemon-reload
sudo systemctl enable --now ap515-webui
curl -fsS http://127.0.0.1:8915/healthz
```

systemd reads `EnvironmentFile=/etc/ap515-webui.env` as root before
dropping privileges, so `0600 root:root` is both required and
sufficient. The unit sets the state directory to
`/var/lib/ap515-webui`; put Caddy + ldap-guard in front (see
`docs/deployment.md`) rather than binding LAN directly.

One-shot reachability diagnostic:

```sh
ap515-webui -once
echo "exit=$?"        # 0 = reachable, 1 = unreachable
# with a non-default AP and/or credentials from the environment:
ap515-webui -once -ap-url https://10.8.0.141:4343 -ap-user admin
```

# SEE ALSO

`README.md`, `docs/api.md`, `docs/deployment.md`,
`docs/instant-api.md`

# BUGS

Report bugs in the project repository's issue tracker. Never paste
secrets into an issue: no values of `AP515_ADMIN_PASSWORD`,
`AP515_RADIUS_SECRET`, `AP515_PSK_<i>`, or `AP515_TOKEN`, and no
unredacted env file, config dumps, or logs. Describe the symptom and
include redacted `-once` JSON output and relevant log lines only.
