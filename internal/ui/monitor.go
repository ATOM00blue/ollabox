package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/ATOM00blue/ollabox/internal/api"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// monitorModel implements the live resource-monitoring screen, showing models
// currently loaded into memory and their RAM/VRAM split.
type monitorModel struct {
	theme   Theme
	keys    KeyMap
	client  *api.Client
	running []api.RunningModel
	loading bool
	err     string
	width   int
	height  int
	lastUpd time.Time
}

func newMonitorModel(theme Theme, keys KeyMap, client *api.Client) monitorModel {
	return monitorModel{
		theme:   theme,
		keys:    keys,
		client:  client,
		loading: true,
	}
}

func (m *monitorModel) setSize(width, height int) {
	m.width = width
	m.height = height
}

func (m monitorModel) Update(msg tea.Msg) (monitorModel, tea.Cmd) {
	switch msg := msg.(type) {
	case psMsg:
		m.loading = false
		m.lastUpd = time.Now()
		if msg.err != nil {
			m.err = friendlyError(msg.err)
			m.running = nil
			return m, nil
		}
		m.err = ""
		m.running = msg.models
		return m, nil
	}
	return m, nil
}

func (m monitorModel) View() string {
	if m.loading && len(m.running) == 0 && m.err == "" {
		return "\n  Loading running models…"
	}
	if m.err != "" {
		return "\n" + m.theme.ErrorBox.Render(m.err) +
			"\n\n  Press " + m.theme.HelpKey.Render("r") + " to retry."
	}
	if len(m.running) == 0 {
		return "\n  No models are currently loaded.\n\n  " +
			m.theme.Faint.Render("Start a chat (view 1) and a model will appear here with its RAM/VRAM usage.")
	}

	var b strings.Builder

	var totalSize, totalVRAM int64
	for _, r := range m.running {
		totalSize += r.Size
		totalVRAM += r.SizeVRAM
	}
	summary := fmt.Sprintf("  %d model(s) loaded · total %s · VRAM %s · RAM %s",
		len(m.running),
		api.HumanBytes(totalSize),
		api.HumanBytes(totalVRAM),
		api.HumanBytes(totalSize-totalVRAM))
	b.WriteString(m.theme.Badge.Render("RUNNING") + " " +
		m.theme.Faint.Render(strings.TrimSpace(summary)) + "\n\n")

	barWidth := min(28, max(10, m.width-50))
	for _, r := range m.running {
		processor := processorLabel(r)
		expires := ""
		if !r.ExpiresAt.IsZero() {
			expires = "unloads in " + api.HumanDuration(time.Until(r.ExpiresAt))
		}

		title := m.theme.MsgRole.Render(r.Name)
		meta := m.theme.Faint.Render(fmt.Sprintf("%s · %s · %s",
			api.HumanBytes(r.Size),
			processor,
			expires))

		vramPct := r.VRAMPercent()
		bar := progressBar(vramPct/100, barWidth)
		barColored := lipgloss.NewStyle().Foreground(m.theme.Secondary).Render(bar)
		usage := fmt.Sprintf("  VRAM [%s] %3.0f%%  (%s GPU / %s CPU)",
			barColored, vramPct,
			api.HumanBytes(r.SizeVRAM),
			api.HumanBytes(r.SizeRAM()))

		b.WriteString("  " + title + "  " + meta + "\n")
		b.WriteString(usage + "\n\n")
	}

	if !m.lastUpd.IsZero() {
		b.WriteString("  " + m.theme.Faint.Render(
			fmt.Sprintf("auto-refreshing · last update %s · press r to refresh now",
				m.lastUpd.Format("15:04:05"))))
	}
	return b.String()
}

// processorLabel describes where a model is running based on its VRAM split.
func processorLabel(r api.RunningModel) string {
	pct := r.VRAMPercent()
	switch {
	case r.SizeVRAM == 0:
		return "100% CPU"
	case pct >= 99.5:
		return "100% GPU"
	default:
		return fmt.Sprintf("%.0f%% GPU / %.0f%% CPU", pct, 100-pct)
	}
}
