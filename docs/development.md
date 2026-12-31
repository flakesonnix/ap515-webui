# Development Guide

Contributor guide for `ap515-webui` — a stdlib-only Go web UI for managing an
Aruba AP515 (Instant) access point. The AP is only touched through a narrow
client interface, so almost all development happens against the in-memory
mock.

## Prerequisites

Pick one:

- **Nix (recommended):** `nix develop` enters the flake `devShell` with
  everything needed: `go`, `just`, `nodejs`, and `alejandra`.
- **Plain Go 1.24+** (see `go.mod`): the module has **no third-party
  dependencies** — standard library only — so after the toolchain is present,
  `go test ./...` works fully offline. `just` and Node.js are optional
  conveniences (Node is only used for a syntax check in `just lint`; it is
  skipped gracefully when absent).

## Commands

All tasks are `just` recipes (`just --list` shows them). Formatting rules:
Go sources are formatted with **gofmt**, Nix files (`flake.nix`, `pkgs/`)
with **alejandra** via `nix fmt`. The frontend is vanilla ES modules — no
bundler, no build step; `just lint` syntax-checks every file under
`internal/webui/web/js/` with `node --check`.

| Recipe | What it does |
|---|---|
| `just build` | `go build -o ap515-webui ./cmd/ap515-webui` |
| `just test` | `go test ./...` |
| `just vet` | `go vet ./...` |
| `just fmt` | `gofmt -w cmd internal` |
| `just lint` | `go vet ./...` + `node --check` on each frontend JS file |
| `just check` | `test` + `vet` + `lint` — run this before committing |
| `just run` | Dev server in mock mode: `AP515_MOCK=1 go run ./cmd/ap515-webui` |
| `just serve` | Run the built `./ap515-webui` binary in real mode (env/file-driven config) |
| `just once` | Single pass: `go run ./cmd/ap515-webui -once` (`AP515_MOCK` controls mock vs. real) |
| `just smoke` | Build, then run `scripts/smoke.sh` against the binary in mock mode |
| `just package` | `nix build .#default` (checks `result/bin/ap515-webui` is executable) |
| `just clean` | Remove `./ap515-webui` and `result*` build artifacts |

Without `just`, every recipe maps 1:1 to the `go …` / script invocation above;
`nix fmt` formats the flake and packages.

## Repository Layout

```
cmd/ap515-webui/          main entrypoint (flags, wiring, -once mode)
internal/
  ap515/                  AP domain logic
    model.go              DesiredConfig, SSID, Radio, RadiusServer, Secrets
    validate.go           DesiredConfig validation (collects all errors)
    render.go             DesiredConfig -> AP CLI text (secret placeholders)
    parse.go              `show running-config` -> DesiredConfig (running mirror)
    status.go             parsers for `show network` / `show clients list`
    client.go             real swarm.cgi client (login, SID handling, apply)
    mock.go               MockClient implementing the same APClient interface
    redact.go             secret scrubbing for output/logs/errors
    testdata/             fixtures: running_config.txt, show_network.txt
  config/                 env/file configuration loading
  store/                  persisted state + apply history
  server/                 HTTP API, SSE hub, drift computation, show allowlist
  webui/
    webfs.go              embeds the frontend via go:embed
    web/
      index.html          single-page app shell (all views)
      app.css
      js/*.js             vanilla ES modules (api, editor, forms, raw, ...)
contrib/                  deployment extras (systemd unit, Caddyfile example)
examples/                 desired.example.json, ap515-webui.env.example
scripts/smoke.sh          mock-mode end-to-end smoke test
docs/                     documentation (this guide, api.md, ...)
pkgs/, flake.nix          Nix package + devShell + formatter
```

## Testing

Unit tests live next to the code (`*_test.go` per package):

- **`internal/ap515` — render golden test.** `TestRenderDefaultDesiredGolden`
  compares `Render(DefaultDesired())` byte-for-byte against the CLI output of
  the homelab Nix renderer it mirrors. If you change rendering on purpose,
  update the golden **and** the Nix side together — silent divergence is a bug.
- **`internal/ap515` — SID parsing variants.** `TestParseSID` covers the
  session-ID shapes returned by `swarm.cgi` login responses; `client_test.go`
  also drives the real client against a fake `swarm.cgi` HTTP server
  (`httptest`): happy-path apply, login failure (with redaction), verify
  failure, and `Show` round-trip.
- **`internal/ap515` — MockClient equivalence.** `mock_test.go` asserts the
  mock never leaks secrets, that `Apply` updates state, that state is
  deep-copied, and that the canned `show network` / `show running-config`
  output parses back through the real parsers — so mock and real clients stay
  interchangeable.
- **Parsing/validation/redaction tests** cover `parse.go` (running-config
  mirror, incl. "never contains secrets"), `validate.go` (error collection),
  `status.go` (show network/clients fixtures), and `redact.go`.
- **`internal/server` — handler tests** exercise the HTTP handlers against a
  `MockClient` (status incl. the always-present `drift` field, show allowlist,
  etc.); `internal/config` and `internal/store` have their own unit tests.

End-to-end coverage: `scripts/smoke.sh` (via `just smoke`) boots the built
binary in mock mode on a throwaway state dir and asserts the full flow:
`healthz` → `status` (reachable, mock) → `render` (secret placeholders
present, no real secrets) → `apply` → `history` (apply entry recorded) →
`show` → static index + JS served. Add endpoint assertions there when you add
endpoints.

Run everything with `just check` (test + vet + lint) before committing.

## Mock-First Development

Develop against the mock; only touch a real AP when verifying hardware
behaviour. The mock implements the same `APClient` interface as the real
`swarm.cgi` client, holds state in memory, and never embeds secret values in
its output:

```sh
AP515_MOCK=1 AP515_STATE_DIR=$(mktemp -d) go run ./cmd/ap515-webui
```

(`just run` is the same without the custom state dir.) Failure paths are
testable too: set `MockClient.FailMode` to `"login"`, `"config"`, or
`"verify"` in tests to simulate login failure, a rejected config push, or a
post-apply verification mismatch — see `TestMockFailModes` in
`internal/ap515/mock_test.go`.

## How to Add a New `show` Command

The raw-command view is allowlist-only at every layer. Checklist:

1. **Allowlist:** add the command string to `showAllowlist` in
   `internal/server/server.go` (`handleShow`) and update the allowlist text in
   its error message.
2. **Mock:** add a `case` in `MockClient.Show` (`internal/ap515/mock.go`)
   returning fixture-like output derived from the held config where sensible.
   The real client needs no change — it forwards the command verbatim.
3. **Docs:** document the new command in `docs/api.md` (request/response
   shape, example output).
4. **Frontend:** add an `<option>` to the `#raw-cmd` select in
   `internal/webui/web/index.html` so it is selectable in the Rohbefehle view.
5. **Tests:** cover the mock output (and handler allowlist behaviour) in the
   relevant `*_test.go`; extend `scripts/smoke.sh` if the command deserves
   end-to-end coverage.

Never accept arbitrary command strings from clients — the allowlist is the
security boundary.

## How to Extend `DesiredConfig`

A new field touches the whole pipeline, in this order:

1. **Model** — add the field to the relevant struct in
   `internal/ap515/model.go` with its JSON tag.
2. **Validate** — enforce ranges/enums in `internal/ap515/validate.go`;
   unknown or out-of-range values must produce a collected validation error.
3. **Render** — emit the corresponding CLI in `internal/ap515/render.go`.
   Update `TestRenderDefaultDesiredGolden` if default output changes.
4. **Parse** — mirror it in `internal/ap515/parse.go` so `show
   running-config` round-trips into `DesiredConfig` (add fixture lines to
   `internal/ap515/testdata/running_config.txt` if needed).
5. **Drift** — teach `diffDesired` in `internal/server/server.go` to compare
   desired vs. running for the new field, so `/api/status` reports drift.
6. **Editor UI** — add the form field in `internal/webui/web/js/forms.js`
   (field definitions) and wire it in `internal/webui/web/js/editor.js`
   (load/save mapping).
7. **Example + tests** — add the field to `examples/desired.example.json` and
   cover validate/render/parse/drift with tests.

> **Hard rule:** secret-bearing values (RADIUS shared secret, PSKs, admin
> password) must **never** be added to `DesiredConfig`. Model them as bool
> flags only (e.g. `PassphraseSet`) and keep real values in `Secrets`
> (`model.go`), which is never JSON-serialized to clients. Rendering uses
> placeholders (`__AP515_RADIUS_SECRET__`, …) that are substituted at apply
> time, and all output passes through `RedactSecrets`.

## Commit Style

- **Conventional Commits:** `feat(ap515): …`, `fix(server): …`,
  `docs: …`, `test(ap515): …` — scope is the affected package/component.
- **Tests ship with changes:** every behaviour change includes or updates the
  unit tests for its layer (golden/render, parse, mock equivalence, handler),
  and `just check` passes before committing.
- **No secrets in fixtures or commits:** use `<redacted>` / placeholder values
  (`__AP515_RADIUS_SECRET__`, fake SSIDs/hosts) in testdata, examples, and
  docs. If real AP output informed a fixture, scrub it first.
- Keep commits focused and bisectable; run `just fmt` (and `nix fmt` for Nix
  files) so diffs stay noise-free.
