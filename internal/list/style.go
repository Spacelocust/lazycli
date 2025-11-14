package list

import (
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
)

type Styles struct {
	Title        lipgloss.Style
	Item         lipgloss.Style
	SelectedItem lipgloss.Style
	Pagination   lipgloss.Style
	Help         lipgloss.Style
}

// TODO refacto into var
var styles = Styles{
	Title:        lipgloss.NewStyle().MarginLeft(2),
	Item:         lipgloss.NewStyle().PaddingLeft(2),
	SelectedItem: lipgloss.NewStyle().PaddingLeft(0).Background(lipgloss.Color("170")),
	Pagination: list.DefaultStyles().PaginationStyle.PaddingLeft(2).Foreground(lipgloss.AdaptiveColor{
		Light: "#909090",
		Dark:  "#626262",
	}),
	Help: list.DefaultStyles().HelpStyle.PaddingLeft(2).PaddingBottom(1),
}
