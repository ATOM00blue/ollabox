# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Security

- Harden the Ollama HTTP client against a malicious, compromised, or MITM'd
  server:
  - **Response size limits.** Non-streaming responses are now capped at 16 MiB
    and streaming responses (chat/pull) at 512 MiB total, preventing
    memory-exhaustion denial of service from an unbounded response.
  - **Host scheme allowlist.** `-host` / `OLLAMA_HOST` now accepts only `http`
    and `https` URLs; other schemes (`file`, `gopher`, `unix`, …) are rejected
    up front with a clear message instead of being dialed.
  - **Request timeouts.** Non-streaming API calls now apply a 15s timeout and the
    HTTP client uses bounded dial/TLS/response-header timeouts, so a host that
    accepts a connection but never responds can no longer hang the UI.
- Pin the build toolchain to **go1.25.10** (`toolchain` directive + CI), which
  clears all 16 standard-library advisories reported by `govulncheck`
  (`net`, `net/http`, `net/url`, `crypto/tls`, `crypto/x509`). `govulncheck ./...`
  now reports no vulnerabilities.

### Fixed

- **Goroutine leak / cross-stream race.** The chat and pull stream "waiter"
  goroutines no longer block forever after a stream ends; they now observe the
  stream's context and exit cleanly. This also fixes a race where a leaked waiter
  from a previous chat could swallow the first chunk of the next one.

### Changed

- CI now runs `govulncheck` and builds/tests on a patched Go toolchain.

## [0.1.0] - 2026-05-22

### Added

- **Chat view** with streaming responses against the local Ollama HTTP API,
  per-response token/throughput stats, and `Ctrl+N` to start a fresh
  conversation.
- **Models view** to list installed models with size/params/quant/last-modified,
  set the active chat model, **pull** new models with a live progress bar, and
  **delete** models with a confirmation prompt.
- **Monitor view** showing models currently loaded into memory with their
  VRAM/RAM split and auto-refresh every 3 seconds.
- Connection status badge with the running Ollama version; automatic reconnect.
- Graceful handling when Ollama is not running or installed — a clear,
  actionable message instead of a crash.
- Clean keybindings with an in-app help screen (`?`).
- `-host` flag and `OLLAMA_HOST` support for remote/networked Ollama servers.
- Dependency-light, fully tested Ollama API client (`internal/api`).
- Cross-platform single static binary (Linux, macOS, Windows).
- CI (build, vet, test) and GoReleaser configuration for release binaries.

[Unreleased]: https://github.com/ATOM00blue/ollabox/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/ATOM00blue/ollabox/releases/tag/v0.1.0
