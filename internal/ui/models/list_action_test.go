package models_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	tea "github.com/charmbracelet/bubbletea"
)

// recordingRunner is a fake Runner that records the commands it is asked to
// execute so tests can prove dispatch, argv, and refresh counts.
type recordingRunner struct {
	mu          sync.Mutex
	runCommands []string
	captures    []string
	lines       []string
	runErr      error
	captureErr  error
}

func (r *recordingRunner) Run(_ context.Context, c command.Cmd) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runCommands = append(r.runCommands, c.String())
	return r.runErr
}

func (r *recordingRunner) CaptureLines(_ context.Context, c command.Cmd) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.captures = append(r.captures, c.String())
	return r.lines, r.captureErr
}

func (r *recordingRunner) runs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.runCommands...)
}

func (r *recordingRunner) capturedCommands() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.captures...)
}

func keyRunes(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

// newActionList builds a List with the given Profile and loads rows through
// the public Init refresh path, leaving the List idle.
func newActionList(t *testing.T, runner *recordingRunner, profile config.Profile, rows ...string) *models.List {
	t.Helper()
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner.lines = rows
	model := models.NewList(models.Deps{Cmd: cmd, Profile: profile, Runner: runner})
	model.Update(model.Init()())
	return model
}

func pressKey(model *models.List, msg tea.KeyMsg) (*models.List, tea.Cmd) {
	updated, cmd := model.Update(msg)
	return updated.(*models.List), cmd
}

func TestListDispatchesProfileActionBeforeCoreAndBubblesDefaults(t *testing.T) {
	newProfile := func() config.Profile {
		return config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
			{Key: "d", Command: "cp $0 /tmp"},
			{Key: "r", Command: "cp $0 /tmp"},
			{Key: "q", Command: "cp $0 /tmp"},
		}}
	}

	t.Run("profile key runs the action with the selected Row argv", func(t *testing.T) {
		runner := &recordingRunner{}
		model := newActionList(t, runner, newProfile(), "file1")

		_, runCmd := pressKey(model, keyRunes('d'))
		if runCmd == nil {
			t.Fatal("Update(d) command = nil, want action command")
		}
		if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
			t.Fatalf("action message = %#v, want ui.ActionSucceededMsg", msg)
		}
		if got := runner.runs(); len(got) != 1 || got[0] != "cp file1 /tmp" {
			t.Errorf("runs = %q, want exactly [cp file1 /tmp]", got)
		}
	})

	t.Run("profile key precedes the core refresh key", func(t *testing.T) {
		runner := &recordingRunner{}
		model := newActionList(t, runner, newProfile(), "file1")
		capturesBefore := len(runner.capturedCommands())

		_, runCmd := pressKey(model, keyRunes('r'))
		if runCmd == nil {
			t.Fatal("Update(r) command = nil, want the Profile action command")
		}
		if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
			t.Fatalf("action message = %#v, want ui.ActionSucceededMsg, not a refresh", msg)
		}
		if got := runner.runs(); len(got) != 1 || got[0] != "cp file1 /tmp" {
			t.Errorf("runs = %q, want the Profile action to win over core refresh", got)
		}
		if got := len(runner.capturedCommands()); got != capturesBefore {
			t.Errorf("captures grew from %d to %d, want no refresh when the Profile claims r", capturesBefore, got)
		}
	})

	t.Run("profile key precedes the Bubbles quit default", func(t *testing.T) {
		runner := &recordingRunner{}
		model := newActionList(t, runner, newProfile(), "file1")

		_, runCmd := pressKey(model, keyRunes('q'))
		if runCmd == nil {
			t.Fatal("Update(q) command = nil, want the Profile action command")
		}
		if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
			t.Fatalf("action message = %#v, want ui.ActionSucceededMsg, not tea.QuitMsg", msg)
		}
		if got := runner.runs(); len(got) != 1 {
			t.Errorf("runs = %q, want the Profile action to win over the quit default", got)
		}
	})
}

func TestListSuccessfulActionTriggersExactlyOneRefresh(t *testing.T) {
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $0 /tmp"},
	}}
	model := newActionList(t, runner, profile, "file1")

	_, runCmd := pressKey(model, keyRunes('d'))
	if runCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	succeeded := runCmd()

	updated, refreshCmd := model.Update(succeeded)
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want exactly one refresh")
	}
	if got := runner.capturedCommands(); len(got) != 1 {
		t.Fatalf("captures before the refresh runs = %q, want only the setup refresh", got)
	}

	model = updated.(*models.List)
	model.Update(refreshCmd())

	captures := runner.capturedCommands()
	if len(captures) != 2 || captures[0] != "ls" || captures[1] != "ls" {
		t.Errorf("captures = %q, want the setup refresh plus exactly one Registered-command refresh", captures)
	}
	if got := runner.runs(); len(got) != 1 {
		t.Errorf("runs = %q, want exactly one action run and no repetition", got)
	}
	view := model.View()
	if !strings.Contains(view, "file1") {
		t.Errorf("View() = %q, want refreshed Rows", view)
	}
	if strings.Contains(strings.ToLower(view), "success") {
		t.Errorf("View() = %q, want no success popup", view)
	}
}

func TestListPreparationErrorsAreVisibleAndRunNothing(t *testing.T) {
	for _, test := range []struct {
		name    string
		binding config.KeyBinding
		rows    []string
		want    string
	}{
		{name: "no selection", binding: config.KeyBinding{Key: "d", Command: "cp $0 /tmp"}, want: "no row selected"},
		{name: "invalid grammar", binding: config.KeyBinding{Key: "d", Command: "a | b"}, rows: []string{"one"}, want: "|"},
		{name: "missing field", binding: config.KeyBinding{Key: "d", Command: "cp $3 /tmp"}, rows: []string{"one"}, want: "field"},
		{name: "trailing placeholder", binding: config.KeyBinding{Key: "d", Command: "open $0"}, rows: []string{"one"}, want: "trailing placeholder"},
		{name: "Move", binding: config.KeyBinding{Key: "d", Command: "cd $0"}, rows: []string{"one"}, want: "Move"},
		{name: "confirmation gate", binding: config.KeyBinding{Key: "d", Command: "cp $0 /tmp", Confirm: true}, rows: []string{"one"}, want: "confirmation"},
		{name: "interactive gate", binding: config.KeyBinding{Key: "d", Command: "top", Interactive: true}, rows: []string{"one"}, want: "interactive"},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &recordingRunner{}
			profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{test.binding}}
			model := newActionList(t, runner, profile, test.rows...)

			_, cmd := pressKey(model, keyRunes('d'))
			if cmd != nil {
				t.Errorf("Update(d) command = %v, want no operation", cmd)
			}
			if got := runner.runs(); len(got) != 0 {
				t.Errorf("runs = %q, want no action on preparation failure", got)
			}
			if got := model.View(); !strings.Contains(got, test.want) {
				t.Errorf("View() = %q, want a visible preparation error containing %q", got, test.want)
			}
		})
	}
}
