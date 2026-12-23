package models

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Spacelocust/lazycli/internal/ui/keys"
)

// Settled Help overlay footer text. The scroll hint is added only during
// overflow.
const (
	overlayFooterBase   = "? / esc close • q quit • ctrl+c quit"
	overlayFooterScroll = "↑/↓ row • pgup/pgdn page"
	overlayColumnGap    = "  "
)

// openOverlay opens the Help overlay from idle with the overlay scroll reset
// to the top. Opening runs no action or refresh and preserves rows,
// selection, list scroll, and error state.
func (l *List) openOverlay() {
	l.overlay = true
	l.overlayScroll = 0
}

// closeOverlay dismisses the Help overlay and restores the unchanged List. A
// terminal resize that arrived while the overlay was open is applied to the
// underlying List here; Bubbles preserves the selected index across the
// resize, so the List does not move.
func (l *List) closeOverlay() {
	l.overlay = false
	l.overlayScroll = 0
	height := max(l.height-shortHelpHeight, 1)
	if l.list.Width() != l.width || l.list.Height() != height {
		l.list.SetWidth(l.width)
		l.list.SetHeight(height)
	}
}

// updateOverlayKey handles input while the Help overlay is open. Overlay
// controls take precedence over the suspended Profile bindings: ? and esc
// close, q quits, up/down scroll one wrapped row, and pgup/pgdown scroll one
// visible page. Every other key is consumed so Profile actions, refresh, and
// underlying navigation stay suspended.
func (l *List) updateOverlayKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "?", "esc":
		l.closeOverlay()
	case "q":
		l.cancel()
		return l, tea.Quit
	case "up":
		l.scrollOverlay(-1)
	case "down":
		l.scrollOverlay(1)
	case "pgup":
		_, bodyHeight, _ := l.overlayLayout()
		l.scrollOverlay(-bodyHeight)
	case "pgdown":
		_, bodyHeight, _ := l.overlayLayout()
		l.scrollOverlay(bodyHeight)
	}
	return l, nil
}

// scrollOverlay moves the overlay scroll by delta wrapped rows and clamps it
// at the boundaries. Without overflow the maximum offset is zero, so
// scrolling only moves during overflow.
func (l *List) scrollOverlay(delta int) {
	l.overlayScroll += delta
	l.clampOverlayScroll()
}

// clampOverlayScroll clamps the overlay scroll into the valid range for the
// current terminal size.
func (l *List) clampOverlayScroll() {
	_, _, maxScroll := l.overlayLayout()
	l.overlayScroll = min(max(l.overlayScroll, 0), maxScroll)
}

// overlayView renders the full-screen Help overlay: an existing action or
// refresh error as a full-width banner on top, the wrapped full-help rows
// below it, and the settled footer pinned to the bottom.
func (l *List) overlayView() string {
	lines, bodyHeight, maxScroll := l.overlayLayout()
	scroll := min(max(l.overlayScroll, 0), maxScroll)
	width := max(l.width, 1)

	body := make([]string, 0, bodyHeight)
	end := min(scroll+bodyHeight, len(lines))
	body = append(body, lines[scroll:end]...)
	for len(body) < bodyHeight {
		body = append(body, "")
	}

	parts := make([]string, 0, 3)
	if banner := l.overlayBanner(); banner != "" {
		parts = append(parts, banner)
	}
	parts = append(parts, strings.Join(body, "\n"))
	parts = append(parts, l.overlayFooter(len(lines) > bodyHeight, width))
	return strings.Join(parts, "\n")
}

// overlayLayout returns the wrapped full-help display lines at the current
// width, the visible body height between the banner and the footer, and the
// maximum scroll offset.
func (l *List) overlayLayout() (lines []string, bodyHeight, maxScroll int) {
	lines = l.overlayLines()
	width := max(l.width, 1)
	bannerHeight := 0
	if banner := l.overlayBanner(); banner != "" {
		bannerHeight = lipgloss.Height(banner)
	}
	footerHeight := lipgloss.Height(l.overlayFooter(false, width))
	bodyHeight = max(l.height-bannerHeight-footerHeight, 1)
	if len(lines) > bodyHeight {
		// Overflow adds the scroll hint to the footer, which may wrap to
		// another line at narrow widths and shrink the body further.
		footerHeight = lipgloss.Height(l.overlayFooter(true, width))
		bodyHeight = max(l.height-bannerHeight-footerHeight, 1)
	}
	maxScroll = max(0, len(lines)-bodyHeight)
	return lines, bodyHeight, maxScroll
}

// overlayBanner renders an existing action or refresh error as a full-width
// banner above the overlay. While the overlay is open the refresh key is
// suspended, so the banner carries the error heading only; dismissal restores
// the complete unchanged error view with its settled retry instructions.
func (l *List) overlayBanner() string {
	if l.err == nil {
		return ""
	}
	text := "Error: " + l.err.Error()
	if l.actionErr {
		text = "Action error: " + l.err.Error()
	}
	return lipgloss.NewStyle().Width(max(l.width, 1)).Bold(true).Render(text)
}

// overlayFooter renders the settled footer, adding the scroll hint only
// during overflow.
func (l *List) overlayFooter(overflow bool, width int) string {
	text := overlayFooterBase
	if overflow {
		text += " • " + overlayFooterScroll
	}
	return lipgloss.NewStyle().Width(width).Render(text)
}

// overlayLines returns the full-help display lines at the current width. The
// entries are the merged keys model entries enabled in the underlying idle
// List, evaluated at render time; modal suspension hides nothing. Each entry
// renders as key / help-or-command / command / confirmation columns, and rows
// that exceed the terminal width wrap without dropping columns.
func (l *List) overlayLines() []string {
	defaults := l.keys.CoreFullHelpEntries()
	defaults = append(defaults, keys.BubblesEntries(l.list.KeyMap)...)
	entries := l.actions.EnabledFullHelp(defaults)

	rows := make([]keys.HelpRow, 0, len(entries))
	var keyWidth, helpWidth, commandWidth int
	for _, e := range entries {
		row := e.HelpRow()
		rows = append(rows, row)
		keyWidth = max(keyWidth, lipgloss.Width(row.Key))
		helpWidth = max(helpWidth, lipgloss.Width(row.HelpOrCommand))
		commandWidth = max(commandWidth, lipgloss.Width(row.Command))
	}

	width := max(l.width, 1)
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		line := padCell(row.Key, keyWidth) + overlayColumnGap +
			padCell(row.HelpOrCommand, helpWidth) + overlayColumnGap +
			padCell(row.Command, commandWidth) + overlayColumnGap +
			row.Confirm
		if lipgloss.Width(line) <= width {
			lines = append(lines, line)
			continue
		}
		lines = append(lines, wrapLine(line, width)...)
	}
	return lines
}

// padCell right-pads s with spaces to the given display width.
func padCell(s string, width int) string {
	if pad := width - lipgloss.Width(s); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}
	return s
}

// wrapLine wraps s to lines of at most width display cells, breaking at
// spaces when possible and splitting words that exceed a full line, without
// dropping content.
func wrapLine(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	if lipgloss.Width(s) <= width {
		return []string{s}
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{s}
	}
	var lines []string
	var cur strings.Builder
	curWidth := 0
	flush := func() {
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
			cur.Reset()
			curWidth = 0
		}
	}
	for _, word := range words {
		for lipgloss.Width(word) > width {
			// The word alone exceeds a full line: emit the largest fitting
			// prefix as its own line and continue with the remainder.
			flush()
			prefix, rest := splitWidth(word, width)
			lines = append(lines, prefix)
			word = rest
		}
		w := lipgloss.Width(word)
		if curWidth > 0 && curWidth+1+w > width {
			flush()
		}
		if curWidth > 0 {
			cur.WriteByte(' ')
			curWidth++
		}
		cur.WriteString(word)
		curWidth += w
	}
	flush()
	return lines
}

// splitWidth splits s into the largest prefix with display width at most
// width and the remaining suffix. A single rune wider than width is kept
// whole so the split always makes progress.
func splitWidth(s string, width int) (string, string) {
	w := 0
	for i, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width && i > 0 {
			return s[:i], s[i:]
		}
		w += rw
	}
	return s, ""
}
