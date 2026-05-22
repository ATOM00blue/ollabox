package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ATOM00blue/ollabox/internal/api"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// chatModel implements the streaming chat screen.
type chatModel struct {
	theme  Theme
	keys   KeyMap
	client *api.Client

	viewport viewport.Model
	input    textarea.Model
	spinner  spinner.Model

	messages  []api.ChatMessage
	streaming bool
	current   strings.Builder // assistant message being streamed
	chunkSub  chan chatChunkMsg
	ctx       context.Context // active stream context (for the chunk waiter)
	cancel    context.CancelFunc
	model     string // active model name
	width     int
	height    int
	ready     bool
	lastStats string
	err       string
	startTime time.Time
}

func newChatModel(theme Theme, keys KeyMap, client *api.Client) chatModel {
	ta := textarea.New()
	ta.Placeholder = "Type a message and press Enter to send (Ctrl+N: new chat)…"
	ta.Prompt = "┃ "
	ta.CharLimit = 0
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	ta.Focus()
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(theme.Accent)

	vp := viewport.New(0, 0)

	return chatModel{
		theme:    theme,
		keys:     keys,
		client:   client,
		viewport: vp,
		input:    ta,
		spinner:  sp,
		chunkSub: make(chan chatChunkMsg, 64),
	}
}

func (m *chatModel) setSize(width, height int) {
	m.width = width
	m.height = height
	inputHeight := 5 // textarea + border
	vpHeight := height - inputHeight - 1
	if vpHeight < 1 {
		vpHeight = 1
	}
	m.viewport.Width = width
	m.viewport.Height = vpHeight
	m.input.SetWidth(width - 2)
	m.ready = true
	m.refreshViewport()
}

func (m *chatModel) setModel(name string) {
	m.model = name
}

// Update handles chat-specific messages and input.
func (m chatModel) Update(msg tea.Msg) (chatModel, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch {
		case key_matches(msg, m.keys.Send) && !m.streaming:
			text := strings.TrimSpace(m.input.Value())
			if text != "" && m.model != "" {
				return m, m.send(text)
			}
			return m, nil
		case key_matches(msg, m.keys.NewChat):
			m.messages = nil
			m.current.Reset()
			m.lastStats = ""
			m.err = ""
			m.refreshViewport()
			return m, nil
		case key_matches(msg, m.keys.Stop) && m.streaming:
			if m.cancel != nil {
				m.cancel()
			}
			return m, nil
		}

	case chatChunkMsg:
		if m.streaming && m.ctx != nil {
			m.current.WriteString(msg.content)
			m.refreshViewport()
			m.viewport.GotoBottom()
			return m, waitForChatChunk(m.chunkSub, m.ctx)
		}
		return m, nil

	case streamClosedMsg:
		// The chunk waiter unblocked because the stream context was cancelled;
		// nothing to do — chatDoneMsg drives the final state.
		return m, nil

	case chatDoneMsg:
		m.streaming = false
		if m.cancel != nil {
			m.cancel()
			m.cancel = nil
		}
		m.ctx = nil
		content := m.current.String()
		m.current.Reset()
		if msg.err != nil && content == "" {
			m.err = friendlyError(msg.err)
		} else {
			if content != "" {
				m.messages = append(m.messages, api.ChatMessage{
					Role:    api.RoleAssistant,
					Content: content,
				})
			}
			if msg.err != nil {
				m.err = friendlyError(msg.err)
			} else {
				m.err = ""
			}
			if tps := msg.final.TokensPerSecond(); tps > 0 {
				m.lastStats = fmt.Sprintf("%d tokens · %.1f tok/s · %s",
					msg.final.EvalCount, tps,
					time.Duration(msg.final.TotalDuration).Round(time.Millisecond))
			}
		}
		m.refreshViewport()
		m.viewport.GotoBottom()
		return m, nil

	case spinner.TickMsg:
		if m.streaming {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			m.refreshViewport()
			return m, cmd
		}
		return m, nil
	}

	if !m.streaming {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		cmds = append(cmds, cmd)
	}
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	cmds = append(cmds, cmd)
	return m, tea.Batch(cmds...)
}

func (m *chatModel) send(text string) tea.Cmd {
	m.messages = append(m.messages, api.ChatMessage{Role: api.RoleUser, Content: text})
	m.input.Reset()
	m.streaming = true
	m.err = ""
	m.lastStats = ""
	m.current.Reset()
	m.startTime = time.Now()
	m.refreshViewport()
	m.viewport.GotoBottom()

	ctx, cancel := context.WithCancel(context.Background())
	m.ctx = ctx
	m.cancel = cancel
	req := api.ChatRequest{Model: m.model, Messages: append([]api.ChatMessage{}, m.messages...)}
	return tea.Batch(
		m.spinner.Tick,
		streamChat(m.client, req, m.chunkSub, ctx),
		waitForChatChunk(m.chunkSub, ctx),
	)
}

// refreshViewport rebuilds the rendered conversation.
func (m *chatModel) refreshViewport() {
	if !m.ready {
		return
	}
	var b strings.Builder
	width := m.viewport.Width
	if width < 10 {
		width = 10
	}

	if len(m.messages) == 0 && m.current.Len() == 0 {
		hint := m.theme.Faint.Render(chatWelcome(m.model))
		b.WriteString("\n" + hint)
	}

	for _, msg := range m.messages {
		b.WriteString(m.renderMessage(msg.Role, msg.Content, width))
		b.WriteString("\n\n")
	}

	if m.streaming {
		cur := m.current.String()
		if cur == "" {
			cur = m.spinner.View() + " thinking…"
		}
		b.WriteString(m.renderMessage(api.RoleAssistant, cur, width))
		b.WriteString("\n")
	}

	m.viewport.SetContent(strings.TrimRight(b.String(), "\n"))
}

func (m *chatModel) renderMessage(role, content string, width int) string {
	style, label := m.theme.RoleStyle(role)
	header := style.Render("● " + label)
	wrapped := lipgloss.NewStyle().Width(width).Render(content)
	return header + "\n" + wrapped
}

// View renders the chat screen body (without the global header/status bar).
func (m chatModel) View() string {
	if !m.ready {
		return "loading…"
	}
	var footer string
	switch {
	case m.model == "":
		footer = m.theme.StatusErr.Render("  No model selected — go to Models (2) and press Enter on one.")
	case m.streaming:
		footer = m.theme.Faint.Render("  streaming… (esc to stop)")
	case m.err != "":
		footer = m.theme.StatusErr.Render("  " + m.err)
	case m.lastStats != "":
		footer = m.theme.Faint.Render("  " + m.lastStats)
	default:
		footer = m.theme.Faint.Render(fmt.Sprintf("  model: %s", m.model))
	}

	inputView := m.theme.Panel.Width(m.width - 2).Render(m.input.View())
	return lipgloss.JoinVertical(lipgloss.Left,
		m.viewport.View(),
		footer,
		inputView,
	)
}

func chatWelcome(model string) string {
	if model == "" {
		return "  Welcome to ollabox chat.\n  Pick a model in the Models view (press 2), then come back here."
	}
	return fmt.Sprintf("  Welcome to ollabox chat — talking to %s.\n  Type below and press Enter. Ctrl+N starts a fresh conversation.", model)
}
