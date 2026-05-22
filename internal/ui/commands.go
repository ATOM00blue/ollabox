package ui

import (
	"context"

	"github.com/ATOM00blue/ollabox/internal/api"
	tea "github.com/charmbracelet/bubbletea"
)

// ---- Messages emitted by async commands ----

// healthMsg reports the result of a server health check.
type healthMsg struct {
	version string
	err     error
}

// modelsMsg carries the result of listing installed models.
type modelsMsg struct {
	models []api.Model
	err    error
}

// psMsg carries the result of listing running models.
type psMsg struct {
	models []api.RunningModel
	err    error
}

// chatChunkMsg is a single streamed token fragment from the chat endpoint.
type chatChunkMsg struct {
	content string
}

// chatDoneMsg signals the end of a chat stream.
type chatDoneMsg struct {
	final api.ChatResponse
	err   error
}

// pullProgressMsg is a streamed update during a model pull.
type pullProgressMsg struct {
	progress api.PullProgress
}

// pullDoneMsg signals the end of a pull.
type pullDoneMsg struct {
	model string
	err   error
}

// deleteDoneMsg signals the result of a delete.
type deleteDoneMsg struct {
	model string
	err   error
}

// streamClosedMsg is emitted when a waiter unblocks because its stream's context
// was cancelled rather than because a new chunk arrived. The reducers ignore it;
// it exists so the waiter goroutine can exit instead of blocking forever.
type streamClosedMsg struct{}

// ---- Commands (return tea.Cmd) ----

func checkHealth(client *api.Client) tea.Cmd {
	return func() tea.Msg {
		v, err := client.Version(context.Background())
		return healthMsg{version: v, err: err}
	}
}

func loadModels(client *api.Client) tea.Cmd {
	return func() tea.Msg {
		models, err := client.List(context.Background())
		return modelsMsg{models: models, err: err}
	}
}

func loadRunning(client *api.Client) tea.Cmd {
	return func() tea.Msg {
		models, err := client.PS(context.Background())
		return psMsg{models: models, err: err}
	}
}

func deleteModel(client *api.Client, model string) tea.Cmd {
	return func() tea.Msg {
		err := client.Delete(context.Background(), model)
		return deleteDoneMsg{model: model, err: err}
	}
}

// streamChat starts a chat stream. It uses a channel-backed pattern: chunks are
// pushed onto sub, and the program reads them via waitForChatChunk. The final
// message is delivered separately so timing stats survive.
func streamChat(client *api.Client, req api.ChatRequest, sub chan chatChunkMsg, ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		final, err := client.Chat(ctx, req, func(chunk api.ChatResponse) {
			if chunk.Message.Content != "" {
				select {
				case sub <- chatChunkMsg{content: chunk.Message.Content}:
				case <-ctx.Done():
				}
			}
		})
		return chatDoneMsg{final: final, err: err}
	}
}

// waitForChatChunk blocks until the next chunk arrives on the channel, or until
// the stream's context is cancelled (so the waiter goroutine never leaks once
// the stream ends). It also drains a value left on the channel when the sender
// has already exited, in case both are ready.
func waitForChatChunk(sub chan chatChunkMsg, ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		select {
		case msg := <-sub:
			return msg
		case <-ctx.Done():
			// Prefer delivering a buffered chunk if one is already waiting.
			select {
			case msg := <-sub:
				return msg
			default:
				return streamClosedMsg{}
			}
		}
	}
}

// streamPull starts a model pull, pushing progress onto sub.
func streamPull(client *api.Client, model string, sub chan pullProgressMsg, ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		err := client.Pull(ctx, model, func(p api.PullProgress) {
			select {
			case sub <- pullProgressMsg{progress: p}:
			case <-ctx.Done():
			}
		})
		return pullDoneMsg{model: model, err: err}
	}
}

// waitForPullProgress blocks until the next pull update arrives, or until the
// stream's context is cancelled (so the waiter goroutine never leaks once the
// pull ends).
func waitForPullProgress(sub chan pullProgressMsg, ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		select {
		case msg := <-sub:
			return msg
		case <-ctx.Done():
			select {
			case msg := <-sub:
				return msg
			default:
				return streamClosedMsg{}
			}
		}
	}
}
