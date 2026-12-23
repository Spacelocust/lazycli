package models_test

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/models"
)

// overlayProfile is the current config.yml Profile shape: conflicted d and u
// bindings in their pagination slots plus a new o binding.
func overlayProfile() config.Profile {
	deleteLabel, moveLabel := "delete", "move"
	return config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Label: &deleteLabel, Command: "rm -rf $0", Confirm: true},
		{Key: "o", Command: "open $0"},
		{Key: "u", Label: &moveLabel, Command: "cd $0"},
	}}
}

// helpRowPattern builds a pattern matching one full-help row's cells separated
// by the overlay's column padding, without spanning line breaks.
func helpRowPattern(cells ...string) *regexp.Regexp {
	parts := make([]string, len(cells))
	for i, c := range cells {
		parts[i] = regexp.QuoteMeta(c)
	}
	return regexp.MustCompile(strings.Join(parts, `[ \t]+`))
}

func openOverlay(t *testing.T, model *models.List) *models.List {
	t.Helper()
	updated, cmd := pressKey(model, keyRunes('?'))
	if cmd != nil {
		t.Fatalf("Update(?) returned a command, want opening the Help overlay to run no action or refresh")
	}
	model = updated
	if !strings.Contains(model.View(), "? / esc close") {
		t.Fatalf("View() after ? = %q, want the Help overlay footer", model.View())
	}
	return model
}

// TestListOverlayOpensFromIdleWithQuestionMark proves ? opens the app-rendered
// full-screen Help overlay from idle: the footer shows the settled dismissal
// and quit keys, and the full help shows the core entries with their
// full-help labels and em-dash non-action cells.
func TestListOverlayOpensFromIdleWithQuestionMark(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, overlayProfile(), "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	capturesBefore := len(runner.capturedCommands())

	model = openOverlay(t, model)
	view := model.View()

	for _, want := range []string{"? / esc close", "q quit", "ctrl+c quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("overlay View() missing footer text %q:\n%s", want, view)
		}
	}
	// Full-help core labels: r refresh, ? toggle help, q/esc quit, with em
	// dashes in the non-action command and confirmation cells.
	for _, row := range [][]string{
		{"r", "refresh", "—", "—"},
		{"?", "toggle help", "—", "—"},
		{"q/esc", "quit", "—", "—"},
	} {
		if !helpRowPattern(row...).MatchString(view) {
			t.Errorf("overlay View() missing full-help row %v:\n%s", row, view)
		}
	}
	// The overlay replaces the list: no rows or idle short help remain.
	if strings.Contains(view, "> file1") {
		t.Errorf("overlay View() still renders the underlying list rows:\n%s", view)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d on open, want no refresh", got)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q on open, want no action", got)
	}
}

// TestListOverlayFullHelpShowsEnabledEntriesWithMetadata proves the overlay's
// full help evaluates entries enabled in the underlying idle List at render
// time: Profile entries keep their key, help-or-command, command, and
// yes/no confirmation columns in merged order with conflicted key text, while
// entries disabled in the underlying List (pagination without multiple pages,
// filter bindings while filtering is disabled) are omitted.
func TestListOverlayFullHelpShowsEnabledEntriesWithMetadata(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, overlayProfile(), "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	model = openOverlay(t, model)
	view := model.View()

	for _, row := range [][]string{
		{"d", "delete", "rm -rf $0", "yes"},
		{"u", "move", "cd $0", "no"},
		{"o", "open $0", "open $0", "no"},
		{"↑/k", "up", "—", "—"},
		{"↓/j", "down", "—", "—"},
		{"home/g", "go to start", "—", "—"},
		{"end/G", "go to end", "—", "—"},
	} {
		if !helpRowPattern(row...).MatchString(view) {
			t.Errorf("overlay View() missing full-help row %v:\n%s", row, view)
		}
	}
	// Merged order is preserved: core defaults, remaining Bubbles defaults,
	// conflicted Profile entries in their default slots, new entries last.
	last := -1
	for _, anchor := range []string{"refresh", "toggle help", "quit", "↑/k", "↓/j", "delete", "move", "go to start", "go to end", "open $0"} {
		idx := strings.Index(view, anchor)
		if idx < 0 {
			t.Errorf("overlay View() missing %q:\n%s", anchor, view)
			continue
		}
		if idx < last {
			t.Errorf("overlay full-help entry %q out of merged order:\n%s", anchor, view)
		}
		last = idx
	}
	// Disabled in the underlying idle List: single page and filtering
	// disabled, so pagination and filter entries are omitted.
	for _, unwanted := range []string{"next page", "prev page", "apply filter", "clear filter"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("overlay View() contains %q, want entries disabled in the underlying List omitted:\n%s", unwanted, view)
		}
	}
	if strings.Contains(view, "Filter:") {
		t.Errorf("overlay View() entered filter mode, want filtering to remain disabled:\n%s", view)
	}
}

// TestListOverlayOmitsCursorEntriesWithoutRows proves render-time enabled
// evaluation also hides cursor and go-to entries when the underlying List has
// no rows.
func TestListOverlayOmitsCursorEntriesWithoutRows(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, overlayProfile())
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	model = openOverlay(t, model)
	view := model.View()
	for _, unwanted := range []string{"up", "down", "go to start", "go to end"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("overlay View() with no rows contains %q, want cursor entries disabled in the empty List omitted:\n%s", unwanted, view)
		}
	}
	// Core and Profile entries remain: modal suspension hides nothing.
	for _, want := range []string{"refresh", "toggle help", "quit", "delete", "move", "open $0"} {
		if !strings.Contains(view, want) {
			t.Errorf("overlay View() with no rows missing enabled entry %q:\n%s", want, view)
		}
	}
}

// TestListOverlaySuspendsActionsRefreshAndNavigation proves that while the
// overlay is open, Profile actions, refresh, and underlying navigation are
// suspended and unhandled keys are consumed, and that dismissal restores the
// identical List: rows, selection, scroll, and error state preserved.
func TestListOverlaySuspendsActionsRefreshAndNavigation(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, overlayProfile(), "file1", "file2", "file3")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	// Move the selection off the first row so preservation is observable.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyDown})
	before := model.View()
	if !strings.Contains(before, "> file2") {
		t.Fatalf("setup View() = %q, want the selection on file2", before)
	}
	capturesBefore := len(runner.capturedCommands())

	model = openOverlay(t, model)
	for _, key := range []tea.KeyMsg{
		keyRunes('d'), keyRunes('o'), keyRunes('u'), // Profile actions
		keyRunes('r'),                // refresh
		keyRunes('j'), keyRunes('k'), // Bubbles navigation
		{Type: tea.KeyEnter},                       // unhandled
		keyRunes('/'),                              // filter stays disabled
		{Type: tea.KeyPgDown}, {Type: tea.KeyPgUp}, // overlay pages clamp without overflow
	} {
		updated, cmd := pressKey(model, key)
		model = updated
		if cmd != nil {
			t.Errorf("Update(%q) while overlay open returned a command, want the key consumed", key.String())
		}
		if !strings.Contains(model.View(), "? / esc close") {
			t.Errorf("View() after %q while overlay open = %q, want the overlay to stay open", key.String(), model.View())
		}
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q while overlay open, want no Profile action", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d while overlay open, want no refresh", got)
	}

	// Dismissal restores the identical List.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyEsc})
	if got := model.View(); got != before {
		t.Errorf("View() after esc = %q, want the identical pre-open List %q", got, before)
	}
}

// TestListOverlayDismissAndQuitKeys proves ? and esc close the overlay while
// q and ctrl+c quit from it.
func TestListOverlayDismissAndQuitKeys(t *testing.T) {
	for _, test := range []struct {
		name string
		key  tea.KeyMsg
		quit bool
	}{
		{name: "? closes", key: keyRunes('?')},
		{name: "esc closes", key: tea.KeyMsg{Type: tea.KeyEsc}},
		{name: "q quits", key: keyRunes('q'), quit: true},
		{name: "ctrl+c quits", key: tea.KeyMsg{Type: tea.KeyCtrlC}, quit: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &recordingRunner{}
			model := newActionList(t, runner, overlayProfile(), "file1")
			model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			before := model.View()
			model = openOverlay(t, model)

			model, cmd := pressKey(model, test.key)
			if test.quit {
				if cmd == nil {
					t.Fatal("Update(quit key) command = nil, want quit")
				}
				if _, ok := cmd().(tea.QuitMsg); !ok {
					t.Error("Update(quit key) command did not produce tea.QuitMsg")
				}
				return
			}
			if cmd != nil {
				t.Errorf("Update(%q) returned a command, want plain dismissal", test.key.String())
			}
			if got := model.View(); got != before {
				t.Errorf("View() after %q = %q, want the identical pre-open List %q", test.key.String(), got, before)
			}
		})
	}
}

// TestListOverlayProfileClaimingQuestionMarkPreventsOpen proves ? opens the
// overlay only when no Profile binding claims it: a Profile ? binding keeps
// its precedence and dispatches its action instead.
func TestListOverlayProfileClaimingQuestionMarkPreventsOpen(t *testing.T) {
	runner := &recordingRunner{}
	helpLabel := "profile help"
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "?", Label: &helpLabel, Command: "echo help"},
	}}
	model := newActionList(t, runner, profile, "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	updated, cmd := pressKey(model, keyRunes('?'))
	model = updated
	if cmd == nil {
		t.Fatal("Update(?) = nil command, want the Profile ? action to run ahead of the overlay")
	}
	if strings.Contains(model.View(), "? / esc close") {
		t.Errorf("View() = %q, want no overlay while the Profile claims ?", model.View())
	}
	if msg := cmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Errorf("Profile ? action message = %#v, want ui.ActionSucceededMsg", msg)
	}
}

// TestListOverlayIgnoredDuringBusyPhases proves ? does not open the overlay
// during confirmation, refresh, or running.
func TestListOverlayIgnoredDuringBusyPhases(t *testing.T) {
	t.Run("confirming", func(t *testing.T) {
		runner := &recordingRunner{}
		model := newActionList(t, runner, overlayProfile(), "file1")
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model, cmd := pressKey(model, keyRunes('d')) // confirm: true binding
		if cmd != nil {
			t.Fatalf("Update(d) command = %v, want the pending confirmation", cmd)
		}
		before := model.View()
		model, cmd = pressKey(model, keyRunes('?'))
		if cmd != nil {
			t.Error("Update(?) while confirming returned a command, want the key ignored")
		}
		if got := model.View(); got != before {
			t.Errorf("View() after ? while confirming changed:\n%s", got)
		}
		if strings.Contains(model.View(), "? / esc close") {
			t.Error("overlay opened during confirmation")
		}
	})

	t.Run("refreshing", func(t *testing.T) {
		runner := &recordingRunner{}
		model := newActionList(t, runner, overlayProfile(), "file1")
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model, refreshCmd := pressKey(model, keyRunes('r'))
		if refreshCmd == nil {
			t.Fatal("Update(r) command = nil, want the refresh")
		}
		model, cmd := pressKey(model, keyRunes('?'))
		if cmd != nil {
			t.Error("Update(?) while refreshing returned a command, want the key ignored")
		}
		if strings.Contains(model.View(), "? / esc close") {
			t.Errorf("overlay opened during refresh:\n%s", model.View())
		}
		// The in-flight refresh still completes and returns to idle.
		model.Update(refreshCmd())
		if strings.Contains(model.View(), "refreshing") {
			t.Errorf("View() after the refresh completed = %q, want the List back to idle", model.View())
		}
	})

	t.Run("running", func(t *testing.T) {
		runner := &recordingRunner{}
		model := newActionList(t, runner, overlayProfile(), "file1")
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model, cmd := pressKey(model, keyRunes('o')) // no confirm
		if cmd == nil {
			t.Fatal("Update(o) command = nil, want the action")
		}
		model, cmd = pressKey(model, keyRunes('?'))
		if cmd != nil {
			t.Error("Update(?) while running returned a command, want the key ignored")
		}
		if strings.Contains(model.View(), "? / esc close") {
			t.Errorf("overlay opened while running:\n%s", model.View())
		}
	})
}

// TestListOverlayControlsTakePrecedenceOverSuspendedProfileBindings proves
// overlay controls win over Profile bindings that claim the same keys while
// the overlay is open: down and pgdown scroll instead of dispatching, and q
// quits instead of running the Profile action.
func TestListOverlayControlsTakePrecedenceOverSuspendedProfileBindings(t *testing.T) {
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "q", Command: "echo q"},
		{Key: "down", Command: "echo down"},
		{Key: "pgdown", Command: "echo pgdown"},
	}}
	model := newActionList(t, runner, profile, "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model = openOverlay(t, model)

	for _, key := range []tea.KeyMsg{{Type: tea.KeyDown}, {Type: tea.KeyPgDown}} {
		updated, cmd := pressKey(model, key)
		model = updated
		if cmd != nil {
			t.Errorf("Update(%q) while overlay open returned a command, want the overlay control to win over the suspended Profile binding", key.String())
		}
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no suspended Profile action to dispatch", got)
	}

	_, cmd := pressKey(model, keyRunes('q'))
	if cmd == nil {
		t.Fatal("Update(q) while overlay open = nil command, want quit to win over the suspended Profile q binding")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("Update(q) while overlay open did not produce tea.QuitMsg")
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q after q, want the Profile q action to stay suspended", got)
	}
}

// TestListOverlayErrorBannerAboveOverlayAndRestoredOnDismiss proves an
// existing action or refresh error remains as a full-width banner above the
// overlay and returns unchanged on dismissal.
func TestListOverlayErrorBannerAboveOverlayAndRestoredOnDismiss(t *testing.T) {
	t.Run("action error", func(t *testing.T) {
		runner := &recordingRunner{runErr: errors.New("boom")}
		model := newActionList(t, runner, overlayProfile(), "file1")
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model, cmd := pressKey(model, keyRunes('o'))
		if cmd == nil {
			t.Fatal("Update(o) command = nil, want the action")
		}
		model.Update(cmd()) // ActionErrorMsg
		before := model.View()
		if !strings.Contains(before, "Action error: boom") {
			t.Fatalf("setup View() = %q, want the action error", before)
		}

		model = openOverlay(t, model)
		view := model.View()
		if !strings.Contains(view, "Action error: boom") {
			t.Errorf("overlay View() = %q, want the action error banner above the overlay", view)
		}
		lines := strings.Split(view, "\n")
		if !strings.Contains(lines[0], "Action error: boom") {
			t.Errorf("overlay first line = %q, want the error banner above the help", lines[0])
		}
		if got := lipgloss.Width(lines[0]); got != 80 {
			t.Errorf("banner line width = %d, want the full terminal width 80", got)
		}
		if !strings.Contains(view, "? / esc close") {
			t.Errorf("overlay View() = %q, want the help below the banner", view)
		}

		model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyEsc})
		if got := model.View(); got != before {
			t.Errorf("View() after esc = %q, want the unchanged error view %q", got, before)
		}
	})

	t.Run("refresh error", func(t *testing.T) {
		runner := &recordingRunner{captureErr: errors.New("refresh boom")}
		model := newActionList(t, runner, overlayProfile(), "file1")
		model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		model, cmd := pressKey(model, keyRunes('r'))
		if cmd == nil {
			t.Fatal("Update(r) command = nil, want the refresh")
		}
		model.Update(cmd()) // RefreshErrorMsg
		before := model.View()
		if !strings.Contains(before, "refresh boom") {
			t.Fatalf("setup View() = %q, want the refresh error", before)
		}

		model = openOverlay(t, model)
		view := model.View()
		if !strings.Contains(view, "refresh boom") {
			t.Errorf("overlay View() = %q, want the refresh error banner above the overlay", view)
		}
		if strings.Contains(view, "Action error") {
			t.Errorf("overlay View() = %q, want the refresh banner distinct from the action banner", view)
		}
		lines := strings.Split(view, "\n")
		if !strings.Contains(lines[0], "refresh boom") {
			t.Errorf("overlay first line = %q, want the error banner above the help", lines[0])
		}

		model, _ = pressKey(model, keyRunes('?'))
		if got := model.View(); got != before {
			t.Errorf("View() after ? = %q, want the unchanged error view %q", got, before)
		}
	})
}

// manyBindingsProfile builds a Profile with n non-conflicting bindings whose
// full-help rows overflow a short terminal.
func manyBindingsProfile(n int) config.Profile {
	keys := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0",
		"a", "c", "e", "i", "m", "n", "p", "s", "t", "v", "w", "x", "y", "z"}
	bindings := make([]config.KeyBinding, 0, n)
	for i := 0; i < n; i++ {
		label := fmt.Sprintf("label-%02d", i)
		bindings = append(bindings, config.KeyBinding{
			Key:     keys[i%len(keys)],
			Label:   &label,
			Command: fmt.Sprintf("echo cmd-%02d $0", i),
			Confirm: i%3 == 0,
		})
	}
	return config.Profile{Name: "ls", KeyBindings: bindings}
}

// TestListOverlayWrapsRowsWithoutDroppingColumns proves full-help rows wrap
// to the terminal width without dropping the key, help-or-command, command,
// or confirmation columns.
func TestListOverlayWrapsRowsWithoutDroppingColumns(t *testing.T) {
	runner := &recordingRunner{}
	deleteLabel := "delete"
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Label: &deleteLabel, Command: "tar czf archive.tgz $0", Confirm: true},
		{Key: "o", Command: "open $0"},
	}}
	model := newActionList(t, runner, profile, "file1")
	model.Update(tea.WindowSizeMsg{Width: 30, Height: 20})

	model = openOverlay(t, model)
	view := model.View()
	for _, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(line); got > 30 {
			t.Errorf("overlay line width = %d, want at most the terminal width 30: %q", got, line)
		}
	}
	// Every column's content survives the wrap: key, label, the wrapped
	// command words, the confirmation, and the em-dash non-action cells.
	for _, want := range []string{"d", "delete", "tar", "czf", "archive.tgz", "$0", "yes", "—", "open $0", "no"} {
		if !strings.Contains(view, want) {
			t.Errorf("overlay View() missing wrapped cell content %q:\n%s", want, view)
		}
	}
}

// TestListOverlayScrollsByRowAndPageWithClamping proves up/down scroll one
// wrapped row and pgup/pgdown scroll one visible page during overflow, with
// clamped boundaries.
func TestListOverlayScrollsByRowAndPageWithClamping(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, manyBindingsProfile(12), "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 8})

	model = openOverlay(t, model)
	top := model.View()
	if got := lipgloss.Height(top); got != 8 {
		t.Errorf("overlay View() height = %d, want the terminal height 8", got)
	}
	if !strings.Contains(top, "↑/↓ row • pgup/pgdn page") {
		t.Errorf("overflowing overlay View() missing the scroll hint footer:\n%s", top)
	}
	if strings.Contains(top, "label-00") {
		t.Errorf("overlay top view already shows scrolled content:\n%s", top)
	}

	// Down scrolls one wrapped row.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyDown})
	scrolled := model.View()
	if scrolled == top {
		t.Fatal("Update(down) left the overlay view unchanged, want one wrapped row scrolled")
	}
	if !strings.Contains(scrolled, "label-00") {
		t.Errorf("overlay after down = %q, want the next row visible", scrolled)
	}
	if strings.Contains(scrolled, "refresh") {
		t.Errorf("overlay after down still shows the scrolled-off top row:\n%s", scrolled)
	}

	// PgDown scrolls one visible page.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgDown})
	paged := model.View()
	if paged == scrolled {
		t.Fatal("Update(pgdown) left the overlay view unchanged, want one page scrolled")
	}
	if !strings.Contains(paged, "label-07") {
		t.Errorf("overlay after pgdown = %q, want the next page of rows visible", paged)
	}
	// A second page reaches the clamped last page.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgDown})
	last := model.View()
	if !strings.Contains(last, "label-11") {
		t.Errorf("overlay after pgdown to the last page = %q, want the last entries visible", last)
	}
	// Further down input clamps at the boundary: the view stays put.
	for i := 0; i < 20; i++ {
		model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyDown})
	}
	if got := model.View(); got != last {
		t.Errorf("overlay view moved past the bottom boundary:\n%s", got)
	}

	// PgUp scrolls back one page, and up at the top clamps.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgUp})
	back := model.View()
	if !strings.Contains(back, "label-00") {
		t.Errorf("overlay after pgup = %q, want earlier rows visible again", back)
	}
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgUp})
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgUp})
	if got := model.View(); got != top {
		t.Errorf("overlay after pgup past the top = %q, want the clamped top view %q", got, top)
	}
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyUp})
	if got := model.View(); got != top {
		t.Errorf("overlay after up at the top = %q, want the clamped top view", got)
	}
}

// TestListOverlayFooterScrollHintOnlyDuringOverflow proves the footer adds
// the row/page scroll hint only when the help content overflows.
func TestListOverlayFooterScrollHintOnlyDuringOverflow(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, overlayProfile(), "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 40})

	model = openOverlay(t, model)
	view := model.View()
	if !strings.Contains(view, "? / esc close • q quit • ctrl+c quit") {
		t.Errorf("overlay View() missing the settled footer:\n%s", view)
	}
	if strings.Contains(view, "↑/↓ row") {
		t.Errorf("non-overflowing overlay View() shows the scroll hint:\n%s", view)
	}
}

// TestListOverlayResetsScrollOnEveryOpen proves the overlay scroll resets to
// the top on every open.
func TestListOverlayResetsScrollOnEveryOpen(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, manyBindingsProfile(12), "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 8})

	model = openOverlay(t, model)
	top := model.View()
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgDown})
	if model.View() == top {
		t.Fatal("setup: pgdown did not scroll the overlay")
	}
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyEsc})
	model = openOverlay(t, model)
	if got := model.View(); got != top {
		t.Errorf("reopened overlay View() = %q, want the scroll reset to the top view %q", got, top)
	}
}

// TestListOverlayResizeRewrapsAndClampsWithoutMovingList proves a resize
// while the overlay is open rewraps the help to the new width, clamps the
// overlay scroll, and leaves the underlying List untouched: dismissal renders
// exactly the List that a direct resize would have produced.
func TestListOverlayResizeRewrapsAndClampsWithoutMovingList(t *testing.T) {
	// Reference: the same List resized directly, without ever opening the
	// overlay.
	reference := newActionList(t, &recordingRunner{}, manyBindingsProfile(12), "file1", "file2", "file3", "file4", "file5")
	reference.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	reference, _ = pressKey(reference, tea.KeyMsg{Type: tea.KeyDown})
	reference, _ = pressKey(reference, tea.KeyMsg{Type: tea.KeyDown})
	reference.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	want := reference.View()

	runner := &recordingRunner{}
	model := newActionList(t, runner, manyBindingsProfile(12), "file1", "file2", "file3", "file4", "file5")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyDown})
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyDown})

	model = openOverlay(t, model)
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyPgDown})

	// Resize while the overlay is open: the help rewraps and the overlay
	// view fits the new terminal size exactly.
	model.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	resized := model.View()
	if got := lipgloss.Height(resized); got != 10 {
		t.Errorf("resized overlay View() height = %d, want the new terminal height 10", got)
	}
	for _, line := range strings.Split(resized, "\n") {
		if got := lipgloss.Width(line); got > 40 {
			t.Errorf("resized overlay line width = %d, want at most the new width 40: %q", got, line)
		}
	}
	if !strings.Contains(resized, "? / esc close") {
		t.Errorf("resized overlay View() = %q, want the overlay still open", resized)
	}

	// Dismissal restores exactly the directly-resized List: same rows, same
	// selection, same scroll — the overlay resize never moved it.
	model, _ = pressKey(model, tea.KeyMsg{Type: tea.KeyEsc})
	if got := model.View(); got != want {
		t.Errorf("View() after dismissal = %q, want the directly-resized List %q", got, want)
	}

	// The preserved selection still drives actions: the prepared argv
	// captures file3's field.
	model, cmd := pressKey(model, keyRunes('2'))
	if cmd == nil {
		t.Fatal("Update(2) after dismissal = nil command, want the action")
	}
	model.Update(cmd())
	argvs := runner.runArgs()
	if len(argvs) != 1 || !reflect.DeepEqual(argvs[0], []string{"cmd-01", "file3"}) {
		t.Errorf("action argv = %v, want [[cmd-01 file3]] from the preserved selection", argvs)
	}
}
