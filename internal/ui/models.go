package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/ATOM00blue/ollabox/internal/api"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// modelsMode tracks which interactive sub-state the models view is in.
type modelsMode int

const (
	modeBrowse modelsMode = iota
	modeConfirmDelete
	modePullInput
	modePulling
)

// modelsModel implements the model-management screen.
type modelsModel struct {
	theme  Theme
	keys   KeyMap
	client *api.Client

	models  []api.Model
	cursor  int
	active  string // currently selected/active model name
	mode    modelsMode
	width   int
	height  int
	loading bool
	err     string
	notice  string

	pullInput   textinput.Model
	pullName    string
	pullStatus  string
	pullPercent float64
	pullSub     chan pullProgressMsg
	pullCtx     context.Context // active pull context (for the progress waiter)
	pullCancel  context.CancelFunc
	spinner     spinner.Model
}

func newModelsModel(theme Theme, keys KeyMap, client *api.Client) modelsModel {
	ti := textinput.New()
	ti.Placeholder = "e.g. llama3.2  or  qwen2.5:7b"
	ti.CharLimit = 128
	ti.Width = 40

	sp := spinner.New()
	sp.Spinner = spinner.Line
	sp.Style = lipgloss.NewStyle().Foreground(theme.Accent)

	return modelsModel{
		theme:     theme,
		keys:      keys,
		client:    client,
		loading:   true,
		pullInput: ti,
		pullSub:   make(chan pullProgressMsg, 64),
		spinner:   sp,
	}
}

func (m *modelsModel) setSize(width, height int) {
	m.width = width
	m.height = height
}

// activeModel returns the name of the model under the cursor, or "".
func (m modelsModel) modelUnderCursor() string {
	if m.cursor >= 0 && m.cursor < len(m.models) {
		return m.models[m.cursor].Name
	}
	return ""
}

func (m modelsModel) Update(msg tea.Msg) (modelsModel, tea.Cmd, string) {
	// The third return value is a newly-activated model name (or "") so the root
	// can route it to the chat view.
	switch msg := msg.(type) {
	case modelsMsg:
		m.loading = false
		if msg.err != nil {
			m.err = friendlyError(msg.err)
			m.models = nil
			return m, nil, ""
		}
		m.err = ""
		m.models = msg.models
		sort.Slice(m.models, func(i, j int) bool {
			return m.models[i].Name < m.models[j].Name
		})
		if m.cursor >= len(m.models) {
			m.cursor = max(0, len(m.models)-1)
		}
		// Default the active model to the first one if none chosen yet.
		if m.active == "" && len(m.models) > 0 {
			m.active = m.models[0].Name
		}
		return m, nil, ""

	case deleteDoneMsg:
		m.mode = modeBrowse
		if msg.err != nil {
			m.err = friendlyError(msg.err)
		} else {
			m.notice = fmt.Sprintf("Deleted %s", msg.model)
			m.loading = true
			return m, loadModels(m.client), ""
		}
		return m, nil, ""

	case pullProgressMsg:
		if m.mode == modePulling && m.pullCtx != nil {
			m.pullStatus = msg.progress.Status
			if p := msg.progress.Percent(); p > 0 {
				m.pullPercent = p
			}
			return m, waitForPullProgress(m.pullSub, m.pullCtx), ""
		}
		return m, nil, ""

	case streamClosedMsg:
		// The progress waiter unblocked because the pull context was cancelled;
		// pullDoneMsg drives the final state.
		return m, nil, ""

	case pullDoneMsg:
		m.mode = modeBrowse
		if m.pullCancel != nil {
			m.pullCancel()
			m.pullCancel = nil
		}
		m.pullCtx = nil
		if msg.err != nil {
			m.err = friendlyError(msg.err)
		} else {
			m.notice = fmt.Sprintf("Pulled %s", msg.model)
			m.loading = true
			return m, loadModels(m.client), ""
		}
		return m, nil, ""

	case spinner.TickMsg:
		if m.mode == modePulling {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd, ""
		}
		return m, nil, ""

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil, ""
}

func (m modelsModel) handleKey(msg tea.KeyMsg) (modelsModel, tea.Cmd, string) {
	switch m.mode {
	case modeConfirmDelete:
		switch {
		case key_matches(msg, m.keys.Confirm):
			name := m.modelUnderCursor()
			if name == "" {
				m.mode = modeBrowse
				return m, nil, ""
			}
			return m, deleteModel(m.client, name), ""
		case key_matches(msg, m.keys.Cancel):
			m.mode = modeBrowse
			return m, nil, ""
		}
		return m, nil, ""

	case modePullInput:
		switch msg.String() {
		case "enter":
			name := strings.TrimSpace(m.pullInput.Value())
			if name == "" {
				m.mode = modeBrowse
				return m, nil, ""
			}
			return m, m.startPull(name), ""
		case "esc":
			m.mode = modeBrowse
			m.pullInput.Blur()
			return m, nil, ""
		}
		var cmd tea.Cmd
		m.pullInput, cmd = m.pullInput.Update(msg)
		return m, cmd, ""

	case modePulling:
		if msg.String() == "esc" {
			if m.pullCancel != nil {
				m.pullCancel()
			}
		}
		return m, nil, ""

	default: // modeBrowse
		m.notice = ""
		switch {
		case key_matches(msg, m.keys.Up):
			if m.cursor > 0 {
				m.cursor--
			}
		case key_matches(msg, m.keys.Down):
			if m.cursor < len(m.models)-1 {
				m.cursor++
			}
		case key_matches(msg, m.keys.Enter):
			name := m.modelUnderCursor()
			if name != "" {
				m.active = name
				m.notice = fmt.Sprintf("Active model set to %s", name)
				return m, nil, name
			}
		case key_matches(msg, m.keys.Delete):
			if m.modelUnderCursor() != "" {
				m.mode = modeConfirmDelete
			}
		case key_matches(msg, m.keys.Pull):
			m.mode = modePullInput
			m.pullInput.SetValue("")
			m.pullInput.Focus()
			return m, textinput.Blink, ""
		}
		return m, nil, ""
	}
}

func (m *modelsModel) startPull(name string) tea.Cmd {
	m.mode = modePulling
	m.pullName = name
	m.pullStatus = "starting…"
	m.pullPercent = 0
	m.err = ""
	m.pullInput.Blur()
	ctx, cancel := context.WithCancel(context.Background())
	m.pullCtx = ctx
	m.pullCancel = cancel
	return tea.Batch(
		m.spinner.Tick,
		streamPull(m.client, name, m.pullSub, ctx),
		waitForPullProgress(m.pullSub, ctx),
	)
}

func (m modelsModel) View() string {
	switch m.mode {
	case modePullInput:
		return m.viewPullInput()
	case modePulling:
		return m.viewPulling()
	default:
		return m.viewList()
	}
}

func (m modelsModel) viewList() string {
	var b strings.Builder

	if m.loading && len(m.models) == 0 {
		return "\n  Loading models…"
	}
	if m.err != "" {
		return "\n" + m.theme.ErrorBox.Render(m.err) +
			"\n\n  Press " + m.theme.HelpKey.Render("r") + " to retry."
	}
	if len(m.models) == 0 {
		return "\n  No models installed.\n\n  Press " +
			m.theme.HelpKey.Render("p") + " to pull one (e.g. llama3.2)."
	}

	// Column widths.
	nameW := 34
	sizeW := 12
	paramW := 10
	quantW := 12

	header := lipgloss.NewStyle().Bold(true).Foreground(m.theme.Muted).Render(
		"  " + padRight("NAME", nameW) + padRight("SIZE", sizeW) +
			padRight("PARAMS", paramW) + padRight("QUANT", quantW) + "MODIFIED")
	b.WriteString(header + "\n")

	for i, mod := range m.models {
		marker := "  "
		if mod.Name == m.active {
			marker = m.theme.StatusOK.Render("● ")
		}
		row := padRight(mod.Name, nameW) +
			padRight(api.HumanBytes(mod.Size), sizeW) +
			padRight(orDash(mod.Details.ParameterSize), paramW) +
			padRight(orDash(mod.Details.QuantizationLevel), quantW) +
			api.RelativeTime(mod.ModifiedAt)
		if i == m.cursor {
			b.WriteString(marker + m.theme.SelectedRow.Render(padRight(row, m.width-4)))
		} else {
			b.WriteString(marker + row)
		}
		b.WriteString("\n")
	}

	if m.notice != "" {
		b.WriteString("\n  " + m.theme.StatusOK.Render(m.notice))
	}
	b.WriteString("\n\n  " + m.theme.Faint.Render(
		fmt.Sprintf("%d models · ● = active · enter: set active · p: pull · d: delete · r: refresh",
			len(m.models))))
	return b.String()
}

func (m modelsModel) viewPullInput() string {
	box := m.theme.Panel.Width(min(60, m.width-4)).Render(
		m.theme.MsgRole.Render("Pull a model") + "\n\n" +
			"Enter a model name from the Ollama library:\n\n" +
			m.pullInput.View() + "\n\n" +
			m.theme.Faint.Render("enter: pull · esc: cancel"))
	return "\n" + box
}

func (m modelsModel) viewPulling() string {
	barWidth := min(40, m.width-20)
	if barWidth < 10 {
		barWidth = 10
	}
	bar := progressBar(m.pullPercent, barWidth)
	pct := fmt.Sprintf("%3.0f%%", m.pullPercent*100)
	body := fmt.Sprintf("%s Pulling %s\n\n[%s] %s\n\n%s\n\n%s",
		m.spinner.View(),
		m.theme.MsgRole.Render(m.pullName),
		bar, pct,
		m.theme.Faint.Render(m.pullStatus),
		m.theme.Faint.Render("esc: cancel"))
	return "\n" + m.theme.Panel.Width(min(60, m.width-4)).Render(body)
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
