package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ATOM00blue/ollabox/internal/api"
	tea "github.com/charmbracelet/bubbletea"
)

func TestFriendlyErrorUnreachable(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", api.ErrNotReachable)
	msg := friendlyError(err)
	if !strings.Contains(msg, "Is it running") {
		t.Errorf("friendlyError = %q, want a 'is it running' hint", msg)
	}
}

func TestFriendlyErrorCancelled(t *testing.T) {
	if got := friendlyError(errors.New("context canceled")); got != "Cancelled." {
		t.Errorf("friendlyError = %q, want 'Cancelled.'", got)
	}
}

func TestFriendlyErrorNil(t *testing.T) {
	if got := friendlyError(nil); got != "" {
		t.Errorf("friendlyError(nil) = %q, want empty", got)
	}
}

func TestProcessorLabel(t *testing.T) {
	cases := []struct {
		r    api.RunningModel
		want string
	}{
		{api.RunningModel{Size: 1000, SizeVRAM: 0}, "100% CPU"},
		{api.RunningModel{Size: 1000, SizeVRAM: 1000}, "100% GPU"},
		{api.RunningModel{Size: 1000, SizeVRAM: 600}, "60% GPU / 40% CPU"},
	}
	for _, c := range cases {
		if got := processorLabel(c.r); got != c.want {
			t.Errorf("processorLabel(%+v) = %q, want %q", c.r, got, c.want)
		}
	}
}

func TestMinMax(t *testing.T) {
	if min(3, 5) != 3 || min(5, 3) != 3 {
		t.Error("min failed")
	}
	if max(3, 5) != 5 || max(5, 3) != 5 {
		t.Error("max failed")
	}
}

// TestModelsUpdateList exercises the models view reducer without a TTY: feeding
// a modelsMsg should populate and sort the list and default the active model.
func TestModelsUpdateList(t *testing.T) {
	m := newModelsModel(NewTheme(), DefaultKeyMap(), api.New("http://127.0.0.1:1"))
	msg := modelsMsg{models: []api.Model{
		{Name: "zeta:latest", Size: 100},
		{Name: "alpha:latest", Size: 200},
	}}
	m2, _, activated := m.Update(msg)
	if activated != "" {
		t.Errorf("unexpected activation %q", activated)
	}
	if len(m2.models) != 2 {
		t.Fatalf("got %d models, want 2", len(m2.models))
	}
	if m2.models[0].Name != "alpha:latest" {
		t.Errorf("models not sorted: first = %q", m2.models[0].Name)
	}
	if m2.active != "alpha:latest" {
		t.Errorf("active = %q, want alpha:latest (default to first)", m2.active)
	}
	if m2.loading {
		t.Error("loading should be false after models load")
	}
}

// TestModelsUpdateError verifies the view surfaces a friendly error.
func TestModelsUpdateError(t *testing.T) {
	m := newModelsModel(NewTheme(), DefaultKeyMap(), api.New("http://127.0.0.1:1"))
	m2, _, _ := m.Update(modelsMsg{err: api.ErrNotReachable})
	if m2.err == "" {
		t.Error("expected error to be set")
	}
	if !strings.Contains(m2.err, "running") {
		t.Errorf("error = %q, want unreachable hint", m2.err)
	}
}

// TestMonitorUpdate verifies running models populate and totals are sane.
func TestMonitorUpdate(t *testing.T) {
	m := newMonitorModel(NewTheme(), DefaultKeyMap(), api.New("http://127.0.0.1:1"))
	m2, _ := m.Update(psMsg{models: []api.RunningModel{
		{Name: "m1", Size: 1000, SizeVRAM: 1000},
	}})
	if len(m2.running) != 1 {
		t.Fatalf("got %d running, want 1", len(m2.running))
	}
	if m2.loading {
		t.Error("loading should be false")
	}
	view := m2.View()
	if !strings.Contains(view, "m1") {
		t.Errorf("monitor view missing model name; got: %q", view)
	}
}

func TestViewString(t *testing.T) {
	cases := map[view]string{
		viewChat:    "Chat",
		viewModels:  "Models",
		viewMonitor: "Monitor",
		viewHelp:    "Help",
	}
	for v, want := range cases {
		if got := v.String(); got != want {
			t.Errorf("view(%d).String() = %q, want %q", v, got, want)
		}
	}
}

// TestWaitForChatChunkUnblocksOnCancel is the regression test for the chat
// stream-waiter goroutine leak (M2): when the stream context is cancelled and no
// chunk is pending, the waiter must return promptly with streamClosedMsg instead
// of blocking on the channel forever.
func TestWaitForChatChunkUnblocksOnCancel(t *testing.T) {
	sub := make(chan chatChunkMsg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // already cancelled, nothing on the channel

	got := make(chan tea.Msg, 1)
	go func() { got <- waitForChatChunk(sub, ctx)() }()

	select {
	case msg := <-got:
		if _, ok := msg.(streamClosedMsg); !ok {
			t.Errorf("got %T, want streamClosedMsg", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waitForChatChunk did not unblock on cancelled context (goroutine leak)")
	}
}

// TestWaitForChatChunkPrefersBufferedValue ensures a chunk already buffered on
// the channel is still delivered even if the context is also done.
func TestWaitForChatChunkPrefersBufferedValue(t *testing.T) {
	sub := make(chan chatChunkMsg, 1)
	sub <- chatChunkMsg{content: "hi"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	msg := waitForChatChunk(sub, ctx)()
	cc, ok := msg.(chatChunkMsg)
	if !ok || cc.content != "hi" {
		t.Errorf("got %#v, want buffered chatChunkMsg{content:hi}", msg)
	}
}

// TestWaitForPullProgressUnblocksOnCancel is the same regression test for the
// pull progress waiter.
func TestWaitForPullProgressUnblocksOnCancel(t *testing.T) {
	sub := make(chan pullProgressMsg)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got := make(chan tea.Msg, 1)
	go func() { got <- waitForPullProgress(sub, ctx)() }()

	select {
	case msg := <-got:
		if _, ok := msg.(streamClosedMsg); !ok {
			t.Errorf("got %T, want streamClosedMsg", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waitForPullProgress did not unblock on cancelled context (goroutine leak)")
	}
}

func TestRoleStyle(t *testing.T) {
	th := NewTheme()
	for role, wantLabel := range map[string]string{
		"user":      "you",
		"assistant": "ollama",
		"system":    "system",
	} {
		_, label := th.RoleStyle(role)
		if label != wantLabel {
			t.Errorf("RoleStyle(%q) label = %q, want %q", role, label, wantLabel)
		}
	}
}
