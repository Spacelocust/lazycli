package models

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/Spacelocust/lazycli/internal/tools"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/Spacelocust/lazycli/internal/ui/keys"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

type MainModel struct {
	list         list.Model
	keys         *keys.ListKeyMap
	cmd          *tools.Cmd
	confirmModel *ConfirmModel
	itemToDelete string
}

func NewMain(c *tools.Cmd) MainModel {
	l := components.NewList([]list.Item{}, 80, 30)

	lk := keys.NewListKeyMap()
	l.AdditionalFullHelpKeys = func() []key.Binding {
		return []key.Binding{
			lk.OpenEditor,
		}
	}

	return MainModel{
		list: l,
		keys: lk,
		cmd:  c,
	}
}

func (m *MainModel) Refresh() tea.Msg {
	output, err := m.cmd.ExecAndCaptureLines()
	if err != nil {
		return ui.ErrorMsg{Err: err}
	}

	// Convert []string into []list.Item
	items := tools.Map(output, func(i string) list.Item {
		return components.Item(i)
	})

	return ui.UpdateMsg[[]list.Item]{Value: items}
}

func OpenInEditor(path string) tea.Cmd {
	return tea.ExecProcess(exec.Command("nano", path), func(err error) tea.Msg {
		return ui.ErrorMsg{Err: err}
	})
}

func DeleteFile(path string) tea.Msg {
	output, err := exec.Command("rm", path).CombinedOutput()

	if err != nil && len(output) > 0 {
		return ui.ErrorMsg{Err: fmt.Errorf("%v: %s", err, string(output))}
	}

	return ui.ErrorMsg{Err: err}
}

func (m *MainModel) Init() tea.Cmd {
	return m.Refresh
}

func (m *MainModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	// If confirm dialog is active, delegate to it
	if m.confirmModel != nil {
		switch msg := msg.(type) {
		case ConfirmMsg:
			m.confirmModel = nil
			if msg.Confirmed {
				return m, tea.Batch(func() tea.Msg { return DeleteFile(m.itemToDelete) }, m.Refresh)
			}
			return m, nil
		default:
			newConfirm, cmd := m.confirmModel.Update(msg)
			if conf, ok := newConfirm.(ConfirmModel); ok {
				*m.confirmModel = conf
			}
			return m, cmd
		}
	}

	if m.list.FilterState() != list.Filtering {
		switch msg := msg.(type) {
		case ui.ErrorMsg:
			if msg.Err != nil {
				return m, tea.Quit
			}
			return m, nil
		case ui.UpdateMsg[[]list.Item]:
			m.list.SetItems(msg.Value)
		case tea.WindowSizeMsg:
			m.list.SetWidth(msg.Width)
			return m, nil
		case tea.KeyMsg:
			switch {
			case key.Matches(msg, m.keys.OpenEditor):
				if selectedItem, ok := m.list.SelectedItem().(components.Item); ok {
					path := strings.Fields(string(selectedItem))[8]
					return m, OpenInEditor(path)
				}
				return m, nil

			case key.Matches(msg, m.keys.Delete):
				if selectedItem, ok := m.list.SelectedItem().(components.Item); ok {
					path := strings.Fields(string(selectedItem))[8]
					confirmModel := NewConfirm("Delete this item?")
					m.confirmModel = &confirmModel
					m.itemToDelete = path
				}
				return m, nil
			}
		}
	}

	newList, cmd := m.list.Update(msg)
	m.list = newList
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func (m *MainModel) View() string {
	view := m.list.View()

	if m.confirmModel != nil {
		view = m.confirmModel.View()
	}

	return view
}
