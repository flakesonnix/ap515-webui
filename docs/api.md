# AP515 Web UI — HTTP API

Base URL: **same origin** as the served UI (no path prefix). All endpoints
return JSON (`Content-Type: application/json`), except `GET /api/events`
(Server-Sent Events, see below) and the static UI itself.

## Authentication

If the server is started with `AP515_TOKEN` set, every `/api/*` request must
carry the token in one of these headers:

```http
X-AP515-Token: <token>
Authorization: Bearer <token>
```

Missing or wrong token → `401` with `{"error":"unauthorized"}`.
`/healthz` and the static UI are always open. If `AP515_TOKEN` is unset,
`/api/*` is unauthenticated (only safe behind a trusted reverse proxy).

## Errors

Error responses use a single shape:

```json
{"error": "human-readable message"}
```

| Code | Meaning |
|------|---------|
| `400` | Invalid JSON body, or unsupported command (`/api/show`) |
| `401` | Missing/invalid token (see above) |
| `422` | Validation failure. Messages are prefixed with the field path (e.g. `radiusServer.port: must be in 1..65535, got 0`) and multiple failures are joined into one string |
| `500` | Store failure (reading/writing persisted state) |
| `502` | AP failure (login, push, or `show` execution). Messages are secret-redacted before being returned |

Exception: `GET /api/status` always returns `200` — an unreachable AP is
reported in the body (`reachable:false` + `error`), not as an HTTP error.

## Endpoints

| Method & path | Purpose |
|---|---|
| `GET /healthz` | Liveness/readiness probe |
| `GET /api/status` | AP reachability, parsed network/running state, desired-vs-running drift |
| `GET /api/config` | Stored desired config (or the built-in default) |
| `PUT /api/config` | Validate and store a desired config |
| `POST /api/render` | Render CLI for a config, without applying it |
| `POST /api/apply` | Push a config to the AP; on success it also becomes the stored desired config |
| `GET /api/history?limit=n` | Recent action history (newest first) |
| `POST /api/show` | Run one allowlisted `show` command on the AP |
| `GET /api/events` | SSE stream of config/apply events |

### `GET /healthz`

Unauthenticated. Response `200`:

```json
{"ok": true, "mock": false, "version": "0.1.0"}
```

`mock` is `true` when the server runs against the in-process mock AP
(`AP515_MOCK=1`) instead of a real device.

### `GET /api/status`

Always `200`. Response:

```json
{
  "reachable": true,
  "mock": false,
  "apUrl": "https://10.8.0.141:4343",
  "checkedAt": "2026-12-31T12:00:00Z",
  "error": "",
  "network": [
    {"essid": "nix2twink", "profile": "", "radioBand": "5GHz", "clients": 3}
  ],
  "running": {
    "radiusServer": {"name": "…", "host": "…", "port": 1812, "acctPort": 1813, "timeout": 5, "retryCount": 3},
    "ssids": [ { "…": "same field set as DesiredConfig ssids[] entries" } ],
    "radio": { "…": "same field set as DesiredConfig radio" },
    "hasRadio": true
  },
  "desired": { "…": "DesiredConfig (see schema below)" },
  "drift": ["radiusServer.host: desired \"10.8.0.37\", AP \"10.8.0.1\""],
  "showNetwork": "…raw, secret-redacted `show network` output…"
}
```

- `reachable` is `true` only if both `show network` and
  `show running-config` succeeded. When the AP is offline: `reachable:false`,
  `error` holds the (redacted) failure, `network` is `[]`, `running` is the
  empty config, `drift` is `null`, and the HTTP status is still `200`.
- `network[]` is parsed best-effort from `show network`; `profile` is
  normally `""` (firmware layouts vary too much to parse reliably).
- `running.radiusServer` is `null` when no RADIUS server was parsed;
  `running.hasRadio` is `false` when no ARM/radio block was parsed.
- `drift` is a list of human-readable desired-vs-running differences
  (empty when in sync). It is only computed when `show running-config`
  succeeded.
- `desired` is the stored desired config, or the built-in default when
  none is stored yet.
- `checkedAt` is RFC 3339 UTC.

### `GET /api/config`

Response `200`: `{"desired": <DesiredConfig>, "stored": <bool>}`.
`stored` is `false` when nothing has been saved yet (in that case
`desired` is the built-in default).

### `PUT /api/config`

Request body: a full `DesiredConfig` (schema below). Validates first
(`422` on any rule violation, nothing is stored), then persists it.
On success: `{"desired": <the saved config>}`. Appends a `config.save`
history entry and broadcasts a `{"type":"config"}` SSE event.
An empty/malformed body is `400` (unlike `/render` and `/apply`, the body
is required here).

### `POST /api/render`

Renders the ArubaOS CLI for a config **without contacting the AP**.
Response `200`: `{"cli": "<CLI text>"}`.

The body is optional (see “`{}` semantics” under Examples):

- empty body, `{}`, or no body → renders the stored desired config
  (built-in default if none stored)
- a non-empty `DesiredConfig` object → renders that config as-is
  (it is a full replacement, **not** a patch/merge)

Invalid JSON → `400`; validation failure → `422`.

The rendered CLI contains placeholders, never real secrets:
`__AP515_RADIUS_SECRET__` and, for encrypted SSIDs with
`passphraseSet:true`, `__AP515_PSK_<index>__` (index = position in
`ssids[]`). Real values are substituted server-side only when applying.

### `POST /api/apply`

Same optional-body semantics as `/render`. Logins to the AP, uploads the
rendered CLI (with real secrets substituted server-side), then verifies
with `show network`. Response `200` on success:

```json
{
  "ok": true,
  "message": "configuration applied and verified",
  "cli": "…CLI actually sent, placeholders only…",
  "showNetwork": "…post-apply `show network` output (redacted)…"
}
```

On success the applied config also becomes the stored desired config,
a history entry is appended, and an `applied` SSE event is broadcast.

On AP failure: `502` with the redacted error as `{"error": …}` — but the
failure is **still appended to history** and still broadcast as an
`applied` event with `"ok":false`. Validation failure (`422`) and invalid
JSON (`400`) happen before any AP contact and are not recorded as applies.

### `GET /api/history?limit=n`

`limit` defaults to `100`, is clamped to `1..1000` (values `>1000` become
`1000`; unparsable or `<1` fall back to `100`). Response `200`:

```json
{
  "entries": [
    {"time": "2026-12-31T12:00:00Z", "action": "apply", "ok": true,
     "message": "…", "essids": ["nix2twink", "AP-solut Vodka"]}
  ]
}
```

`action` is e.g. `apply` or `config.save`; `essids` may be omitted when
empty. Entries are newest first. Store read failure → `500`.

### `POST /api/show`

Request: `{"cmd": "<command>"}`. Only this allowlist is accepted
(after trimming whitespace); anything else → `400`:

- `show network`
- `show running-config`
- `show version`
- `show clients list`

Response `200`: `{"output": "<raw, secret-redacted AP output>"}`.
AP execution failure → `502` (redacted).

### `GET /api/events` (SSE)

`Content-Type: text/event-stream`, token-guarded like all `/api/*`.
Stream of `data:` lines, each a JSON object:

| Event | Payload |
|---|---|
| on connect | `{"type":"hello"}` |
| desired config saved (`PUT /api/config`) | `{"type":"config"}` |
| apply finished (success or AP failure) | `{"type":"applied","ok":<bool>,"message":"…"}` |

Keepalive: a `: ping` comment line is sent every 25 s so proxies do not
close the idle connection. There is no replay/backfill — events emitted
before you connect are not resent.

## DesiredConfig schema

Top level: `{"radiusServer": {…}, "ssids": […], "radio": {…}}`.
Secrets are **not** part of this schema (no passwords/keys ever travel
in, or are stored in, JSON — see placeholders above).

### `radiusServer`

| Field | Type | Rules |
|---|---|---|
| `name` | string | required, ≤ 63 chars, no `"` or control characters |
| `host` | string | valid IPv4 address |
| `port` | int | 1..65535 |
| `acctPort` | int | 1..65535 |
| `timeout` | int | 1..30 |
| `retryCount` | int | 0..10 |

### `ssids[]` (1..16 entries)

| Field | Type | Rules |
|---|---|---|
| `profile` | string | required, ≤ 63 chars, no `"`/control chars, unique |
| `essid` | string | required, ≤ 32 bytes, no `"`/control chars, unique |
| `enable` | bool | |
| `type` | string | enum: `"enterprise"` \| `"encrypted"` |
| `authServer` | string | required for `enterprise` (must name a RADIUS server); must be empty/`""` for `encrypted` |
| `passphraseSet` | bool | flag only: `true` renders a `__AP515_PSK_<index>__` placeholder for `encrypted` SSIDs; the PSK itself is never sent in JSON |
| `rfBand` | string | enum: `"all"` \| `"a"` \| `"g"` |
| `dot11k` | bool | |
| `dot11v` | bool | |
| `dot11r` | bool | |
| `mdid` | int | when `dot11r` is `true`: 1..65535 |

### `radio`

| Field | Type | Rules |
|---|---|---|
| `gChannels` | int[] | optional; each 1..14, unique. Omitted/`null` = unset (auto) |
| `aChannels` | int[] | optional; each 32..233, unique. Omitted/`null` = unset (auto) |
| `wideBands` | string[] | each enum: `"24ghz"` \| `"5ghz"` \| `"6ghz"`, unique |
| `support80mhz` | bool | note lowercase `mhz` in JSON |
| `support160mhz` | bool | requires `support80mhz:true` |
| `bandSteering` | string | enum: `"disable"` \| `"prefer-5ghz"` \| `"force-5ghz"` \| `"prefer-higher-band"` \| `"force-6ghz"` \| `"balance-bands"` |
| `airTimeFairness` | string | enum: `"default-access"` \| `"fair-access"` \| `"preferred-access"` |
| `minTxPower` | int | 0..127, and ≤ `maxTxPower` |
| `maxTxPower` | int | 0..127 |
| `clientAware` | bool | |
| `scanning` | bool | |

Validation collects **all** problems and returns them in one `422`
message, each prefixed with its field path (e.g.
`ssids[1].type: must be one of "enterprise" or "encrypted", got "open"`).

## Examples

Using `http://127.0.0.1:8915` as `$BASE` and, if auth is enabled,
`$TOKEN`:

```bash
BASE=http://127.0.0.1:8915
AUTH=(-H "X-AP515-Token: $TOKEN")   # omit when AP515_TOKEN is unset

# Status (always 200; check .reachable in the body)
curl -s "${AUTH[@]}" "$BASE/api/status"

# Render the stored/default config — {} semantics below
curl -s "${AUTH[@]}" -X POST -H 'Content-Type: application/json' \
  -d '{}' "$BASE/api/render"

# Apply the stored/default config
curl -s "${AUTH[@]}" -X POST -H 'Content-Type: application/json' \
  -d '{}' "$BASE/api/apply"

# Explicit config instead (full DesiredConfig, not a patch)
curl -s "${AUTH[@]}" -X POST -H 'Content-Type: application/json' \
  -d @desired.json "$BASE/api/render"
```

**`{}` semantics for `/render` and `/apply`:** the body is optional.
An empty body or `{}` means “use the stored desired config (or the
built-in default if none is stored)”. Any non-empty JSON object is
taken as a complete `DesiredConfig` — it is **not** merged with the
stored config, so a partial object will typically fail validation
with `422`.

## Mock mode

With `AP515_MOCK=1` the server talks to an in-process mock AP instead of
real hardware (`"mock":true` in `/healthz` and `/api/status`). The mock
generates canned `show …` output from its held config and applies by
recording state — no network traffic to an AP occurs.

Mock-only error strings such as `mock: login failed`,
`mock: AP rejected the configuration push`, or verification failures
appear **only when a test harness puts the mock into a failure mode**;
they are not errors a real AP produces. In production (real AP client)
the same endpoints surface genuine AP/network errors instead, always
secret-redacted.
