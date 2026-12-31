# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

Nothing yet.

## [0.1.0] - 2026-12-31

### Added

- **Server**
  - Go standard-library HTTP server with an embedded single-page application.
- **Device client (`swarm.cgi`)**
  - Real client: login with `sid` variants, `config` multipart upload, post-apply verify, and RST-tolerant reads.
  - `MockClient` for tests and offline/diagnostic use.
- **Configuration rendering and validation**
  - Instant CLI renderer mirroring the declarative Nix configuration, covering auth-server, SSID, and ARM settings, wide-band gating, and placeholders.
  - Running-config and `show` output parsers with drift detection against the desired state.
  - Configuration validation before render/apply.
- **Persistence**
  - Persistent `desired.json` and append-only `history.jsonl` store, written with `0600` permissions.
- **API**
  - Endpoints for status, config, render, apply, and history.
  - Allowlisted `show` commands only.
  - Server-Sent Events stream for live events.
  - Optional token authentication.
- **Web UI**
  - Dashboard view.
  - Clients view with signal chart.
  - Editor with live preview.
  - Apply confirmation modal.
  - History view.
  - Raw command view.
- **Diagnostics**
  - `-once` diagnostic CLI mode for one-shot status/render checks.
- **Packaging and examples**
  - Nix flake/package with tests run in `checkPhase`.
  - `justfile` task runner recipes.
  - Smoke-test script.
  - Hardened `systemd` service example.
  - Caddy + ldap-guard example.
