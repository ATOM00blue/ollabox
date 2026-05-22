# Contributing to ollabox

Thanks for your interest in improving ollabox! This project aims to be a small,
polished, dependency-light terminal UI for Ollama. Contributions of all sizes
are welcome — bug reports, docs, and code.

## Getting started

1. **Fork and clone** the repo.
2. Make sure you have **Go 1.24+** installed.
3. Install dependencies (Go does this automatically on first build):
   ```sh
   go mod download
   ```
4. Build and run:
   ```sh
   go run ./cmd/ollabox
   ```

You'll want [Ollama](https://ollama.com) installed and running for manual
testing, but the test suite does not require it.

## Project layout

```
cmd/ollabox/      # main entrypoint, flag parsing, pre-flight check
internal/api/     # Ollama HTTP API client — pure, testable, no TUI deps
internal/ui/      # Bubble Tea models: app shell + chat/models/monitor views
```

**Rule of thumb:** keep logic that can be unit-tested (HTTP, parsing,
formatting, calculations) in `internal/api`. The `internal/ui` package should
focus on rendering and event handling. This keeps the test suite fast and
meaningful without trying to test the terminal.

## Before you open a PR

Run the checks the CI runs:

```sh
go build ./...
go vet ./...
go test ./...
gofmt -l .        # should print nothing
```

- Add or update tests for any behavior change in `internal/api`.
- Keep commits focused and write clear messages.
- Match the existing style — idiomatic Go, small functions, doc comments on
  exported identifiers.

## Reporting bugs

Open an issue with:

- Your OS and `ollabox -version`
- Your Ollama version (`ollama --version`)
- Steps to reproduce and what you expected vs. what happened
- A screenshot if it's a rendering issue

## Feature ideas

ollabox intentionally stays in its niche: **chat + model management + resource
monitoring**. Great fits include better chat ergonomics, model search, richer
monitor stats, themes, and conversation export. If you're unsure whether
something fits, open an issue to discuss first.

## License

By contributing, you agree that your contributions will be licensed under the
[MIT License](LICENSE).
