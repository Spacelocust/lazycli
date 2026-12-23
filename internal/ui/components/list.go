package components

import (
	"fmt"
	"io"

	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

// Row is one opaque line of command output.
type Row string

func (r Row) FilterValue() string { return string(r) }

type rowDelegate struct{}

func (d rowDelegate) Height() int                             { return 1 }
func (d rowDelegate) Spacing() int                            { return 0 }
func (d rowDelegate) Update(_ tea.Msg, _ *list.Model) tea.Cmd { return nil }
func (d rowDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	row, ok := listItem.(Row)
	if !ok {
		return
	}
	if index == m.Index() {
		// The bubbles list.ItemDelegate signature lets Render return no
		// error, and w is the framework's strings.Builder render buffer,
		// whose writes never fail, so there is nothing to handle.
		_, _ = fmt.Fprint(w, ui.SelectedItemStyle.Render("> "+string(row)))
		return
	}
	_, _ = fmt.Fprint(w, ui.ItemStyle.Render(string(row)))
}

func NewListModel(rows []list.Item, width, height int) list.Model {
	l := list.New(rows, rowDelegate{}, width, height)
	l.SetShowTitle(false)

	l.Paginator.ActiveDot = ui.ActiveDot
	l.Paginator.InactiveDot = ui.InactiveDot

	l.Styles.PaginationStyle = ui.PaginationStyle
	l.Styles.HelpStyle = ui.HelpStyle
	l.Styles.Title = ui.TitleStyle

	return l
}
