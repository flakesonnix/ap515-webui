# Contributing

Issues and PRs welcome. Small, focused changes preferred.

## Ways to contribute

- **Bugs / requests:** open an issue — see [Reporting bugs](#reporting-bugs).
- **Code:** open a PR against `master`. Keep it single-purpose and bisectable.
- **Docs:** fixes to `README.md`, `docs/` and `CHANGELOG.md` are PRs too.

## Dev setup

See [`docs/development.md`](docs/development.md). Short version:

```sh
nix develop        # go, just, node, alejandra
# or: go 1.24+ with just installed

just check         # go test + go vet + JS syntax check
just test          # go test ./...
just smoke         # build + ./scripts/smoke.sh
```

## Ground rules — non-negotiable

- **Backend: Go stdlib only.** No new dependencies without discussion first.
  Tiny attack/build surface is a feature, not a limitation.
- **Frontend: vanilla JS modules** (`internal/webui/web/js/`). No build step,
  no bundler, no npm.
- **Secrets NEVER in code, fixtures, tests or git history.**
  Use `<redacted>` placeholders only. Real PSK/RADIUS secrets come from
  env/files on the target host.
- **`DesiredConfig` must never gain secret-valued fields.** Bool flags only
  (e.g. `passphraseSet`). Secrets travel via `Secrets`, never via the
  persisted desired state.

## Tests

```sh
go test ./...
./scripts/smoke.sh
```

Both must pass before a PR. Add tests with your change — no untested
behaviour:

- render/golden tests in `internal/ap515/`
- parser tests for `show ...` output
- handler tests in `internal/server/`

Format before PR:

```sh
gofmt -w cmd internal   # or: just fmt
nix fmt
```

## Commits

[Conventional Commits](https://www.conventionalcommits.org/), scoped:

```
feat(ap515): add ...        # device model / render / parsers
fix(server): ...            # http handlers
feat(web): ...              # frontend js/html/css
build(nix): ...             # flake / packaging
docs: ...                   # docs only
test(ap515): ...            # tests only
ci: ...                     # woodpecker / ci config
```

PRs are **rebased**, not merged (homelab convention: `pull.rebase=true`).
Keep commits single-purpose and bisectable — one logical change per commit.

## PR checklist

- [ ] `go test ./...` and `./scripts/smoke.sh` pass
- [ ] New/changed behaviour covered by tests (render golden, parsers, handlers)
- [ ] `gofmt` + `nix fmt` applied
- [ ] `docs/api.md` updated if endpoints/request/response change
- [ ] `CHANGELOG.md` entry under **Unreleased**
- [ ] No secrets in diff, fixtures or commit history (`<redacted>` only)
- [ ] No new Go/JS dependencies without prior discussion

## Reporting bugs

Include, when relevant:

```sh
./ap515-webui -version           # binary version
./ap515-webui -once              # JSON snapshot (tool redacts secrets)
show version                     # AP515 firmware version (device CLI)
```

Paste the `-once` JSON output — it is redacted by the tool by design.

**Never paste** env vars, PSK/RADIUS secrets, passwords or tokens.
Replace anything sensitive with `<redacted>` first.
