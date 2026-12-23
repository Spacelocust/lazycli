package models_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
)

func TestListActionFailureShowsDistinctErrorWithoutRefreshOrRepetition(t *testing.T) {
	runner := &recordingRunner{runErr: errors.New("boom")}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $0 /tmp"},
	}}
	model := newActionList(t, runner, profile, "file1")
	capturesBefore := len(runner.capturedCommands())

	_, runCmd := pressKey(model, keyRunes('d'))
	if runCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	failed := runCmd()
	if _, ok := failed.(ui.ActionErrorMsg); !ok {
		t.Fatalf("action message = %#v, want ui.ActionErrorMsg", failed)
	}

	updated, cmd := model.Update(failed)
	if cmd != nil {
		t.Error("Update(ActionErrorMsg) returned a command, want no automatic refresh or repetition")
	}
	model = updated.(*models.List)
	if got := len(runner.capturedCommands()); got != capturesBefore {
		t.Errorf("captures grew to %d after action failure, want no automatic refresh", got)
	}
	if got := runner.runs(); len(got) != 1 {
		t.Errorf("runs = %q, want the failed action to never repeat", got)
	}

	view := model.View()
	for _, want := range []string{"Action error", "boom", "r to refresh rows only", "the action is not repeated"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() = %q, want action failure text containing %q", view, want)
		}
	}
	if strings.Contains(view, "r to retry") {
		t.Errorf("View() = %q, want action failure text distinct from refresh retry text", view)
	}

	// r retries the refresh only, never the failed action.
	_, refreshCmd := pressKey(model, keyRunes('r'))
	if refreshCmd == nil {
		t.Fatal("Update(r) command = nil, want refresh-only retry")
	}
	model.Update(refreshCmd())
	if got := runner.runs(); len(got) != 1 {
		t.Errorf("runs = %q after r, want r to never repeat the action", got)
	}
	if got := len(runner.capturedCommands()); got != capturesBefore+1 {
		t.Errorf("captures = %d after r, want exactly one refresh", got)
	}
}

func TestListRefreshFailureHasDistinctTextAndRRetriesRefreshOnly(t *testing.T) {
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $0 /tmp"},
	}}
	model := newActionList(t, runner, profile, "file1")
	runner.captureErr = errors.New("refresh boom")

	_, refreshCmd := pressKey(model, keyRunes('r'))
	if refreshCmd == nil {
		t.Fatal("Update(r) command = nil, want refresh command")
	}
	failed := refreshCmd()
	if _, ok := failed.(ui.RefreshErrorMsg); !ok {
		t.Fatalf("refresh message = %#v, want ui.RefreshErrorMsg", failed)
	}
	updated, cmd := model.Update(failed)
	if cmd != nil {
		t.Error("Update(RefreshErrorMsg) returned a command, want the TUI to remain open")
	}
	model = updated.(*models.List)

	view := model.View()
	for _, want := range []string{"refresh boom", "r to retry"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() = %q, want refresh failure text containing %q", view, want)
		}
	}
	if strings.Contains(view, "Action error") {
		t.Errorf("View() = %q, want refresh failure text distinct from action failure text", view)
	}

	if _, retry := pressKey(model, keyRunes('r')); retry == nil {
		t.Error("Update(r) after refresh failure = nil command, want r to retry the refresh")
	}
	if got := runner.runs(); len(got) != 0 {
		t.Errorf("runs = %q, want r to never trigger an action", got)
	}
}

func TestListBusyPhasesRejectDuplicateActionAndRefreshInput(t *testing.T) {
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $0 /tmp"},
	}}
	model := newActionList(t, runner, profile, "file1")

	// Running phase: duplicate action and refresh input are rejected.
	_, runCmd := pressKey(model, keyRunes('d'))
	if runCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	if _, duplicate := pressKey(model, keyRunes('d')); duplicate != nil {
		t.Error("Update(d) while running returned a command, want duplicate action input rejected")
	}
	if _, duplicate := pressKey(model, keyRunes('r')); duplicate != nil {
		t.Error("Update(r) while running returned a command, want refresh input rejected")
	}

	// The success refresh moves the List into the refreshing phase, which also
	// rejects duplicate input.
	updated, refreshCmd := model.Update(runCmd())
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want the success refresh")
	}
	model = updated.(*models.List)
	if _, duplicate := pressKey(model, keyRunes('r')); duplicate != nil {
		t.Error("Update(r) while refreshing returned a command, want duplicate refresh input rejected")
	}
	if _, duplicate := pressKey(model, keyRunes('d')); duplicate != nil {
		t.Error("Update(d) while refreshing returned a command, want action input rejected")
	}

	model.Update(refreshCmd())
	if got := runner.runs(); len(got) != 1 {
		t.Errorf("runs = %q, want exactly one action run", got)
	}
	if got := len(runner.capturedCommands()); got != 2 {
		t.Errorf("captures = %d, want the setup refresh plus exactly one success refresh", got)
	}

	// Back to idle, refresh input is accepted again.
	if _, refresh := pressKey(model, keyRunes('r')); refresh == nil {
		t.Error("Update(r) while idle = nil command, want refresh accepted again")
	}
}

// blockingRunner blocks Run and CaptureLines until the List context is
// canceled, proving that quitting and Close terminate background children.
type blockingRunner struct {
	mu             sync.Mutex
	runCommands    []string
	captures       []string
	runStarted     chan struct{}
	captureStarted chan struct{}
}

func (r *blockingRunner) Run(ctx context.Context, c command.Cmd) error {
	r.mu.Lock()
	r.runCommands = append(r.runCommands, c.String())
	r.mu.Unlock()
	if r.runStarted != nil {
		close(r.runStarted)
	}
	<-ctx.Done()
	return ctx.Err()
}

func (r *blockingRunner) CaptureLines(ctx context.Context, c command.Cmd) ([]string, error) {
	r.mu.Lock()
	r.captures = append(r.captures, c.String())
	r.mu.Unlock()
	if r.captureStarted != nil {
		close(r.captureStarted)
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func newBlockingList(t *testing.T, runner command.Runner, profile config.Profile, rows ...string) *models.List {
	t.Helper()
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := models.NewList(models.Deps{Cmd: cmd, Profile: profile, Runner: runner, Handoff: &fakeHandoff{}, Workspace: workspace.New(t.TempDir())})
	items := make([]list.Item, len(rows))
	for i, row := range rows {
		items[i] = components.Row(row)
	}
	model.Update(ui.UpdateMsg[[]list.Item]{Value: items})
	return model
}

func actionProfile() config.Profile {
	return config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "cp $0 /tmp"},
	}}
}

func TestListQuitCancelsRunningAction(t *testing.T) {
	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "q", key: keyRunes('q')},
		{name: "ctrl+c", key: tea.KeyMsg{Type: tea.KeyCtrlC}},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &blockingRunner{runStarted: make(chan struct{})}
			model := newBlockingList(t, runner, actionProfile(), "file1")

			_, runCmd := pressKey(model, keyRunes('d'))
			if runCmd == nil {
				t.Fatal("Update(d) command = nil, want action command")
			}
			result := make(chan tea.Msg, 1)
			go func() { result <- runCmd() }()
			<-runner.runStarted

			_, quit := pressKey(model, test.key)
			if quit == nil {
				t.Fatal("Update(quit key) command = nil, want quit")
			}
			if _, ok := quit().(tea.QuitMsg); !ok {
				t.Error("Update(quit key) command did not produce tea.QuitMsg")
			}

			select {
			case msg := <-result:
				if _, ok := msg.(ui.ActionErrorMsg); !ok {
					t.Errorf("canceled action message = %#v, want ui.ActionErrorMsg from context cancellation", msg)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("running action was not canceled on quit, want the background child terminated")
			}
		})
	}
}

func TestListQuitCancelsInflightRefresh(t *testing.T) {
	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "q", key: keyRunes('q')},
		{name: "ctrl+c", key: tea.KeyMsg{Type: tea.KeyCtrlC}},
	} {
		t.Run(test.name, func(t *testing.T) {
			runner := &blockingRunner{captureStarted: make(chan struct{})}
			model := newBlockingList(t, runner, actionProfile(), "file1")

			_, refreshCmd := pressKey(model, keyRunes('r'))
			if refreshCmd == nil {
				t.Fatal("Update(r) command = nil, want refresh command")
			}
			result := make(chan tea.Msg, 1)
			go func() { result <- refreshCmd() }()
			<-runner.captureStarted

			_, quit := pressKey(model, test.key)
			if quit == nil {
				t.Fatal("Update(quit key) command = nil, want quit")
			}
			if _, ok := quit().(tea.QuitMsg); !ok {
				t.Error("Update(quit key) command did not produce tea.QuitMsg")
			}

			select {
			case msg := <-result:
				if _, ok := msg.(ui.RefreshErrorMsg); !ok {
					t.Errorf("canceled refresh message = %#v, want ui.RefreshErrorMsg from context cancellation", msg)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("in-flight refresh was not canceled on quit, want the refresh child terminated")
			}
		})
	}
}

func TestListCloseIsIdempotentAndCancelsBackgroundChildren(t *testing.T) {
	runner := &blockingRunner{runStarted: make(chan struct{})}
	model := newBlockingList(t, runner, actionProfile(), "file1")

	model.Close()
	model.Close()

	_, runCmd := pressKey(model, keyRunes('d'))
	if runCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	result := make(chan tea.Msg, 1)
	go func() { result <- runCmd() }()
	<-runner.runStarted

	model.Close()
	select {
	case msg := <-result:
		if _, ok := msg.(ui.ActionErrorMsg); !ok {
			t.Errorf("canceled action message = %#v, want ui.ActionErrorMsg from Close cancellation", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("running action was not canceled by Close, want background children terminated")
	}
}
