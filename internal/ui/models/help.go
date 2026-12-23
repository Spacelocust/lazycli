package models

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"

	"github.com/Spacelocust/lazycli/internal/ui"
)

// shortHelpHeight is the vertical space the List's own short help line
// occupies, including its style padding.
var shortHelpHeight = lipgloss.Height(ui.HelpStyle.Render("x"))

// shortHelpPadding is the horizontal style padding around the short help text.
var shortHelpPadding = ui.HelpStyle.GetPaddingLeft() + ui.HelpStyle.GetPaddingRight()

// shortHelpLine renders the short help for the current phase. Idle shows the
// Profile plus core entries in merged order on one line. The busy phases hide
// the unavailable Profile, refresh, and help entries and retain only
// phase-appropriate instructions; during handoff the interactive child owns
// terminal input, so no List quit keys are advertised.
func (l *List) shortHelpLine() string {
	switch l.phase {
	case phaseRefreshing:
		return "refreshing… • q quit • ctrl+c quit"
	case phaseRunning:
		return "running… • q quit • ctrl+c quit"
	case phaseHandoff:
		return "interactive action running…"
	default:
		return joinHelp(l.actions.ShortHelp(), l.helpWidth)
	}
}

// joinHelp renders one help line of "key label" entries separated by " • ".
// When the next entry would exceed width, the line truncates at the last
// entry that fits and ends with an ellipsis.
func joinHelp(bindings []key.Binding, width int) string {
	var b strings.Builder
	total := 0
	for _, binding := range bindings {
		if !binding.Enabled() {
			continue
		}
		item := binding.Help().Key + " " + binding.Help().Desc
		sep := ""
		if total > 0 {
			sep = " • "
		}
		w := lipgloss.Width(sep + item)
		if width > 0 && total+w > width {
			tail := " …"
			if total == 0 {
				tail = "…"
			}
			switch {
			case total+lipgloss.Width(tail) <= width:
				b.WriteString(tail)
			case total < width:
				b.WriteString("…")
			}
			return b.String()
		}
		b.WriteString(sep)
		b.WriteString(item)
		total += w
	}
	return b.String()
}
