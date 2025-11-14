package models

import (
	"github.com/Spacelocust/lazycli/internal/tools"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

type MainModel struct {
	list list.Model
	cmd  tools.Cmd
}

func NewMain(c tools.Cmd) MainModel {
	return MainModel{
		list: components.NewList([]list.Item{
			components.Item("test"),
		}, 20, 14),
		cmd: c,
	}
}

func (m *MainModel) Init() tea.Cmd {
	return func() tea.Msg {
		return m.cmd.AsyncExecCommand()
	}
}

func (m *MainModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tools.CommandResult:
		if msg.Err != nil {
			return m, tea.Quit
		} else {
			m.list.SetItems(msg.Output)
		}
	case tea.WindowSizeMsg:
		m.list.SetWidth(msg.Width)
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *MainModel) View() string {
	return m.list.View()
}
