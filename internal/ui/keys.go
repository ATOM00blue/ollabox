package ui

import "github.com/charmbracelet/bubbles/key"

// KeyMap defines every keybinding used across ollabox. Centralising them keeps
// the help screen in sync with actual behaviour.
type KeyMap struct {
	// Global navigation.
	Tab      key.Binding
	ShiftTab key.Binding
	Chat     key.Binding
	Models   key.Binding
	Monitor  key.Binding
	Help     key.Binding
	Quit     key.Binding
	Refresh  key.Binding

	// List navigation (models view).
	Up     key.Binding
	Down   key.Binding
	Enter  key.Binding
	Delete key.Binding
	Pull   key.Binding

	// Chat view.
	Send    key.Binding
	NewChat key.Binding
	Stop    key.Binding

	// Modal.
	Confirm key.Binding
	Cancel  key.Binding
}

// DefaultKeyMap returns the standard ollabox keybindings.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Tab: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "next view"),
		),
		ShiftTab: key.NewBinding(
			key.WithKeys("shift+tab"),
			key.WithHelp("shift+tab", "prev view"),
		),
		Chat: key.NewBinding(
			key.WithKeys("1"),
			key.WithHelp("1", "chat"),
		),
		Models: key.NewBinding(
			key.WithKeys("2"),
			key.WithHelp("2", "models"),
		),
		Monitor: key.NewBinding(
			key.WithKeys("3"),
			key.WithHelp("3", "monitor"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c", "ctrl+q"),
			key.WithHelp("ctrl+c", "quit"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "up"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "down"),
		),
		Enter: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "select"),
		),
		Delete: key.NewBinding(
			key.WithKeys("d", "delete"),
			key.WithHelp("d", "delete model"),
		),
		Pull: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "pull model"),
		),
		Send: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "send"),
		),
		NewChat: key.NewBinding(
			key.WithKeys("ctrl+n"),
			key.WithHelp("ctrl+n", "new chat"),
		),
		Stop: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "stop"),
		),
		Confirm: key.NewBinding(
			key.WithKeys("y", "enter"),
			key.WithHelp("y", "confirm"),
		),
		Cancel: key.NewBinding(
			key.WithKeys("n", "esc"),
			key.WithHelp("n/esc", "cancel"),
		),
	}
}
