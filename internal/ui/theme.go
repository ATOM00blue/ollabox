package ui

import "github.com/charmbracelet/lipgloss"

// Theme holds all the colours and reusable styles for the application. Keeping
// styling in one place makes the UI consistent and easy to retheme.
type Theme struct {
	Primary   lipgloss.Color
	Secondary lipgloss.Color
	Accent    lipgloss.Color
	Subtle    lipgloss.Color
	Muted     lipgloss.Color
	Error     lipgloss.Color
	Success   lipgloss.Color
	Warning   lipgloss.Color
	Text      lipgloss.Color
	Bg        lipgloss.Color

	Title       lipgloss.Style
	Tab         lipgloss.Style
	ActiveTab   lipgloss.Style
	StatusBar   lipgloss.Style
	StatusKey   lipgloss.Style
	StatusOK    lipgloss.Style
	StatusErr   lipgloss.Style
	HelpKey     lipgloss.Style
	HelpDesc    lipgloss.Style
	Panel       lipgloss.Style
	ErrorBox    lipgloss.Style
	UserMsg     lipgloss.Style
	AssistMsg   lipgloss.Style
	SystemMsg   lipgloss.Style
	MsgRole     lipgloss.Style
	Faint       lipgloss.Style
	SelectedRow lipgloss.Style
	Badge       lipgloss.Style
}

// NewTheme builds the default ollabox theme: a calm teal/indigo palette that
// reads well on both dark and light terminals.
func NewTheme() Theme {
	t := Theme{
		Primary:   lipgloss.Color("#7C3AED"), // violet
		Secondary: lipgloss.Color("#06B6D4"), // cyan
		Accent:    lipgloss.Color("#22D3EE"),
		Subtle:    lipgloss.Color("#6B7280"),
		Muted:     lipgloss.Color("#9CA3AF"),
		Error:     lipgloss.Color("#EF4444"),
		Success:   lipgloss.Color("#10B981"),
		Warning:   lipgloss.Color("#F59E0B"),
		Text:      lipgloss.Color("#E5E7EB"),
	}

	t.Title = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(t.Primary).
		Padding(0, 1)

	t.Tab = lipgloss.NewStyle().
		Foreground(t.Muted).
		Padding(0, 2)

	t.ActiveTab = lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(t.Secondary).
		Padding(0, 2)

	t.StatusBar = lipgloss.NewStyle().
		Foreground(t.Muted)

	t.StatusKey = lipgloss.NewStyle().
		Foreground(t.Accent).
		Bold(true)

	t.StatusOK = lipgloss.NewStyle().Foreground(t.Success).Bold(true)
	t.StatusErr = lipgloss.NewStyle().Foreground(t.Error).Bold(true)

	t.HelpKey = lipgloss.NewStyle().Foreground(t.Accent).Bold(true)
	t.HelpDesc = lipgloss.NewStyle().Foreground(t.Muted)

	t.Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Subtle).
		Padding(0, 1)

	t.ErrorBox = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Error).
		Foreground(t.Error).
		Padding(1, 2)

	t.UserMsg = lipgloss.NewStyle().Foreground(t.Text)
	t.AssistMsg = lipgloss.NewStyle().Foreground(t.Text)
	t.SystemMsg = lipgloss.NewStyle().Foreground(t.Warning).Italic(true)
	t.MsgRole = lipgloss.NewStyle().Bold(true)
	t.Faint = lipgloss.NewStyle().Foreground(t.Subtle)

	t.SelectedRow = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(t.Primary).
		Bold(true)

	t.Badge = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(t.Secondary).
		Padding(0, 1)

	return t
}

// RoleStyle returns the style and label used for a chat message role.
func (t Theme) RoleStyle(role string) (lipgloss.Style, string) {
	switch role {
	case "user":
		return lipgloss.NewStyle().Foreground(t.Accent).Bold(true), "you"
	case "assistant":
		return lipgloss.NewStyle().Foreground(t.Success).Bold(true), "ollama"
	case "system":
		return lipgloss.NewStyle().Foreground(t.Warning).Bold(true), "system"
	default:
		return t.MsgRole, role
	}
}
