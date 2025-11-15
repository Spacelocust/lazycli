package styles

import (
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
)

var (
	// Colors
	Primary     = lipgloss.Color("#7D56F4")
	Selected    = lipgloss.Color("#D75FD7") //170
	Secondary   = lipgloss.Color("#EE6FF8")
	Success     = lipgloss.Color("#02BA84")
	Warning     = lipgloss.Color("#FFAB00")
	Error       = lipgloss.Color("#FF4433")
	Subtle      = lipgloss.Color("#888888")
	ActiveDot   = "●"
	InactiveDot = "○"

	// Styles
	TitleStyle = lipgloss.NewStyle().
			MarginLeft(0)

	SelectedItemStyle = lipgloss.NewStyle().
				PaddingLeft(0).
				Background(Selected)

	ItemStyle = lipgloss.NewStyle().
			PaddingLeft(2)

	PaginationStyle = list.DefaultStyles().PaginationStyle.
			Foreground(lipgloss.AdaptiveColor{
			Light: "#909090",
			Dark:  "#626262",
		})

	HelpStyle = list.DefaultStyles().HelpStyle.
			PaddingLeft(2).
			PaddingBottom(1)

	ConfirmStyle = lipgloss.NewStyle().
			Padding(1, 2).
			Align(lipgloss.Center, lipgloss.Center).
			BorderStyle(lipgloss.RoundedBorder())
)
