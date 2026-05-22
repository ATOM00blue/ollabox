# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
