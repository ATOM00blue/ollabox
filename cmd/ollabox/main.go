// Command ollabox is a fast, friendly terminal UI for Ollama: chat with models,
// manage them (pull/delete/switch), and watch RAM/VRAM usage — all without
// leaving the terminal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/ATOM00blue/ollabox/internal/api"
	"github.com/ATOM00blue/ollabox/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var (
		host        = flag.String("host", "", "Ollama host (default $OLLAMA_HOST or "+api.DefaultHost+")")
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVersion {
		fmt.Printf("ollabox %s\n", version)
		return
	}

	client := api.New(*host)

	// Reject an unusable host (wrong scheme, missing host) up front with a clear
	// message rather than launching into a UI that can never connect.
	if err := client.HostError(); err != nil {
		fmt.Fprintln(os.Stderr, banner())
		fmt.Fprintf(os.Stderr, "  ✗  Invalid -host/OLLAMA_HOST: %v\n", err)
		fmt.Fprintf(os.Stderr, "     Use an http(s) URL, e.g. %s\n", api.DefaultHost)
		os.Exit(2)
	}

	// Friendly pre-flight check: warn (but don't block) if Ollama is down. The
	// TUI itself also handles this and recovers automatically once Ollama comes
	// up, so we only print a hint and continue.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if err := client.Ping(ctx); err != nil {
		cancel()
		if errors.Is(err, api.ErrNotReachable) {
			fmt.Fprintln(os.Stderr, banner())
			fmt.Fprintf(os.Stderr, "  ⚠  Ollama doesn't seem to be running at %s.\n", client.BaseURL)
			fmt.Fprintln(os.Stderr, "     Start it with `ollama serve`, then ollabox will connect automatically.")
			fmt.Fprintln(os.Stderr, "     Launching anyway…")
			fmt.Fprintln(os.Stderr)
		}
	} else {
		cancel()
	}

	p := tea.NewProgram(ui.New(client), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "ollabox error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, banner())
	fmt.Fprint(os.Stderr, `A fast, friendly terminal UI for Ollama.

Usage:
  ollabox [flags]

Flags:
  -host string   Ollama host (default $OLLAMA_HOST or `+api.DefaultHost+`)
  -version       print version and exit

Keys (in-app):
  1/2/3  switch views   tab  next view   ?  help   ctrl+c  quit

Examples:
  ollabox
  ollabox -host http://192.168.1.10:11434
`)
}

func banner() string {
	return "ollabox — terminal UI for Ollama"
}
