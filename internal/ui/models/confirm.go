package models

import (
	"github.com/Spacelocust/lazycli/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

type Confirm struct {
	message   string
	confirmed bool
}

type ConfirmMsg struct {
	Confirmed bool
}

func NewConfirm(message string) Confirm {
	return Confirm{
		message: message,
	}
}

func (c Confirm) Init() tea.Cmd {
	return nil
}

func (c Confirm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "y", "Y", "enter":
			return c, func() tea.Msg {
				return ConfirmMsg{Confirmed: true}
			}
		case "n", "N", "esc":
			return c, func() tea.Msg {
				return ConfirmMsg{Confirmed: false}
			}
		}
	}
	return c, nil
}

func (c Confirm) View() string {
	return ui.ConfirmStyle.Render(c.message + " (y/n)")
}

func (c *Confirm) Open()  {}
func (c *Confirm) Close() {}
