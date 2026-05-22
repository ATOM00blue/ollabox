# ollabox

> A fast, friendly terminal UI for [Ollama](https://ollama.com) — chat, manage models, and watch resource usage without leaving the terminal.

[![CI](https://github.com/ATOM00blue/ollabox/actions/workflows/ci.yml/badge.svg)](https://github.com/ATOM00blue/ollabox/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ATOM00blue/ollabox.svg)](https://pkg.go.dev/github.com/ATOM00blue/ollabox)
[![Go Report Card](https://goreportcard.com/badge/github.com/ATOM00blue/ollabox)](https://goreportcard.com/report/github.com/ATOM00blue/ollabox)
[![Release](https://img.shields.io/github/v/release/ATOM00blue/ollabox?include_prereleases&sort=semver)](https://github.com/ATOM00blue/ollabox/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/ATOM00blue/ollabox)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Made with Bubble Tea](https://img.shields.io/badge/made%20with-Bubble%20Tea-ff69b4)](https://github.com/charmbracelet/bubbletea)

ollabox puts three things you actually use Ollama for into one keyboard-driven screen:

- **Chat** with streaming responses, right in your terminal.
- **Manage models** — list, pull (with a live progress bar), delete, and pick the active model.
- **Monitor** the models currently loaded into memory and how they split across **VRAM (GPU)** and **RAM (CPU)**.

It's a single static binary, written in Go with [Bubble Tea](https://github.com/charmbracelet/bubbletea), and it runs anywhere Go runs (Linux, macOS, Windows). If Ollama isn't running, ollabox tells you in plain English and reconnects automatically the moment it comes up.

---

## Demo

```
┌ ollabox ──  1 Chat   2 Models   3 Monitor ─────────────── ● connected v0.5.1 ┐
│                                                                              │
│  ● you                                                                       │
│  explain goroutines like I'm five                                           │
│                                                                              │
│  ● ollama                                                                    │
│  Imagine you have a bunch of toy robots. Instead of telling one robot to do  │
│  every chore one at a time, you give each robot its own little job…          │
│                                                                              │
│  142 tokens · 38.4 tok/s · 3.7s                                              │
│ ┃ Type a message and press Enter to send (Ctrl+N: new chat)…                 │
└──────────────────────────────────────────────────────────────────────────────┘
 enter send  ctrl+n new  esc stop  tab switch  ? help  ctrl+c quit
```

> Replace this with a real GIF/screenshot once recorded — e.g. with [vhs](https://github.com/charmbracelet/vhs).

---

## Install

### `go install` (recommended)

Requires **Go 1.24+**.

```sh
go install github.com/ATOM00blue/ollabox/cmd/ollabox@latest
```

The binary lands in `$(go env GOPATH)/bin` — make sure that's on your `PATH`.

### Prebuilt binaries

Grab a binary for your OS/arch from the [Releases page](https://github.com/ATOM00blue/ollabox/releases), unpack it, and put `ollabox` somewhere on your `PATH`.

```sh
# example (Linux/macOS)
tar -xzf ollabox_*_linux_amd64.tar.gz
sudo mv ollabox /usr/local/bin/
```

On Windows, unzip and run `ollabox.exe` from a terminal (Windows Terminal recommended).

### From source

```sh
git clone https://github.com/ATOM00blue/ollabox
cd ollabox
go build -o ollabox ./cmd/ollabox
```

---

## Usage

First make sure Ollama is installed and running:

```sh
ollama serve          # if it isn't already running as a service
```

Then just launch:

```sh
ollabox
```

Point at a remote Ollama server with `-host` (or the `OLLAMA_HOST` env var):

```sh
ollabox -host http://192.168.1.10:11434
```

```
Flags:
  -host string   Ollama host (default $OLLAMA_HOST or http://127.0.0.1:11434)
  -version       print version and exit
```

### First run

1. Press **2** to open **Models**.
2. If the list is empty, press **p** and type a model name (e.g. `llama3.2`) to pull it.
3. Highlight a model and press **Enter** to make it the active chat model.
4. Press **1** to go to **Chat** and start talking.
5. Press **3** any time to see what's loaded and how much VRAM/RAM it's using.

---

## Keybindings

Press **?** in-app for this list at any time.

### Global

| Key | Action |
| --- | --- |
| `1` / `2` / `3` | Switch to Chat / Models / Monitor |
| `tab` / `shift+tab` | Next / previous view |
| `r` | Refresh the current view |
| `?` | Toggle help |
| `ctrl+c` | Quit |

### Chat

| Key | Action |
| --- | --- |
| `enter` | Send the message |
| `ctrl+n` | Start a new conversation |
| `esc` | Stop a streaming response |
| `↑` / `↓` | Scroll the transcript |

### Models

| Key | Action |
| --- | --- |
| `↑` / `↓` (or `j` / `k`) | Move the selection |
| `enter` | Set the active chat model |
| `p` | Pull a new model |
| `d` | Delete the selected model |

### Monitor

| Key | Action |
| --- | --- |
| `r` | Refresh running models now |
| _(auto)_ | Running models refresh every 3 seconds |

---

## How it works

ollabox is a thin, dependency-light client over the [Ollama HTTP API](https://github.com/ollama/ollama/blob/main/docs/api.md):

| Feature | Endpoint |
| --- | --- |
| Chat (streaming) | `POST /api/chat` |
| List installed models | `GET /api/tags` |
| Pull a model (streaming progress) | `POST /api/pull` |
| Delete a model | `DELETE /api/delete` |
| Running models + VRAM/RAM | `GET /api/ps` |
| Health / version badge | `GET /api/version` |

Streaming is handled with Bubble Tea commands and a channel-backed message loop, so the UI never blocks while tokens arrive or a model downloads.

---

## FAQ

**Do I need Ollama installed?**
Yes — ollabox is a UI *for* Ollama. Install it from [ollama.com](https://ollama.com). ollabox will still launch without it and show a clear "is Ollama running?" message, reconnecting automatically once it's up.

**Where does it connect by default?**
`http://127.0.0.1:11434`. Override with `-host` or `OLLAMA_HOST`.

**Does it support remote / networked Ollama?**
Yes — pass `-host http://your-server:11434`.

**Why is VRAM showing 0% / 100% CPU?**
That model is running entirely on the CPU (no GPU offload). The monitor reports the GPU/CPU split exactly as Ollama reports it via `/api/ps`.

**Does it store my conversations?**
No. Conversations live in memory for the session only. `Ctrl+N` clears the current chat.

**Which platforms are supported?**
Linux, macOS, and Windows. It's a single static Go binary.

---

## Contributing

Contributions are very welcome — see [CONTRIBUTING.md](CONTRIBUTING.md). In short:

```sh
go test ./...
go vet ./...
go build ./...
```

Keep non-TUI logic (API client, parsing, formatting) in `internal/api` so it stays testable.

---

## Acknowledgements

Built with the wonderful [Charm](https://charm.sh) stack:

- [Bubble Tea](https://github.com/charmbracelet/bubbletea) — TUI framework
- [Bubbles](https://github.com/charmbracelet/bubbles) — components
- [Lip Gloss](https://github.com/charmbracelet/lipgloss) — styling

And of course [Ollama](https://github.com/ollama/ollama).

---

## License

[MIT](LICENSE) © 2026 ATOM00blue
