# ADR 0001: Go Standard Library Only

## Status

Accepted — 2026-12-31

## Context

`ap515-webui` provides a WebUI and JSON API for managing a single Aruba
AP515 (Instant) access point. The server is a `swarm.cgi` client
(login / config / show / logout over HTTPS), polls AP status, and pushes
updates to the browser over Server-Sent Events (SSE).

Deployment is in a personal homelab on NixOS hosts (`mireo` / P53). The
author's projects are mostly Rust, Go, and Kotlin, packaged with Nix
flakes. The frontend must work fully offline on the LAN: no CDN assets,
no package-registry fetches at build or run time.

## Decision

- **Backend: Go 1.24 standard library only.** Routing uses the
  `net/http` ServeMux method patterns (`GET /api/status`,
  `POST /api/apply`, …), the embedded UI is served from `embed.FS`,
  and the AP client talks to `swarm.cgi` over `crypto/tls` +
  `net/http`. The Go module has zero dependencies (`go.mod` declares
  no `require` entries).
- **Frontend: vanilla ES-module JavaScript, no build step.** The SPA
  under `internal/webui/web/js/` is hand-written browser modules served
  as static files from the embedded filesystem; there is no bundler,
  transpiler, or `node_modules`.
- **Single static binary.** One `go build` (with `CGO_ENABLED=0`)
  produces a self-contained executable with the UI embedded, so there
  are no external assets to deploy.
- **Nix packaging via `stdenv` + Go toolchain.** `pkgs/ap515-webui.nix`
  deliberately avoids `buildGoModule`: with no module dependencies
  there is nothing to vendor, no `vendorHash` to maintain, and the
  build needs no network access.

### Alternatives considered

- **Rust + axum (rejected for v1).** Rust is a first-class option here
  and team familiarity is high, but crates must be fetched or vendored
  and compile times are a poor fit for a small appliance sidecar
  compared with a dependency-free Go build. Rejected for v1 simplicity,
  not on merit.
- **Python standard library (rejected).** The proven pattern used by
  the homelab `netwatch` service: stdlib HTTP, no dependencies. But it
  is interpreted — it needs a runtime on the target and does not
  produce a single deployable binary.
- **Node/TypeScript SPA (rejected).** An npm supply chain and a
  frontend build pipeline are the wrong weight for a LAN appliance
  that must work offline; the resulting artifacts would also need to
  be packaged and served separately from the backend.

## Consequences

Positive:

- **Tiny attack and build surface.** No third-party code in the binary,
  no registry fetches at build or run time, and nothing to audit or
  update besides the Go toolchain itself.
- **Offline by construction.** `go test ./...` and the Nix build run
  without network access; the embedded frontend works on an air-gapped
  LAN.
- **Trivial packaging.** A network-free, fixed `stdenv` derivation —
  no vendoring hash churn when dependencies change, because there are
  none.

Tradeoffs accepted:

- **Hand-rolled limits.** The `swarm.cgi` client logs in per `Show`
  call instead of caching a session, and AP output is handled by
  tolerant, best-effort text parsers rather than a strict schema.
  These keep the client stateless and forgiving across firmware
  versions, at the cost of extra round trips and partial-status
  degradation on unrecognized output.
- **More manual work where frameworks help.** Routing, SSE fan-out,
  and validation are implemented directly on the standard library.

Revisit triggers:

- **Multi-AP support** (per-AP identity, state, and fan-out
  apply/reporting) or **structured telemetry** replacing the firmware
  text output would justify reconsidering a framework (Go or
  otherwise) and a session-caching client.
