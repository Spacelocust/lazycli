package models_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
)

// newMoveList builds a List with an injected Workspace rooted at root and
// loads rows through the public Init refresh path, leaving the List idle.
func newMoveList(t *testing.T, runner *recordingRunner, root string, profile config.Profile, rows ...string) (*models.List, *workspace.Workspace) {
	t.Helper()
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner.lines = rows
	ws := workspace.New(root)
	model := models.NewList(models.Deps{Cmd: cmd, Profile: profile, Runner: runner, Workspace: ws})
	model.Update(model.Init()())
	return model, ws
}

// updateMsg delivers one message through the public Update seam and returns
// the updated List, mirroring the pressKey helper for non-key messages.
func updateMsg(model *models.List, msg tea.Msg) (*models.List, tea.Cmd) {
	updated, cmd := model.Update(msg)
	return updated.(*models.List), cmd
}

func moveProfile() config.Profile {
	return config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "u", Command: "cd $0"},
		{Key: "d", Command: "cp $0 /tmp"},
	}}
}

// TestListMoveSuccessRefreshesExactlyOnceInNewWorkspaceDirectory proves
// through the public List seam that a successful Move updates the logical
// Workspace and causes exactly one Registered-command refresh in the new
// directory.
func TestListMoveSuccessRefreshesExactlyOnceInNewWorkspaceDirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	runner := &recordingRunner{}
	model, ws := newMoveList(t, runner, root, moveProfile(), "sub")

	updated, moveCmd := pressKey(model, keyRunes('u'))
	model = updated
	if moveCmd == nil {
		t.Fatal("Update(u) command = nil, want Move command")
	}
	if msg := moveCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("Move message = %#v, want ui.ActionSucceededMsg", msg)
	}
	if got := ws.Dir(); got != sub {
		t.Errorf("Workspace Dir() = %q, want the Move target %q", got, sub)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want Move to never run an external command", got)
	}

	model, refreshCmd := updateMsg(model, ui.ActionSucceededMsg{})
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want exactly one refresh")
	}
	model.Update(refreshCmd())

	captures := runner.capturedCommands()
	if len(captures) != 2 || captures[0] != "ls" || captures[1] != "ls" {
		t.Errorf("captures = %q, want the setup refresh plus exactly one Registered-command refresh", captures)
	}
	dirs := runner.captureDirectories()
	if len(dirs) != 2 || dirs[0] != root || dirs[1] != sub {
		t.Errorf("refresh directories = %q, want the setup refresh in %q and the Move refresh in %q", dirs, root, sub)
	}
}

// TestListLaterActionsUseCurrentWorkspaceDirectory proves that after a Move,
// later background Actions and their success refresh run in the new logical
// Workspace directory.
func TestListLaterActionsUseCurrentWorkspaceDirectory(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	runner := &recordingRunner{}
	model, _ := newMoveList(t, runner, root, moveProfile(), "sub")

	updated, moveCmd := pressKey(model, keyRunes('u'))
	model = updated
	if msg := moveCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("Move message = %#v, want ui.ActionSucceededMsg", msg)
	}
	model, refreshCmd := updateMsg(model, ui.ActionSucceededMsg{})
	model.Update(refreshCmd())

	// A later action runs in the moved-to Workspace directory.
	updated, runCmd := pressKey(model, keyRunes('d'))
	model = updated
	if runCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("action message = %#v, want ui.ActionSucceededMsg", msg)
	}
	runDirs := runner.runDirectories()
	if len(runDirs) != 1 || runDirs[0] != sub {
		t.Errorf("action directories = %q, want exactly one action in the current Workspace %q", runDirs, sub)
	}

	// Its success refresh also uses the current Workspace directory.
	model, refreshCmd = updateMsg(model, ui.ActionSucceededMsg{})
	model.Update(refreshCmd())
	dirs := runner.captureDirectories()
	if got := dirs[len(dirs)-1]; got != sub {
		t.Errorf("last refresh directory = %q, want the current Workspace %q", got, sub)
	}
}

// TestListMoveFailurePreservesWorkspaceWithoutRefreshOrRepetition proves that
// a directory failure stays visible, leaves the previous Workspace unchanged,
// and never refreshes or repeats the Move; r remains refresh-only.
func TestListMoveFailurePreservesWorkspaceWithoutRefreshOrRepetition(t *testing.T) {
	for _, test := range []struct {
		name    string
		setup   func(t *testing.T, root string)
		row     string
		wantErr string
	}{
		{name: "missing directory", row: "missing", wantErr: "missing"},
		{name: "regular file is not a directory", setup: func(t *testing.T, root string) {
			if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o600); err != nil {
				t.Fatalf("WriteFile() error = %v", err)
			}
		}, row: "file.txt", wantErr: "not a directory"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if test.setup != nil {
				test.setup(t, root)
			}
			runner := &recordingRunner{}
			model, ws := newMoveList(t, runner, root, moveProfile(), test.row)
			capturesBefore := len(runner.capturedCommands())

			updated, moveCmd := pressKey(model, keyRunes('u'))
			model = updated
			if moveCmd == nil {
				t.Fatal("Update(u) command = nil, want the Move attempt to report its failure")
			}
			failed := moveCmd()
			if _, ok := failed.(ui.ActionErrorMsg); !ok {
				t.Fatalf("Move message = %#v, want ui.ActionErrorMsg", failed)
			}

			model, cmd := updateMsg(model, failed)
			if cmd != nil {
				t.Error("Update(ActionErrorMsg) returned a command, want no automatic refresh or repeated Move")
			}
			if got := ws.Dir(); got != root {
				t.Errorf("Workspace Dir() = %q after failed Move, want the previous directory %q preserved", got, root)
			}
			if got := len(runner.capturedCommands()); got != capturesBefore {
				t.Errorf("captures grew to %d after Move failure, want no automatic refresh", got)
			}
			if got := runner.runs(); len(got) != 0 {
				t.Errorf("runs = %q, want Move to never run an external command", got)
			}
			view := model.View()
			if !strings.Contains(view, "Action error") || !strings.Contains(view, test.wantErr) {
				t.Errorf("View() = %q, want the visible Move failure containing %q", view, test.wantErr)
			}

			// r refreshes only, in the preserved Workspace directory.
			updated, refreshCmd := pressKey(model, keyRunes('r'))
			model = updated
			if refreshCmd == nil {
				t.Fatal("Update(r) command = nil, want refresh-only retry")
			}
			model.Update(refreshCmd())
			if got := ws.Dir(); got != root {
				t.Errorf("Workspace Dir() = %q after r, want r to never repeat the Move", got)
			}
			if got := runner.runs(); len(got) != 0 {
				t.Errorf("runs = %q after r, want r to never repeat the Move as an action", got)
			}
			dirs := runner.captureDirectories()
			if got := dirs[len(dirs)-1]; got != root {
				t.Errorf("refresh directory after r = %q, want the preserved Workspace %q", got, root)
			}
		})
	}
}

// TestListMovePreparationErrorsRunNothing proves missing fields, ambiguous
// captures, and empty captures stay visible preparation errors with no Move,
// no refresh, and an unchanged Workspace.
func TestListMovePreparationErrorsRunNothing(t *testing.T) {
	for _, test := range []struct {
		name    string
		binding config.KeyBinding
		row     string
		want    string
	}{
		{name: "missing field", binding: config.KeyBinding{Key: "u", Command: "cd $5"}, row: "a", want: "field"},
		{name: "ambiguous capture", binding: config.KeyBinding{Key: "u", Command: "cd $1"}, row: "a  b", want: "ambiguous"},
		{name: "empty capture", binding: config.KeyBinding{Key: "u", Command: "cd $0"}, row: "", want: "empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			runner := &recordingRunner{}
			profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{test.binding}}
			model, ws := newMoveList(t, runner, root, profile, test.row)
			capturesBefore := len(runner.capturedCommands())

			updated, cmd := pressKey(model, keyRunes('u'))
			model = updated
			if cmd != nil {
				t.Errorf("Update(u) command = %v, want no operation on preparation failure", cmd)
			}
			if got := ws.Dir(); got != root {
				t.Errorf("Workspace Dir() = %q, want the previous directory %q unchanged", got, root)
			}
			if got := len(runner.capturedCommands()); got != capturesBefore {
				t.Errorf("captures grew to %d on preparation failure, want no refresh", got)
			}
			if got := model.View(); !strings.Contains(got, test.want) {
				t.Errorf("View() = %q, want a visible preparation error containing %q", got, test.want)
			}
		})
	}
}

// TestListMoveConfirmationGateRemains proves the ticket-12 confirmation gate
// still applies to Moves: a confirmed Move fails visibly and changes nothing.
func TestListMoveConfirmationGateRemains(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "u", Command: "cd $0", Confirm: true},
	}}
	model, ws := newMoveList(t, runner, root, profile, "sub")
	capturesBefore := len(runner.capturedCommands())

	updated, cmd := pressKey(model, keyRunes('u'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(u) command = %v, want no operation while confirmation is unsupported", cmd)
	}
	if got := ws.Dir(); got != root {
		t.Errorf("Workspace Dir() = %q, want the previous directory %q unchanged", got, root)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d, want no refresh", got)
	}
	if got := model.View(); !strings.Contains(got, "confirmation") {
		t.Errorf("View() = %q, want the visible confirmation gate", got)
	}
}

// TestListWithoutInjectedWorkspaceRefreshesInInvocationDirectory pins the
// compatibility wrapper: existing callers that inject no Workspace get one
// rooted at the invocation directory.
func TestListWithoutInjectedWorkspaceRefreshesInInvocationDirectory(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	runner := &recordingRunner{}
	newActionList(t, runner, config.Profile{Name: "ls"}, "file1")

	dirs := runner.captureDirectories()
	if len(dirs) != 1 || dirs[0] != wd {
		t.Errorf("refresh directories = %q, want exactly one refresh in the invocation directory %q", dirs, wd)
	}
}

// TestListMoveUsesWorkspaceDirectoryForRealRefreshAndLaterActions proves with
// real helper processes through the public List seam that a Move changes the
// directory of the Registered-command refresh and of later Actions, without
// changing the process-global directory.
func TestListMoveUsesWorkspaceDirectoryForRealRefreshAndLaterActions(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	wantSub, err := filepath.EvalSymlinks(sub)
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	before, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}

	registered, err := command.New(os.Args[0], "-test.run=TestMoveHelperProcess", "lazycli-move-helper", "pwd")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "u", Command: "cd $0"},
		{Key: "d", Command: fmt.Sprintf("%s -test.run=TestMoveHelperProcess lazycli-move-helper pwd-fail", os.Args[0])},
	}}
	ws := workspace.New(root)
	model := models.NewList(models.Deps{Cmd: registered, Profile: profile, Runner: command.OSRunner{}, Workspace: ws})
	model.Update(ui.UpdateMsg[[]list.Item]{Value: []list.Item{components.Row("sub")}})

	updated, moveCmd := pressKey(model, keyRunes('u'))
	model = updated
	if moveCmd == nil {
		t.Fatal("Update(u) command = nil, want Move command")
	}
	if msg := moveCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("Move message = %#v, want ui.ActionSucceededMsg from the real Workspace", msg)
	}

	model, refreshCmd := updateMsg(model, ui.ActionSucceededMsg{})
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want exactly one refresh")
	}
	model.Update(refreshCmd())
	if got := model.View(); !strings.Contains(got, wantSub) {
		t.Errorf("View() = %q, want the real refresh Rows produced in the new Workspace directory %q", got, wantSub)
	}

	// A later action runs in the new Workspace directory too: the helper
	// reports its working directory on stderr and fails.
	updated, actionCmd := pressKey(model, keyRunes('d'))
	model = updated
	if actionCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	msg := actionCmd()
	actionErr, ok := msg.(ui.ActionErrorMsg)
	if !ok {
		t.Fatalf("action message = %#v, want ui.ActionErrorMsg from the real helper", msg)
	}
	if !strings.Contains(actionErr.Err.Error(), wantSub) {
		t.Errorf("action error = %q, want the later action to run in the new Workspace directory %q", actionErr.Err, wantSub)
	}

	after, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if after != before {
		t.Errorf("process directory changed from %q to %q, want no process-wide chdir", before, after)
	}
}

// TestMoveHelperProcess is the helper entry point for the real-Workspace List
// test. The marker keeps direct `go test` runs inert.
func TestMoveHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "lazycli-move-helper" || i+1 >= len(os.Args) {
			continue
		}
		wd, _ := os.Getwd()
		switch os.Args[i+1] {
		case "pwd":
			fmt.Fprintln(os.Stdout, wd)
			os.Exit(0)
		case "pwd-fail":
			fmt.Fprintln(os.Stderr, wd)
			os.Exit(1)
		}
		return
	}
}
