package models_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/models"
)

// confirmProfile returns a Profile whose d and u Key bindings opt into
// confirmation and whose o binding runs without it.
func confirmProfile() config.Profile {
	return config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $0 /tmp", Confirm: true},
		{Key: "o", Command: "open $0"},
		{Key: "u", Command: "cd $0", Confirm: true},
	}}
}

// assertModalCentered proves the confirmation modal is centered in the
// terminal: the view fills the terminal height, the modal block sits with
// balanced top and bottom gaps, and the line containing `contains` carries
// balanced leading and trailing whitespace within the terminal width.
func assertModalCentered(t *testing.T, view, contains string, width, height int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) != height {
		t.Fatalf("modal view has %d lines, want terminal height %d:\n%s", len(lines), height, view)
	}
	top, bottom := 0, 0
	for top < len(lines) && strings.TrimSpace(lines[top]) == "" {
		top++
	}
	for bottom < len(lines) && strings.TrimSpace(lines[len(lines)-1-bottom]) == "" {
		bottom++
	}
	if top == 0 || bottom == 0 {
		t.Errorf("modal touches a terminal edge (top gap %d, bottom gap %d), want it vertically centered:\n%s", top, bottom, view)
	}
	if diff := top - bottom; diff < -1 || diff > 1 {
		t.Errorf("modal is vertically off-center (top gap %d, bottom gap %d):\n%s", top, bottom, view)
	}
	found := false
	for _, line := range lines {
		if !strings.Contains(line, contains) {
			continue
		}
		found = true
		if got := lipgloss.Width(line); got != width {
			t.Errorf("modal line %q spans %d columns, want terminal width %d", line, got, width)
		}
		left := len(line) - len(strings.TrimLeft(line, " "))
		right := len(line) - len(strings.TrimRight(line, " "))
		if left == 0 || right == 0 {
			t.Errorf("modal line %q touches a horizontal edge (left %d, right %d), want it centered", line, left, right)
		}
		if diff := left - right; diff < -1 || diff > 1 {
			t.Errorf("modal line %q is horizontally off-center (left margin %d, right margin %d)", line, left, right)
		}
	}
	if !found {
		t.Errorf("modal view missing a line containing %q:\n%s", contains, view)
	}
}

// TestListConfirmedActionPresentsCenteredModal proves that invoking a Key
// binding with confirmation enabled runs nothing yet and presents the frozen
// Row, the frozen Plan's exact command, and the settled instructions in a
// centered modal.
func TestListConfirmedActionPresentsCenteredModal(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, confirmProfile(), "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	capturesBefore := len(runner.capturedCommands())

	updated, cmd := pressKey(model, keyRunes('d'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(d) command = %v, want no operation before approval", cmd)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no action before approval", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d, want no refresh before approval", capturesBefore, got)
	}

	view := model.View()
	for _, want := range []string{
		"Row: file1",
		"Command: cp file1 /tmp",
		"y/enter confirm",
		"n/esc cancel",
		"q ignored",
		"ctrl+c quit",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("View() = %q, want the confirmation modal to present %q", view, want)
		}
	}
	assertModalCentered(t, view, "Command: cp file1 /tmp", 80, 24)
}

// TestListConfirmKeyMatrix proves the complete confirmation key matrix:
// y/enter executes the frozen Plan, n/esc cancels with no operation or
// refresh, q is ignored while pending, and ctrl+c quits.
func TestListConfirmKeyMatrix(t *testing.T) {
	newModel := func(t *testing.T) (*models.List, *recordingRunner) {
		t.Helper()
		runner := &recordingRunner{}
		model := newActionList(t, runner, confirmProfile(), "file1")
		updated, cmd := pressKey(model, keyRunes('d'))
		if cmd != nil {
			t.Fatalf("Update(d) command = %v, want the pending confirmation", cmd)
		}
		return updated, runner
	}

	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "y confirms", key: keyRunes('y')},
		{name: "enter confirms", key: tea.KeyMsg{Type: tea.KeyEnter}},
	} {
		t.Run(test.name, func(t *testing.T) {
			model, runner := newModel(t)
			_, runCmd := pressKey(model, test.key)
			if runCmd == nil {
				t.Fatal("Update(confirm) command = nil, want the frozen Plan to execute")
			}
			if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
				t.Fatalf("action message = %#v, want ui.ActionSucceededMsg", msg)
			}
			if got := runner.runs(); len(got) != 1 || got[0] != "cp file1 /tmp" {
				t.Errorf("runs = %q, want exactly the frozen Plan [cp file1 /tmp]", got)
			}
		})
	}

	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "n cancels", key: keyRunes('n')},
		{name: "esc cancels", key: tea.KeyMsg{Type: tea.KeyEsc}},
	} {
		t.Run(test.name, func(t *testing.T) {
			model, runner := newModel(t)
			capturesBefore := len(runner.capturedCommands())
			updated, cmd := pressKey(model, test.key)
			model = updated
			if cmd != nil {
				t.Errorf("Update(cancel) command = %v, want no operation or refresh", cmd)
			}
			if got := runner.runs(); len(got) != 0 {
				t.Errorf("runs = %q, want no action on cancellation", got)
			}
			if got := len(runner.capturedCommands()); got != capturesBefore {
				t.Errorf("captures grew from %d to %d, want no refresh on cancellation", capturesBefore, got)
			}
			view := model.View()
			if strings.Contains(view, "y/enter confirm") {
				t.Errorf("View() = %q, want the modal dismissed after cancellation", view)
			}
			if !strings.Contains(view, "file1") || !strings.Contains(view, "r refresh") {
				t.Errorf("View() = %q, want cancellation to return to the unchanged idle List", view)
			}
			// The List is idle again: the same key reopens the modal.
			updated, again := pressKey(model, keyRunes('d'))
			if again != nil {
				t.Errorf("Update(d) after cancellation command = %v, want the modal to reopen with no operation", again)
			}
			if got := updated.View(); !strings.Contains(got, "y/enter confirm") {
				t.Errorf("View() = %q, want the confirmation modal to reopen from idle", got)
			}
		})
	}

	t.Run("q is ignored while pending", func(t *testing.T) {
		model, runner := newModel(t)
		updated, cmd := pressKey(model, keyRunes('q'))
		model = updated
		if cmd != nil {
			t.Errorf("Update(q) while confirming command = %v, want q ignored (no quit, no cancel)", cmd)
		}
		if got := runner.runs(); len(got) != 0 {
			t.Errorf("runs = %q, want q to run nothing while confirmation is pending", got)
		}
		if got := model.View(); !strings.Contains(got, "y/enter confirm") {
			t.Errorf("View() = %q, want q to leave the confirmation modal pending", got)
		}
		// The pending Plan still executes normally afterwards.
		if _, runCmd := pressKey(model, keyRunes('y')); runCmd == nil {
			t.Error("Update(y) after ignored q = nil command, want the frozen Plan to still execute")
		}
	})

	t.Run("ctrl+c quits while pending", func(t *testing.T) {
		model, _ := newModel(t)
		_, quit := pressKey(model, tea.KeyMsg{Type: tea.KeyCtrlC})
		if quit == nil {
			t.Fatal("Update(ctrl+c) while confirming command = nil, want quit")
		}
		if _, ok := quit().(tea.QuitMsg); !ok {
			t.Error("Update(ctrl+c) while confirming did not produce tea.QuitMsg")
		}
	})
}

// TestListConfirmSerializesActionRefreshAndHelpKeys proves that action,
// refresh, and help keys are serialized while confirmation is pending: they
// start nothing, change nothing, and leave the frozen modal up.
func TestListConfirmSerializesActionRefreshAndHelpKeys(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, confirmProfile(), "file1")
	updated, cmd := pressKey(model, keyRunes('d'))
	model = updated
	if cmd != nil {
		t.Fatalf("Update(d) command = %v, want the pending confirmation", cmd)
	}
	capturesBefore := len(runner.capturedCommands())

	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "duplicate confirm key", key: keyRunes('d')},
		{name: "other Profile action key", key: keyRunes('o')},
		{name: "refresh key", key: keyRunes('r')},
		{name: "help key", key: keyRunes('?')},
	} {
		t.Run(test.name, func(t *testing.T) {
			updated, cmd := pressKey(model, test.key)
			model = updated
			if cmd != nil {
				t.Errorf("Update(%s) while confirming command = %v, want the key serialized", test.name, cmd)
			}
			if got := model.View(); !strings.Contains(got, "Row: file1") {
				t.Errorf("View() = %q, want the frozen modal unchanged after %s", got, test.name)
			}
		})
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no action to start while confirmation is pending", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d, want no refresh while confirmation is pending", capturesBefore, got)
	}
}

// TestListConfirmFreezesRowAndPlan proves the selected Row and prepared Plan
// cannot change while confirmation is pending: navigation input is consumed
// and the approved operation is exactly the one that was prepared.
func TestListConfirmFreezesRowAndPlan(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, confirmProfile(), "file1", "file2")
	updated, cmd := pressKey(model, keyRunes('d'))
	model = updated
	if cmd != nil {
		t.Fatalf("Update(d) command = %v, want the pending confirmation", cmd)
	}

	// Navigation that would move the selection to file2 is consumed.
	updated, navCmd := pressKey(model, tea.KeyMsg{Type: tea.KeyDown})
	model = updated
	if navCmd != nil {
		t.Errorf("Update(down) while confirming command = %v, want navigation serialized", navCmd)
	}
	view := model.View()
	if !strings.Contains(view, "Row: file1") || strings.Contains(view, "Row: file2") {
		t.Errorf("View() = %q, want the frozen Row file1 to survive navigation input", view)
	}

	// Approving executes the frozen Plan prepared from file1, not file2.
	updated, runCmd := pressKey(model, keyRunes('y'))
	model = updated
	if runCmd == nil {
		t.Fatal("Update(y) command = nil, want the frozen Plan to execute")
	}
	if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("action message = %#v, want ui.ActionSucceededMsg", msg)
	}
	if got := runner.runs(); len(got) != 1 || got[0] != "cp file1 /tmp" {
		t.Errorf("runs = %q, want exactly the frozen Plan [cp file1 /tmp]", got)
	}
	// Cmd.Args is args-only: the frozen Plan's captured Row argument.
	wantArgs := []string{"file1", "/tmp"}
	if got := runner.runArgs(); len(got) != 1 || !reflect.DeepEqual(got[0], wantArgs) {
		t.Errorf("run argv = %q, want exactly the frozen Plan arguments %q", got, wantArgs)
	}
}

// TestListConfirmedActionSuccessTriggersExactlyOneRefresh proves confirmation
// composes with the existing external background path: approval runs the
// frozen Plan once and success causes exactly one Registered-command refresh.
func TestListConfirmedActionSuccessTriggersExactlyOneRefresh(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, confirmProfile(), "file1")

	updated, _ := pressKey(model, keyRunes('d'))
	model = updated
	updated, runCmd := pressKey(model, keyRunes('y'))
	model = updated
	if runCmd == nil {
		t.Fatal("Update(y) command = nil, want the frozen Plan to execute")
	}
	succeeded := runCmd()
	if succeeded != (ui.ActionSucceededMsg{}) {
		t.Fatalf("action message = %#v, want ui.ActionSucceededMsg", succeeded)
	}

	updated, refreshCmd := updateMsg(model, succeeded)
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want exactly one refresh")
	}
	model.Update(refreshCmd())

	if got := runner.runs(); len(got) != 1 {
		t.Errorf("runs = %q, want exactly one action run and no repetition", got)
	}
	captures := runner.capturedCommands()
	if len(captures) != 2 || captures[0] != "ls" || captures[1] != "ls" {
		t.Errorf("captures = %q, want the setup refresh plus exactly one Registered-command refresh", captures)
	}
	view := model.View()
	if !strings.Contains(view, "file1") {
		t.Errorf("View() = %q, want refreshed Rows", view)
	}
	if strings.Contains(strings.ToLower(view), "success") {
		t.Errorf("View() = %q, want no success popup", view)
	}
}

// TestListConfirmedActionFailureStaysVisibleWithoutRefresh proves confirmation
// composes with the existing failure behavior: a failed approved action stays
// visible with no automatic refresh or repetition.
func TestListConfirmedActionFailureStaysVisibleWithoutRefresh(t *testing.T) {
	runner := &recordingRunner{runErr: errors.New("boom")}
	model := newActionList(t, runner, confirmProfile(), "file1")
	capturesBefore := len(runner.capturedCommands())

	updated, _ := pressKey(model, keyRunes('d'))
	model = updated
	updated, runCmd := pressKey(model, keyRunes('y'))
	model = updated
	if runCmd == nil {
		t.Fatal("Update(y) command = nil, want the frozen Plan to execute")
	}
	failed := runCmd()
	if _, ok := failed.(ui.ActionErrorMsg); !ok {
		t.Fatalf("action message = %#v, want ui.ActionErrorMsg", failed)
	}

	updated, cmd := updateMsg(model, failed)
	model = updated
	if cmd != nil {
		t.Error("Update(ActionErrorMsg) returned a command, want no automatic refresh or repetition")
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d after action failure, want no automatic refresh", got)
	}
	if got := runner.runs(); len(got) != 1 {
		t.Errorf("runs = %q, want the failed action to never repeat", got)
	}
	view := model.View()
	if !strings.Contains(view, "Action error") || !strings.Contains(view, "boom") {
		t.Errorf("View() = %q, want the visible action failure", view)
	}
}

// TestListConfirmedMoveExecutesFrozenTarget proves a confirmed Move presents
// its frozen target and, on approval, updates the logical Workspace and
// causes exactly one refresh in the new directory through the existing Move
// path.
func TestListConfirmedMoveExecutesFrozenTarget(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	runner := &recordingRunner{}
	model, ws := newMoveList(t, runner, root, confirmProfile(), "sub")

	updated, cmd := pressKey(model, keyRunes('u'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(u) command = %v, want no Move before approval", cmd)
	}
	if got := ws.Dir(); got != root {
		t.Errorf("Workspace Dir() = %q before approval, want %q unchanged", got, root)
	}
	view := model.View()
	if !strings.Contains(view, "Row: sub") || !strings.Contains(view, "Command: cd sub") {
		t.Errorf("View() = %q, want the modal to present the frozen Row and Move target", view)
	}

	updated, moveCmd := pressKey(model, keyRunes('y'))
	model = updated
	if moveCmd == nil {
		t.Fatal("Update(y) command = nil, want the frozen Move to execute")
	}
	if msg := moveCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("Move message = %#v, want ui.ActionSucceededMsg", msg)
	}
	if got := ws.Dir(); got != sub {
		t.Errorf("Workspace Dir() = %q, want the approved Move target %q", got, sub)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want Move to never run an external command", got)
	}

	updated, refreshCmd := updateMsg(model, ui.ActionSucceededMsg{})
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want exactly one refresh")
	}
	model.Update(refreshCmd())
	dirs := runner.captureDirectories()
	if len(dirs) != 2 || dirs[0] != root || dirs[1] != sub {
		t.Errorf("refresh directories = %q, want the setup refresh in %q and the Move refresh in %q", dirs, root, sub)
	}
}

// TestListConfirmedMoveCancelPreservesWorkspace proves cancelling a confirmed
// Move changes nothing: no Move, no refresh, and the unchanged idle List.
func TestListConfirmedMoveCancelPreservesWorkspace(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	runner := &recordingRunner{}
	model, ws := newMoveList(t, runner, root, confirmProfile(), "sub")
	capturesBefore := len(runner.capturedCommands())

	updated, _ := pressKey(model, keyRunes('u'))
	model = updated
	updated, cmd := pressKey(model, keyRunes('n'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(n) command = %v, want no operation or refresh", cmd)
	}
	if got := ws.Dir(); got != root {
		t.Errorf("Workspace Dir() = %q after cancellation, want %q preserved", got, root)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d, want no refresh on cancellation", capturesBefore, got)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no external command on cancellation", got)
	}
	view := model.View()
	if strings.Contains(view, "y/enter confirm") {
		t.Errorf("View() = %q, want the modal dismissed after cancellation", view)
	}
	if !strings.Contains(view, "sub") {
		t.Errorf("View() = %q, want cancellation to return to the unchanged idle List", view)
	}
}

// TestListConfirmedMoveFailureStaysVisible proves a failed approved Move
// keeps the existing Move failure behavior: visible error, unchanged
// Workspace, no automatic refresh or repeated Move.
func TestListConfirmedMoveFailureStaysVisible(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	model, ws := newMoveList(t, runner, root, confirmProfile(), "missing")
	capturesBefore := len(runner.capturedCommands())

	updated, _ := pressKey(model, keyRunes('u'))
	model = updated
	updated, moveCmd := pressKey(model, keyRunes('y'))
	model = updated
	if moveCmd == nil {
		t.Fatal("Update(y) command = nil, want the frozen Move to attempt and report its failure")
	}
	failed := moveCmd()
	if _, ok := failed.(ui.ActionErrorMsg); !ok {
		t.Fatalf("Move message = %#v, want ui.ActionErrorMsg", failed)
	}

	updated, cmd := updateMsg(model, failed)
	model = updated
	if cmd != nil {
		t.Error("Update(ActionErrorMsg) returned a command, want no automatic refresh or repeated Move")
	}
	if got := ws.Dir(); got != root {
		t.Errorf("Workspace Dir() = %q after failed Move, want %q preserved", got, root)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d after Move failure, want no automatic refresh", got)
	}
	view := model.View()
	if !strings.Contains(view, "Action error") || !strings.Contains(view, "missing") {
		t.Errorf("View() = %q, want the visible Move failure", view)
	}
}

// TestListConfirmationPreparationErrorsPrecedeTheModal proves preparation
// still runs first: a confirmed binding whose Plan cannot be prepared fails
// visibly with no modal, no operation, and no refresh.
func TestListConfirmationPreparationErrorsPrecedeTheModal(t *testing.T) {
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $3 /tmp", Confirm: true},
	}}
	model := newActionList(t, runner, profile, "one")
	capturesBefore := len(runner.capturedCommands())

	updated, cmd := pressKey(model, keyRunes('d'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(d) command = %v, want no operation on preparation failure", cmd)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no action on preparation failure", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d, want no refresh on preparation failure", capturesBefore, got)
	}
	view := model.View()
	if !strings.Contains(view, "field") {
		t.Errorf("View() = %q, want the visible preparation error", view)
	}
	if strings.Contains(view, "y/enter confirm") {
		t.Errorf("View() = %q, want no confirmation modal when preparation fails", view)
	}
}

// TestListConfirmCancelReturnsToUnchangedErrorState proves cancellation
// returns to the unchanged idle List, including a pre-existing error banner.
func TestListConfirmCancelReturnsToUnchangedErrorState(t *testing.T) {
	runner := &recordingRunner{}
	model := newActionList(t, runner, confirmProfile(), "file1")
	runner.captureErr = errors.New("refresh boom")

	updated, refreshCmd := pressKey(model, keyRunes('r'))
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(r) command = nil, want refresh command")
	}
	updated, _ = updateMsg(model, refreshCmd())
	model = updated
	if got := model.View(); !strings.Contains(got, "refresh boom") {
		t.Fatalf("View() = %q, want the refresh error banner before confirmation", got)
	}
	capturesBefore := len(runner.capturedCommands())

	updated, _ = pressKey(model, keyRunes('d'))
	model = updated
	if got := model.View(); !strings.Contains(got, "y/enter confirm") {
		t.Fatalf("View() = %q, want the confirmation modal to open over the error state", got)
	}

	updated, cmd := pressKey(model, keyRunes('n'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(n) command = %v, want no operation or refresh", cmd)
	}
	view := model.View()
	if !strings.Contains(view, "refresh boom") || !strings.Contains(view, "r to retry") {
		t.Errorf("View() = %q, want cancellation to restore the unchanged error banner", view)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d, want no refresh on cancellation", capturesBefore, got)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no action on cancellation", got)
	}
}
