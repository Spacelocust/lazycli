package list

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

const listHeight = 14
const defaultWidth = 20

type model struct {
	list      list.Model
	statusMsg string
	isError   bool
	width     int
	height    int
}

// DONE
func initialModel(l list.Model) model {
	l.SetShowStatusBar(false)
	l.SetShowTitle(false)

	return model{
		list: l,
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

type ErrorMsg struct{ err error }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case ErrorMsg:
		m.statusMsg = onError(msg.err)
		return m, nil
	case tea.WindowSizeMsg:
		m.list.SetWidth(msg.Width)
		return m, nil
	case tea.KeyMsg:
		switch keypress := msg.String(); keypress {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "e":
			if selectedItem, ok := m.list.SelectedItem().(item); ok {
				path := strings.Fields(string(selectedItem))[8]
				return m, openEditor(path)
			}
			return m, nil
		case "r":
			selectedItem, ok := m.list.SelectedItem().(item)
			if ok {
				return m, func() tea.Msg {
					path := strings.Fields(string(selectedItem))[8]
					cmd := exec.Command("rmdir", path)
					output, err := cmd.CombinedOutput()

					if err != nil {
						if len(output) > 0 {
							return ErrorMsg{err: fmt.Errorf("%v: %s", err, string(output))}
						}
						return ErrorMsg{err: err}
					}
					return ErrorMsg{err: nil}
				}
			}
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m model) View() string {
	return m.list.View()
}

func Show(items []string) {
	listItems := []list.Item{}
	for _, i := range items {
		listItems = append(listItems, item(i))
	}
	l := list.New(listItems, itemDelegate{}, defaultWidth, listHeight)
	if _, err := tea.NewProgram(initialModel(l), tea.WithAltScreen()).Run(); err != nil {
		fmt.Println("Error running program:", err)
		os.Exit(1)
	}
}
