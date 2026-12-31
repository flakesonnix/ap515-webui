# Architecture: ap515-webui

`ap515-webui` is a single-binary Go web UI for managing one Aruba AP515
(via its `swarm.cgi` HTTPS API on `:4343`). The browser SPA is embedded in
the binary, all secret material is supplied via the environment at runtime
and never persisted, and the desired configuration is kept as plain JSON on
disk so it can be previewed, diffed against the running configuration, and
applied idempotently.

## Component diagram

```
                         JSON  /api/*                       HTTPS :4343  swarm.cgi
  +------------------+ ------------------> +----------------------+ ----------------+--------------+
  |  Browser SPA     |                       |  Go server           |   opcode=login |  RealClient  |
  |  (embedded,      |   SSE  /api/events    |  internal/server     |   opcode=config|              |
  |   /static/js     | ------------------>   |  handlers, Hub (SSE),|   opcode=show  |  AP515       |
  |   modules)       | <------------------   |  token auth          |   opcode=logout|              |
  +------------------+   status/history/     +----------+-----------+                +--------------+
        ^  static /static/*, index.html                 |                              ^
        |                               APClient        |                              |
        |                                interface      v                              |
        |                               +-------------------+      (Show / Apply)        |
        |                               |  APClient         | ---------------------------+
        |                               |  Show, Apply      |              |
        |                               +---------+---------+              |
        |                                         |                        |
        |                        +----------------v----------------+   +---+------------+
        |                        |  Store (internal/store)         |   |  MockClient    |
        +---- embedded FS -------|  desired.json / history.jsonl   |   |  (in-memory,   |
             internal/webui      |  mode 0600, dir 0700            |   |   same iface)  |
                                 +---------------------------------+   +----------------+
        Config: environment (AP515_*), flags override env defaults
        Secrets: environment only, read at call time (internal/config)
```

Data flow summary:

- Browser SPA --JSON `/api/*` (+ SSE `/api/events`)--> Go server
  (`internal/server`).
- Go server --> `APClient` interface --> `RealClient`
  (`swarm.cgi`, HTTPS `:4343`) **or** `MockClient` (in-memory).
- Go server --> `Store` (`desired.json` / `history.jsonl`, `0600`).
- Go server <-- `Config` from env (non-secret settings + token).
- Browser <-- embedded static UI from `internal/webui` (`embed.FS`).

## Package map

| Path | Role |
|---|---|
| `cmd/ap515-webui` | Entry point (`main.go`): env-derived flag defaults (`-listen`, `-ap-url`, `-ap-user`, `-state-dir`, `-token`, `-mock`, `-timeout`, `-version`), one-shot `-once` status mode (print JSON, exit non-zero on error), `SIGINT`/`SIGTERM` graceful shutdown, client selection (`RealClient` vs `MockClient`). |
| `internal/ap515` | Domain core. `model.go`: `DesiredConfig`, `SSID` (`PassphraseSet bool` only — no secret values), `RadiusServer`, `Radio`, `Secrets`, `DefaultDesired()`. `render.go`: desired config -> AP CLI text with secret placeholders (`__AP515_PSK_<i>__`, `__AP515_RADIUS_SECRET__`). `validate.go`: structural/range validation. `parse.go`: tolerant parsers for `show network` / `show running-config`. `status.go`: running-config parsing + drift diff vs desired. `client.go`: `APClient` interface (`Show`, `Apply`), `RealClient` (`swarm.cgi` login/config/show/logout, placeholder substitution, ESSID verification). `mock.go`: `MockClient` (see equivalence contract below). `redact.go`: `Redact` / `RedactSecrets` scrubbing. |
| `internal/config` | `Config.FromEnv()` (`AP515_LISTEN`, `AP515_AP_URL`, `AP515_AP_USER`, `AP515_MOCK`, `AP515_TOKEN`, `AP515_STATE_DIR`, `AP515_TIMEOUT`) and `Config.Secrets()` (`AP515_ADMIN_PASSWORD`, `AP515_RADIUS_SECRET`, `AP515_PSK_<i>`, read from env at call time). |
| `internal/store` | Persistence in `<state-dir>`: `desired.json` (last saved `DesiredConfig`, atomic write) and `history.jsonl` (one apply/history entry per line). Files `0600`, directory `0700`, as defense in depth. |
| `internal/server` | HTTP handlers (`server.go`: `/healthz`, static UI, `/api/status`, `/api/config` GET/PUT, `/api/render`, `/api/apply`, `/api/history`, `/api/show`, `/api/events`), SSE fan-out (`hub.go`), token auth (`auth.go`: `RequireToken`, empty token = no auth, for use behind a trusted reverse proxy). |
| `internal/webui` | `webfs.go`: `//go:embed all:web` -> `FS` (sub-FS rooted at `web/`), passed to `server.New`. |
| `internal/webui/web` | Embedded SPA assets: `index.html`, `app.css`, `favicon.svg`, `manifest.webmanifest`. JS modules under `js/`: `api.js`, `app.js`, `apply.js`, `charts.js`, `clients.js`, `dashboard.js`, `drift.js`, `editor.js`, `forms.js`, `history.js`, `preview.js`, `raw.js`, `router.js`, `sse.js`, `state.js`, `token.js`, `util.js`. Served at `/static/js/*.js`. |

## Flows

### Status poll

1. SPA polls `GET /api/status` (or SSE nudges a refresh).
2. Server calls `APClient.Show` twice: `show network` and
   `show running-config`.
3. Parsers (`ParseShowNetwork`, `ParseRunningConfig`) turn the CLI text
   into structured status.
4. Drift diff compares parsed running config against stored desired
   config.
5. Server returns JSON: reachability, mock flag, AP URL, check time,
   error string (redacted), raw `show network` text, parsed SSIDs,
   parsed running config, and drift.

### Apply

1. SPA posts the desired config to `POST /api/apply`.
2. Server validates (`validate.go`); invalid input is rejected before
   any AP traffic.
3. `Render` produces CLI text containing placeholders only
   (`__AP515_PSK_<i>__`, `__AP515_RADIUS_SECRET__`).
4. `RealClient.Apply` substitutes real secrets in memory only, then
   talks to the AP: `swarm.cgi` login (`opcode=login`) -> config upload
   (`opcode=config`, multipart form, CLI in the `cmd`/`config.txt` file
   part) -> logout.
5. Verification: the server re-runs `show network` and checks every
   desired ESSID appears in the output; failure is reported, not
   silently accepted.
6. On success the server appends a history entry (`history.jsonl`) and
   broadcasts an SSE event via the Hub so other tabs refresh.
   The returned CLI keeps placeholders intact; `show network` output is
   redacted before it leaves the server.

### Editor flow

1. Editing the form and saving sends `PUT /api/config` with the desired
   config JSON.
2. Server validates and stores it (`desired.json`, `0600`). No secret
   values are accepted or stored — only `passphraseSet: bool`.
3. Live preview sends the in-progress config to `POST /api/render`.
4. The render response is placeholders-only CLI text: safe to display
   in the browser and to log, because no secret has been substituted
   (substitution happens only inside the apply path, step 4 above).

## Secret handling invariants

1. **Secrets never live in `DesiredConfig` JSON.** An SSID records only
   `passphraseSet: bool`. `Secrets` (`AdminPassword`, `RadiusSecret`,
   `PSKs`) is a separate in-memory-only struct with no JSON
   serialization to clients.
2. **Secrets never enter Nix, the store, the browser, or logs.**
   They come from the environment at call time
   (`internal/config.Secrets()`: systemd `EnvironmentFile` /
   credentials in deployment) — not from the Nix store, not from
   `desired.json`/`history.jsonl`, not from API responses, and not from
   log lines (errors identify an SSID by index, never by value).
3. **Substitution happens at apply time only, in memory.**
   `Render` emits placeholders; only `RealClient.Apply` replaces them
   with real values, immediately before the multipart upload, and the
   substituted string is never persisted or returned.
4. **`Redact` / `RedactSecrets` are defense in depth.** `Show` output,
   apply results, and error strings pass through redaction by known
   secret value and by CLI marker pattern, so a firmware reply that
   echoes a secret cannot leak it to the API, the browser, or logs.
5. **The running-config parser ignores secret values.** Lines carrying
   `key` / `wpa-passphrase` values are skipped rather than captured,
   so parsed status/drift structures never contain secret material
   even before redaction runs.

## Why Go stdlib-only

- **Single static binary.** One `go build` produces a self-contained
  executable; the UI is embedded with `embed.FS`, so there are no
  external assets, no CDN, and it works fully offline on the LAN.
- **No npm / crates / module fetches.** The Go module graph is empty
  (stdlib only, `go 1.24`), and the SPA is hand-written ES modules —
  no bundler, no `node_modules`, nothing to fetch at build time.
- **Trivial Nix build.** A stdlib-only Go build is a fixed,
  network-free derivation, easy to package and cache.
- **Fast tests.** `net/http/httptest`-based fake `swarm.cgi` servers
  and the in-memory `MockClient` give cheap, deterministic tests with
  no hardware in the loop.

Tradeoffs accepted for v1:

- **Login per `Show` call — no session cache.** Every `Show`/`Apply`
  performs login -> work -> logout against `swarm.cgi`. This keeps the
  client stateless and simple, at the cost of extra round trips.
  (Also note: the AP RSTs keep-alive connections after the body, so
  response reads tolerate trailing errors.)
- **Tolerant best-effort parsers.** Firmware text varies between
  versions (e.g. `<data name="sid">` vs `<sid>` login replies), so
  parsing is regex/keyword based and forgiving rather than strict.
  Unrecognized lines degrade to partial status, not a hard failure.
- **SSE token header limitation, with polling fallback.** The browser
  `EventSource` API cannot set an `Authorization` header, so SSE
  connections cannot use the same header-token mechanism as the JSON
  API. The UI therefore treats SSE as a best-effort refresh signal
  and falls back to polling `/api/status` when the event stream is
  unavailable or unauthorized.

## MockClient equivalence contract

`MockClient` implements the same `APClient` interface as `RealClient`
(`Show(ctx, cmd, sec)` / `Apply(ctx, cfg, sec)`) and is selected with
`AP515_MOCK=1` / `-mock`. The contract:

- **Same interface, same result shapes.** `Apply` returns the same
  `ApplyResult` (placeholder CLI, redacted show text, message) and
  performs the same secret-presence checks, so server code cannot
  tell which client is behind the interface.
- **Synthesized firmware text.** `Show` generates `show network`,
  `show running-config`, and client-list output from the mock's
  in-memory state (`State()` / `Reset(cfg)`), in the same text formats
  the real parsers consume — exercising the real parse/drift/render
  pipeline instead of bypassing it.
- **State transition on apply.** A successful `Apply` replaces the
  mock's state with the applied config, so a subsequent status check
  shows zero drift — mirroring a real AP converging to desired state.
- **`FailMode` for tests.** Setting `MockClient.FailMode` to
  `"login"`, `"config"`, or `"verify"` makes the corresponding stage
  fail, letting tests cover error paths (auth failure, rejected
  config, missing ESSID after apply) deterministically.
- **No network, no secrets.** The mock never dials the AP and never
  needs real credentials, which is what makes the full server testable
  (and the demo runnable) without hardware.

## Known limits / future work

- **Session caching.** Cache the `swarm.cgi` session (`sid`) across
  `Show` calls instead of login-per-call; requires care with session
  expiry and concurrent use.
- **Structured client parsing server-side.** Client/association data
  is currently passed through as text and parsed best-effort in the
  browser; a structured server-side parser would make drift/status
  output more reliable across firmware versions.
- **Multi-AP support.** The server targets exactly one AP
  (`AP515_AP_URL`, one `APClient`, one desired config). Managing a
  fleet would need per-AP identity, per-AP state/history, and
  fan-out apply/reporting.
