package models

import (
	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/Spacelocust/lazycli/internal/ui/keys"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

type List struct {
	list        list.Model
	keys        *keys.ListKeyMap
	cmd         command.Cmd
	runner      command.Runner
	linesToSkip int
	err         error
}

func NewList(c command.Cmd, runner command.Runner, linesToSkip int) *List {
	l := components.NewListModel([]list.Item{}, 80, 30)
	l.SetFilteringEnabled(false)
	lk := keys.NewListKeyMap()
	helpKeys := func() []key.Binding { return []key.Binding{lk.Refresh} }
	l.AdditionalShortHelpKeys = helpKeys
	l.AdditionalFullHelpKeys = helpKeys

	return &List{
		list:        l,
		keys:        &lk,
		cmd:         c,
		runner:      runner,
		linesToSkip: linesToSkip,
	}
}

func (l *List) Init() tea.Cmd {
	return l.Refresh
}

func (l *List) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.ErrorMsg:
		l.err = msg.Err
		return l, nil
	case ui.UpdateMsg[[]list.Item]:
		l.err = nil
		return l, l.list.SetItems(msg.Value)
	case tea.WindowSizeMsg:
		l.list.SetWidth(msg.Width)
		l.list.SetHeight(msg.Height)
		return l, nil
	case tea.KeyMsg:
		if key.Matches(msg, l.keys.Refresh) {
			return l, l.Refresh
		}
	}

	newList, cmd := l.list.Update(msg)
	l.list = newList
	return l, cmd
}

func (l *List) View() string {
	if l.err != nil {
		return "Error: " + l.err.Error() + "\n\nPress r to retry, q to quit."
	}
	return l.list.View()
}

func (l *List) Refresh() tea.Msg {
	output, err := l.runner.CaptureLines(l.cmd)
	if err != nil {
		return ui.ErrorMsg{Err: err}
	}

	skip := min(max(l.linesToSkip, 0), len(output))
	rows := make([]list.Item, len(output)-skip)
	for i, line := range output[skip:] {
		rows[i] = components.Row(line)
	}

	return ui.UpdateMsg[[]list.Item]{Value: rows}
}
