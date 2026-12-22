package keys

import (
	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/config"
)

// Entry is one Profile Key binding with the metadata action dispatch,
// confirmation, and help need.
type Entry struct {
	Binding     key.Binding
	Label       string
	Command     string
	Confirm     bool
	Interactive bool
}

// Model matches Profile Key bindings for action dispatch. The List checks
// Profile action matching before core defaults and Bubbles defaults.
type Model struct {
	actions []Entry
}

// NewModel builds the action-matching model for a Profile's Key bindings in
// config order.
func NewModel(profile config.Profile) Model {
	m := Model{}
	for _, binding := range profile.KeyBindings {
		label := ""
		if binding.Label != nil {
			label = *binding.Label
		}
		m.actions = append(m.actions, Entry{
			Binding:     key.NewBinding(key.WithKeys(binding.Key), key.WithHelp(binding.Key, label)),
			Label:       label,
			Command:     binding.Command,
			Confirm:     binding.Confirm,
			Interactive: binding.Interactive,
		})
	}
	return m
}

// ActionFor returns the Profile Key binding matching the key message, if any.
// Matching is case-sensitive and uses the exact Bubble Tea key names.
func (m Model) ActionFor(msg tea.KeyMsg) (Entry, bool) {
	for _, entry := range m.actions {
		if key.Matches(msg, entry.Binding) {
			return entry, true
		}
	}
	return Entry{}, false
}
