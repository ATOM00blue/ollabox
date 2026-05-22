package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ATOM00blue/ollabox/internal/api"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// view identifies the active top-level screen.
type view int

const (
	viewChat view = iota
	viewModels
	viewMonitor
	viewHelp
)

func (v view) String() string {
	switch v {
	case viewChat:
		return "Chat"
	case viewModels:
		return "Models"
	case viewMonitor:
		return "Monitor"
	default:
		return "Help"
	}
}

// tickMsg drives periodic background refreshes for the monitor view.
type tickMsg time.Time

// App is the root Bubble Tea model.
type App struct {
	theme  Theme
	keys   KeyMap
	client *api.Client

	active   view
	prevView view // view to return to after help
	width    int
	height   int

	chat    chatModel
	models  modelsModel
	monitor monitorModel

	version   string
	connected bool
	statusMsg string
	quitting  bool
}

// New builds the root application model.
func New(client *api.Client) App {
	theme := NewTheme()
	keys := DefaultKeyMap()
	return App{
		theme:   theme,
		keys:    keys,
		client:  client,
		active:  viewChat,
		chat:    newChatModel(theme, keys, client),
		models:  newModelsModel(theme, keys, client),
		monitor: newMonitorModel(theme, keys, client),
	}
}

// Init kicks off initial data loading and the refresh ticker.
func (a App) Init() tea.Cmd {
	return tea.Batch(
		checkHealth(a.client),
		loadModels(a.client),
		loadRunning(a.client),
		tickEvery(),
	)
}

func tickEvery() tea.Cmd {
	return tea.Tick(3*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// Update is the root reducer.
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		a.resizeChildren()
		return a, nil

	case tea.KeyMsg:
		// Global keys handled first, but defer to text-entry modes.
		if a.isCapturingText() {
			// Only quit and view-switch via ctrl combos should escape text input.
			if key_matches(msg, a.keys.Quit) {
				a.quitting = true
				return a, tea.Quit
			}
		} else {
			if cmd, handled := a.handleGlobalKey(msg); handled {
				return a, cmd
			}
		}

	case healthMsg:
		if msg.err != nil {
			a.connected = false
			a.statusMsg = friendlyError(msg.err)
		} else {
			a.connected = true
			a.version = msg.version
			a.statusMsg = ""
		}
		return a, nil

	case tickMsg:
		// Periodic refresh of running models keeps the monitor live.
		cmds = append(cmds, loadRunning(a.client), tickEvery())
		// Quietly re-check connection so the status badge recovers.
		cmds = append(cmds, checkHealth(a.client))

	case modelsMsg, deleteDoneMsg, pullProgressMsg, pullDoneMsg:
		var cmd tea.Cmd
		var activated string
		a.models, cmd, activated = a.models.Update(msg)
		if activated != "" {
			a.chat.setModel(activated)
		}
		return a, cmd

	case psMsg:
		var cmd tea.Cmd
		a.monitor, cmd = a.monitor.Update(msg)
		return a, cmd

	case chatChunkMsg, chatDoneMsg:
		var cmd tea.Cmd
		a.chat, cmd = a.chat.Update(msg)
		return a, cmd

	case streamClosedMsg:
		// A stream waiter unblocked on context cancellation. Deliver to both
		// stream-bearing views; each ignores it unless it owns an active stream.
		var c1, c2 tea.Cmd
		a.chat, c1 = a.chat.Update(msg)
		a.models, c2, _ = a.models.Update(msg)
		return a, tea.Batch(c1, c2)
	}

	// Route remaining messages to the active view.
	switch a.active {
	case viewChat:
		var cmd tea.Cmd
		a.chat, cmd = a.chat.Update(msg)
		cmds = append(cmds, cmd)
	case viewModels:
		var cmd tea.Cmd
		var activated string
		a.models, cmd, activated = a.models.Update(msg)
		if activated != "" {
			a.chat.setModel(activated)
		}
		cmds = append(cmds, cmd)
	case viewMonitor:
		var cmd tea.Cmd
		a.monitor, cmd = a.monitor.Update(msg)
		cmds = append(cmds, cmd)
	}

	return a, tea.Batch(cmds...)
}

// isCapturingText reports whether the focused view is currently accepting raw
// text (so global single-letter keys should not steal input).
func (a App) isCapturingText() bool {
	if a.active == viewChat && !a.chat.streaming {
		return true
	}
	if a.active == viewModels && (a.models.mode == modePullInput) {
		return true
	}
	return false
}

func (a *App) handleGlobalKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch {
	case key_matches(msg, a.keys.Quit):
		a.quitting = true
		return tea.Quit, true
	case a.active == viewHelp:
		// Any key closes help.
		a.active = a.prevView
		return nil, true
	case key_matches(msg, a.keys.Help):
		a.prevView = a.active
		a.active = viewHelp
		return nil, true
	case key_matches(msg, a.keys.Chat):
		a.switchTo(viewChat)
		return nil, true
	case key_matches(msg, a.keys.Models):
		a.switchTo(viewModels)
		return refreshFor(viewModels, a.client), true
	case key_matches(msg, a.keys.Monitor):
		a.switchTo(viewMonitor)
		return refreshFor(viewMonitor, a.client), true
	case key_matches(msg, a.keys.Tab):
		a.cycleView(1)
		return refreshFor(a.active, a.client), true
	case key_matches(msg, a.keys.ShiftTab):
		a.cycleView(-1)
		return refreshFor(a.active, a.client), true
	case key_matches(msg, a.keys.Refresh):
		return refreshFor(a.active, a.client), true
	}
	return nil, false
}

func refreshFor(v view, client *api.Client) tea.Cmd {
	switch v {
	case viewModels:
		return loadModels(client)
	case viewMonitor:
		return loadRunning(client)
	default:
		return nil
	}
}

func (a *App) switchTo(v view) {
	a.active = v
}

func (a *App) cycleView(dir int) {
	// Cycle among the three main views (not help).
	n := 3
	a.active = view((int(a.active) + dir + n) % n)
}

func (a *App) resizeChildren() {
	bodyHeight := a.height - 4 // header + tabs + status + spacing
	if bodyHeight < 1 {
		bodyHeight = 1
	}
	a.chat.setSize(a.width, bodyHeight)
	a.models.setSize(a.width, bodyHeight)
	a.monitor.setSize(a.width, bodyHeight)
}

// View renders the full screen.
func (a App) View() string {
	if a.quitting {
		return "Thanks for using ollabox 👋\n"
	}
	if a.width == 0 {
		return "Starting ollabox…"
	}

	header := a.renderHeader()
	body := a.renderBody()
	status := a.renderStatusBar()

	return lipgloss.JoinVertical(lipgloss.Left, header, body, status)
}

func (a App) renderHeader() string {
	title := a.theme.Title.Render("ollabox")

	tabs := []string{}
	for _, v := range []view{viewChat, viewModels, viewMonitor} {
		label := fmt.Sprintf("%d %s", int(v)+1, v.String())
		if v == a.active {
			tabs = append(tabs, a.theme.ActiveTab.Render(label))
		} else {
			tabs = append(tabs, a.theme.Tab.Render(label))
		}
	}
	tabRow := strings.Join(tabs, "")

	// Connection badge on the right.
	var badge string
	if a.connected {
		badge = a.theme.StatusOK.Render("● connected")
		if a.version != "" {
			badge += a.theme.Faint.Render(" v" + a.version)
		}
	} else {
		badge = a.theme.StatusErr.Render("● offline")
	}

	left := lipgloss.JoinHorizontal(lipgloss.Center, title, "  ", tabRow)
	gap := a.width - lipgloss.Width(left) - lipgloss.Width(badge)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + badge + "\n" +
		a.theme.Faint.Render(strings.Repeat("─", max(1, a.width)))
}

func (a App) renderBody() string {
	switch a.active {
	case viewChat:
		return a.chat.View()
	case viewModels:
		return a.models.View()
	case viewMonitor:
		return a.monitor.View()
	case viewHelp:
		return a.renderHelp()
	}
	return ""
}

func (a App) renderStatusBar() string {
	var hints string
	switch a.active {
	case viewChat:
		hints = a.hint("enter", "send") + a.hint("ctrl+n", "new") + a.hint("esc", "stop")
	case viewModels:
		hints = a.hint("↑/↓", "move") + a.hint("enter", "activate") + a.hint("p", "pull") + a.hint("d", "delete")
	case viewMonitor:
		hints = a.hint("r", "refresh")
	}
	hints += a.hint("tab", "switch") + a.hint("?", "help") + a.hint("ctrl+c", "quit")

	if a.statusMsg != "" {
		return a.theme.Faint.Render(strings.Repeat("─", max(1, a.width))) + "\n" +
			a.theme.StatusErr.Render(" "+truncate(a.statusMsg, max(1, a.width-1)))
	}
	return a.theme.Faint.Render(strings.Repeat("─", max(1, a.width))) + "\n" +
		truncate(hints, max(1, a.width))
}

func (a App) hint(k, desc string) string {
	return a.theme.HelpKey.Render(" "+k) + " " + a.theme.HelpDesc.Render(desc) + " "
}

func (a App) renderHelp() string {
	section := func(title string, rows [][2]string) string {
		var b strings.Builder
		b.WriteString(a.theme.MsgRole.Render(title) + "\n")
		for _, r := range rows {
			b.WriteString("  " + a.theme.HelpKey.Render(padRight(r[0], 12)) +
				a.theme.HelpDesc.Render(r[1]) + "\n")
		}
		return b.String()
	}

	global := section("Global", [][2]string{
		{"1 / 2 / 3", "switch to Chat / Models / Monitor"},
		{"tab", "next view"},
		{"shift+tab", "previous view"},
		{"r", "refresh current view"},
		{"?", "toggle this help"},
		{"ctrl+c", "quit"},
	})
	chat := section("Chat", [][2]string{
		{"enter", "send message"},
		{"ctrl+n", "start a new conversation"},
		{"esc", "stop a streaming response"},
		{"↑/↓", "scroll the transcript"},
	})
	models := section("Models", [][2]string{
		{"↑/↓ or j/k", "move selection"},
		{"enter", "set the active chat model"},
		{"p", "pull a new model"},
		{"d", "delete the selected model"},
	})
	monitor := section("Monitor", [][2]string{
		{"r", "refresh running models now"},
		{"(auto)", "running models refresh every 3s"},
	})

	cols := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(max(20, a.width/2-2)).Render(global+"\n"+chat),
		lipgloss.NewStyle().Width(max(20, a.width/2-2)).Render(models+"\n"+monitor),
	)
	footer := a.theme.Faint.Render("\nollabox — a friendly terminal UI for Ollama. Press any key to close.")
	return "\n" + cols + footer
}
