package ui

import (
	"errors"
	"strings"

	"github.com/ATOM00blue/ollabox/internal/api"
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
)

// key_matches reports whether a key message matches a binding. It is a thin
// wrapper kept private to this package for readability at call sites.
func key_matches(msg tea.KeyMsg, b key.Binding) bool {
	return key.Matches(msg, b)
}

// friendlyError converts an error into a concise, user-facing message. Network
// failures become an actionable "is Ollama running?" hint.
func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, api.ErrNotReachable) {
		return "Can't reach Ollama. Is it running? Try `ollama serve` (default " + api.DefaultHost + ")."
	}
	msg := err.Error()
	// Trim noisy wrapping for context cancellations.
	if strings.Contains(msg, "context canceled") {
		return "Cancelled."
	}
	return msg
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
