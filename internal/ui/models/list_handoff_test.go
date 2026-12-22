package models_test

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
)

// fakeHandoff is a fake Handoff adapter that records the immutable commands
// it is asked to hand off and returns a scripted completion command, so
// public List tests can prove handoff phase and message behavior without a
// real terminal.
type fakeHandoff struct {
	mu       sync.Mutex
	commands []string
	argvs    [][]string
	dirs     []string
	err      error
	block    chan struct{} // when non-nil, the completion waits until closed
	started  chan struct{} // when non-nil, signaled when the completion starts
}

func (f *fakeHandoff) HandOff(c command.Cmd) tea.Cmd {
	f.mu.Lock()
	f.commands = append(f.commands, c.String())
	f.argvs = append(f.argvs, c.Args())
	f.dirs = append(f.dirs, c.Dir())
	f.mu.Unlock()
	return func() tea.Msg {
		if f.started != nil {
			select {
			case f.started <- struct{}{}:
			default:
			}
		}
		if f.block != nil {
			<-f.block
		}
		if f.err != nil {
			return ui.HandoffDoneMsg{Err: f.err}
		}
		return ui.HandoffDoneMsg{}
	}
}

func (f *fakeHandoff) handedOff() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.commands...)
}

func (f *fakeHandoff) handoffArgvs() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]string, len(f.argvs))
	for i, args := range f.argvs {
		out[i] = append([]string(nil), args...)
	}
	return out
}

func (f *fakeHandoff) handoffDirs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dirs...)
}

// newHandoffList builds a List with an injected fake Handoff and a Workspace
// rooted at root, and loads rows through the public Init refresh path,
// leaving the List idle.
func newHandoffList(t *testing.T, runner *recordingRunner, handoff *fakeHandoff, root string, profile config.Profile, rows ...string) (*models.List, *workspace.Workspace) {
	t.Helper()
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner.lines = rows
	ws := workspace.New(root)
	model := models.NewList(models.Deps{Cmd: cmd, Profile: profile, Runner: runner, Handoff: handoff, Workspace: ws})
	model.Update(model.Init()())
	return model, ws
}

func interactiveProfile() config.Profile {
	return config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "o", Command: "edit $0", Interactive: true},
		{Key: "d", Command: "cp $0 /tmp"},
	}}
}

// TestListInteractiveActionHandsOffThroughHandoffAdapter proves through the
// public List seam that an Interactive action yields the terminal through the
// injected Handoff adapter: the adapter receives the immutable prepared
// command with the exact captured argv in the current Workspace directory,
// the List returns the adapter's Bubble Tea command, and no background run or
// refresh happens.
func TestListInteractiveActionHandsOffThroughHandoffAdapter(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	handoff := &fakeHandoff{}
	model, ws := newHandoffList(t, runner, handoff, root, interactiveProfile(), "my  file.txt")
	capturesBefore := len(runner.capturedCommands())

	updated, handoffCmd := pressKey(model, keyRunes('o'))
	model = updated
	if handoffCmd == nil {
		t.Fatal("Update(o) command = nil, want the Handoff adapter's Bubble Tea command")
	}

	// The Handoff received exactly one immutable command: the prepared argv
	// with the captured Row as one direct-argv entry, in the current
	// Workspace directory.
	if got := handoff.handedOff(); len(got) != 1 || got[0] != "edit my  file.txt" {
		t.Errorf("handoffs = %q, want exactly [edit my  file.txt]", got)
	}
	wantArgs := []string{"my  file.txt"}
	if got := handoff.handoffArgvs(); len(got) != 1 || !reflect.DeepEqual(got[0], wantArgs) {
		t.Errorf("handoff argv = %q, want exactly %q", got, wantArgs)
	}
	if got := handoff.handoffDirs(); len(got) != 1 || got[0] != ws.Dir() {
		t.Errorf("handoff dirs = %q, want the current Workspace directory %q", got, ws.Dir())
	}

	// The interactive child never goes through the background Runner, and no
	// refresh happens when the handoff begins.
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no background run for an interactive action", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d when handoff began, want no refresh yet", capturesBefore, got)
	}

	// The List returns the adapter's own Bubble Tea command, whose completion
	// message is the handoff-done message carrying the exit result.
	msg := handoffCmd()
	if _, ok := msg.(ui.HandoffDoneMsg); !ok {
		t.Errorf("handoff command message = %#v, want ui.HandoffDoneMsg", msg)
	}
}

// TestListHandoffSuccessTriggersExactlyOneRefresh proves that a successful
// handoff — completion reported after terminal restoration with a nil exit
// result — causes exactly one Registered-command refresh in the current
// Workspace, with no background run, no repetition, and no success popup.
func TestListHandoffSuccessTriggersExactlyOneRefresh(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	handoff := &fakeHandoff{}
	model, ws := newHandoffList(t, runner, handoff, root, interactiveProfile(), "my  file.txt")

	updated, handoffCmd := pressKey(model, keyRunes('o'))
	model = updated
	if handoffCmd == nil {
		t.Fatal("Update(o) command = nil, want the Handoff adapter's Bubble Tea command")
	}
	done, ok := handoffCmd().(ui.HandoffDoneMsg)
	if !ok {
		t.Fatalf("handoff command message = %#v, want ui.HandoffDoneMsg", done)
	}
	if done.Err != nil {
		t.Fatalf("HandoffDoneMsg.Err = %v, want nil exit result", done.Err)
	}

	updated, refreshCmd := updateMsg(model, done)
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(HandoffDoneMsg) command = nil, want exactly one refresh")
	}
	if got := len(runner.capturedCommands()); got != 1 {
		t.Fatalf("captures before the refresh runs = %d, want only the setup refresh", got)
	}

	model.Update(refreshCmd())
	captures := runner.capturedCommands()
	if len(captures) != 2 || captures[0] != "ls" || captures[1] != "ls" {
		t.Errorf("captures = %q, want the setup refresh plus exactly one Registered-command refresh", captures)
	}
	if dirs := runner.captureDirectories(); len(dirs) != 2 || dirs[0] != ws.Dir() || dirs[1] != ws.Dir() {
		t.Errorf("refresh directories = %q, want both refreshes in the current Workspace %q", dirs, ws.Dir())
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no background run for an interactive action", got)
	}
	if got := handoff.handedOff(); len(got) != 1 {
		t.Errorf("handoffs = %q, want exactly one handoff and no repetition", got)
	}
	view := model.View()
	if !strings.Contains(view, "my  file.txt") {
		t.Errorf("View() = %q, want refreshed Rows", view)
	}
	if strings.Contains(strings.ToLower(view), "success") {
		t.Errorf("View() = %q, want no success popup", view)
	}
}

// TestListHandoffFailureStaysVisibleWithoutRefreshOrRepetition proves that a
// failed handoff — completion carrying the child's exit result — remains
// visible with no automatic refresh or repetition, and that r stays
// refresh-only.
func TestListHandoffFailureStaysVisibleWithoutRefreshOrRepetition(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	handoff := &fakeHandoff{err: errors.New("exit status 3")}
	model, _ := newHandoffList(t, runner, handoff, root, interactiveProfile(), "my  file.txt")
	capturesBefore := len(runner.capturedCommands())

	updated, handoffCmd := pressKey(model, keyRunes('o'))
	model = updated
	if handoffCmd == nil {
		t.Fatal("Update(o) command = nil, want the Handoff adapter's Bubble Tea command")
	}
	done, ok := handoffCmd().(ui.HandoffDoneMsg)
	if !ok {
		t.Fatalf("handoff command message = %#v, want ui.HandoffDoneMsg", done)
	}
	if done.Err == nil {
		t.Fatal("HandoffDoneMsg.Err = nil, want the scripted exit result")
	}

	updated, cmd := updateMsg(model, done)
	model = updated
	if cmd != nil {
		t.Error("Update(HandoffDoneMsg) returned a command, want no automatic refresh or repetition")
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d after handoff failure, want no automatic refresh", got)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no background run", got)
	}
	if got := handoff.handedOff(); len(got) != 1 {
		t.Errorf("handoffs = %q, want the failed handoff to never repeat", got)
	}
	view := model.View()
	if !strings.Contains(view, "Action error") || !strings.Contains(view, "exit status 3") {
		t.Errorf("View() = %q, want the visible handoff failure with its exit result", view)
	}

	// r retries the refresh only, never the failed interactive action.
	_, refreshCmd := pressKey(model, keyRunes('r'))
	if refreshCmd == nil {
		t.Fatal("Update(r) command = nil, want refresh-only retry")
	}
	model.Update(refreshCmd())
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q after r, want r to never run a background action", got)
	}
	if got := handoff.handedOff(); len(got) != 1 {
		t.Errorf("handoffs = %q after r, want r to never repeat the interactive action", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore+1 {
		t.Errorf("captures = %d after r, want exactly one refresh", got)
	}
}

// TestListHandoffSerializesProfileActionRefreshAndHelpKeys proves that during
// handoff the interactive child owns terminal input: the List processes no
// Profile, action, refresh, help, navigation, or quit keys, starts no
// duplicate work, and the in-flight handoff still completes normally.
func TestListHandoffSerializesProfileActionRefreshAndHelpKeys(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	handoff := &fakeHandoff{}
	model, _ := newHandoffList(t, runner, handoff, root, interactiveProfile(), "my  file.txt", "other")
	capturesBefore := len(runner.capturedCommands())

	updated, handoffCmd := pressKey(model, keyRunes('o'))
	model = updated
	if handoffCmd == nil {
		t.Fatal("Update(o) command = nil, want the Handoff adapter's Bubble Tea command")
	}

	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "background Profile action key", key: keyRunes('d')},
		{name: "duplicate interactive action key", key: keyRunes('o')},
		{name: "refresh key", key: keyRunes('r')},
		{name: "help key", key: keyRunes('?')},
		{name: "navigation key", key: tea.KeyMsg{Type: tea.KeyDown}},
		{name: "q quit key", key: keyRunes('q')},
		{name: "ctrl+c quit key", key: tea.KeyMsg{Type: tea.KeyCtrlC}},
	} {
		t.Run(test.name, func(t *testing.T) {
			updated, cmd := pressKey(model, test.key)
			model = updated
			if cmd != nil {
				t.Errorf("Update(%s) during handoff command = %v, want the key consumed by the child session", test.name, cmd)
			}
		})
	}

	if got := handoff.handedOff(); len(got) != 1 {
		t.Errorf("handoffs = %q, want no duplicate handoff during handoff", got)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no background action during handoff", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d during handoff, want no refresh", capturesBefore, got)
	}
	if view := model.View(); !strings.Contains(view, "> my  file.txt") || strings.Contains(view, "> other") {
		t.Errorf("View() = %q, want navigation during handoff to leave the selection unchanged", view)
	}

	// The in-flight handoff still completes and the List returns to work.
	updated, refreshCmd := updateMsg(model, handoffCmd())
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(HandoffDoneMsg) command = nil, want the success refresh after serialization")
	}
	model.Update(refreshCmd())
	if got := len(runner.capturedCommands()); got != capturesBefore+1 {
		t.Errorf("captures = %d after handoff completion, want exactly one refresh", got)
	}
}

// TestListConfirmedInteractiveActionFreezesRowAndPlanBeforeHandoff proves
// that confirmation from ticket 12 still freezes the selected Row and
// prepared Plan before handoff begins: nothing is handed off while the modal
// is pending, navigation cannot change the frozen Row, and approval hands off
// exactly the frozen Plan.
func TestListConfirmedInteractiveActionFreezesRowAndPlanBeforeHandoff(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	handoff := &fakeHandoff{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "o", Command: "edit $0", Interactive: true, Confirm: true},
	}}
	model, _ := newHandoffList(t, runner, handoff, root, profile, "file1", "file2")
	capturesBefore := len(runner.capturedCommands())

	updated, cmd := pressKey(model, keyRunes('o'))
	model = updated
	if cmd != nil {
		t.Errorf("Update(o) command = %v, want no handoff before approval", cmd)
	}
	if got := handoff.handedOff(); len(got) != 0 {
		t.Errorf("handoffs = %q, want nothing handed off while confirmation is pending", got)
	}
	if view := model.View(); !strings.Contains(view, "Row: file1") || !strings.Contains(view, "Command: edit file1") {
		t.Errorf("View() = %q, want the modal to present the frozen Row and Plan", view)
	}

	// Navigation that would move the selection to file2 is consumed.
	updated, navCmd := pressKey(model, tea.KeyMsg{Type: tea.KeyDown})
	model = updated
	if navCmd != nil {
		t.Errorf("Update(down) while confirming command = %v, want navigation serialized", navCmd)
	}
	if view := model.View(); !strings.Contains(view, "Row: file1") || strings.Contains(view, "Row: file2") {
		t.Errorf("View() = %q, want the frozen Row file1 to survive navigation input", view)
	}

	// Approval hands off exactly the frozen Plan prepared from file1.
	updated, handoffCmd := pressKey(model, keyRunes('y'))
	model = updated
	if handoffCmd == nil {
		t.Fatal("Update(y) command = nil, want the frozen interactive Plan to hand off")
	}
	wantArgs := []string{"file1"}
	if got := handoff.handoffArgvs(); len(got) != 1 || !reflect.DeepEqual(got[0], wantArgs) {
		t.Errorf("handoff argv = %q, want exactly the frozen Plan arguments %q", got, wantArgs)
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want no background run for the interactive action", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew from %d to %d before handoff completion, want no refresh yet", capturesBefore, got)
	}

	updated, refreshCmd := updateMsg(model, handoffCmd())
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(HandoffDoneMsg) command = nil, want exactly one refresh after approval")
	}
	model.Update(refreshCmd())
	if got := len(runner.capturedCommands()); got != capturesBefore+1 {
		t.Errorf("captures = %d after handoff completion, want exactly one refresh", got)
	}
}

// TestListCloseNeverCancelsInteractiveChild proves that List cleanup remains
// responsible only for background work: Close during handoff leaves the
// interactive child running, and the Handoff-owned lifecycle still delivers
// its completion afterward.
func TestListCloseNeverCancelsInteractiveChild(t *testing.T) {
	root := t.TempDir()
	runner := &recordingRunner{}
	handoff := &fakeHandoff{block: make(chan struct{}), started: make(chan struct{}, 1)}
	model, _ := newHandoffList(t, runner, handoff, root, interactiveProfile(), "my  file.txt")

	updated, handoffCmd := pressKey(model, keyRunes('o'))
	model = updated
	if handoffCmd == nil {
		t.Fatal("Update(o) command = nil, want the Handoff adapter's Bubble Tea command")
	}
	result := make(chan tea.Msg, 1)
	go func() { result <- handoffCmd() }()
	<-handoff.started

	// Close is idempotent and cancels background work only; the interactive
	// child is parked in the Handoff and must not be canceled by it.
	model.Close()
	model.Close()
	select {
	case msg := <-result:
		t.Fatalf("Close delivered %#v, want the interactive child left running under the Handoff", msg)
	default:
	}

	// The Handoff owns the child lifecycle: releasing the child still
	// delivers its completion, which the List processes normally.
	close(handoff.block)
	done, ok := (<-result).(ui.HandoffDoneMsg)
	if !ok {
		t.Fatalf("handoff completion = %#v, want ui.HandoffDoneMsg", done)
	}
	updated, refreshCmd := updateMsg(model, done)
	model = updated
	if refreshCmd == nil {
		t.Fatal("Update(HandoffDoneMsg) command = nil, want the success refresh after Close left the child running")
	}
}
