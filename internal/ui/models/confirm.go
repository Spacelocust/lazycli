package models

import (
	"github.com/Spacelocust/lazycli/internal/ui/styles"
	tea "github.com/charmbracelet/bubbletea"
)

type ConfirmModel struct {
	message   string
	confirmed bool
}

type ConfirmMsg struct {
	Confirmed bool
}

func NewConfirm(message string) ConfirmModel {
	return ConfirmModel{
		message: message,
	}
}

func (m ConfirmModel) Init() tea.Cmd {
	return nil
}

func (m ConfirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "y", "Y", "enter":
			return m, func() tea.Msg {
				return ConfirmMsg{Confirmed: true}
			}
		case "n", "N", "esc":
			return m, func() tea.Msg {
				return ConfirmMsg{Confirmed: false}
			}
		}
	}
	return m, nil
}

func (m ConfirmModel) View() string {
	return styles.ConfirmStyle.Render(m.message + " (y/n)")
}
