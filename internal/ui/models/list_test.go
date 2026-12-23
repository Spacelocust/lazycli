package models_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type fakeRunner struct {
	lines []string
	err   error
}

func (f *fakeRunner) CaptureLines(_ context.Context, _ command.Cmd) ([]string, error) {
	return f.lines, f.err
}

func (f *fakeRunner) Run(_ context.Context, _ command.Cmd) error {
	return f.err
}

func newTestList(t *testing.T, cmd command.Cmd, runner command.Runner, linesToSkip int) *models.List {
	t.Helper()
	return models.NewList(models.Deps{Cmd: cmd, Runner: runner, LinesToSkip: linesToSkip, Handoff: &fakeHandoff{}, Workspace: workspace.New(t.TempDir())})
}

func TestListShowsRefreshError(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := newTestList(t, cmd, &fakeRunner{err: errors.New("boom")}, 0)

	updated, updateCmd := model.Update(model.Init()())
	if updateCmd != nil {
		t.Error("Update() returned a command after a refresh error, want the TUI to remain open")
	}
	if got := updated.(*models.List).View(); !strings.Contains(got, "boom") {
		t.Errorf("View() = %q, want refresh error %q", got, "boom")
	}
}

func TestListErrorViewFitsTerminalAndShowsRetry(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := newTestList(t, cmd, &fakeRunner{err: errors.New("boom")}, 0)
	model.Update(tea.WindowSizeMsg{Width: 40, Height: 5})
	model.Update(model.Init()())

	view := model.View()
	if !strings.Contains(view, "r to retry") {
		t.Errorf("View() = %q, want retry instructions", view)
	}
	if got := lipgloss.Height(view); got > 5 {
		t.Errorf("View() height = %d, want at most terminal height 5", got)
	}
}

func TestListRefreshesOnRAndClearsError(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner := &fakeRunner{err: errors.New("boom")}
	model := newTestList(t, cmd, runner, 0)
	model.Update(model.Init()())

	runner.err = nil
	runner.lines = []string{"fresh"}
	updated, refresh := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	if refresh == nil {
		t.Fatal("Update(r) command = nil, want refresh command")
	}
	refreshed, _ := updated.(*models.List).Update(refresh())
	got := refreshed.(*models.List).View()
	if !strings.Contains(got, "fresh") {
		t.Errorf("View() = %q, want refreshed row %q", got, "fresh")
	}
	if strings.Contains(got, "boom") {
		t.Errorf("View() still contains old error after successful refresh:\n%s", got)
	}
}

func TestListQuitsOnQAndEscape(t *testing.T) {
	for _, test := range []struct {
		name string
		key  tea.KeyMsg
	}{
		{name: "q", key: tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}}},
		{name: "escape", key: tea.KeyMsg{Type: tea.KeyEsc}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd, err := command.New("ls")
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			model := newTestList(t, cmd, &fakeRunner{}, 0)

			_, quit := model.Update(test.key)
			if quit == nil {
				t.Fatal("Update() command = nil, want quit command")
			}
			if _, ok := quit().(tea.QuitMsg); !ok {
				t.Error("Update() command did not produce tea.QuitMsg")
			}
		})
	}
}

func TestListKeepsRowsOpaqueForDeferredActions(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := newTestList(t, cmd, &fakeRunner{lines: []string{"short"}}, 0)
	model.Update(model.Init()())

	if _, action := model.Update(tea.KeyMsg{Type: tea.KeyEnter}); action != nil {
		t.Error("Update(enter) returned a deferred action command")
	}
}

func TestListKeepsFilteringDisabled(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := newTestList(t, cmd, &fakeRunner{lines: []string{"row"}}, 0)
	model.Update(model.Init()())
	model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})

	if got := model.View(); strings.Contains(got, "Filter:") {
		t.Errorf("View() entered unrequested filter mode:\n%s", got)
	}
}

func TestListFitsTerminalHeight(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := newTestList(t, cmd, &fakeRunner{}, 0)
	model.Update(tea.WindowSizeMsg{Width: 40, Height: 7})

	if got := lipgloss.Height(model.View()); got != 7 {
		t.Errorf("View() height = %d, want terminal height 7", got)
	}
}

func TestListShortHelpIncludesRefresh(t *testing.T) {
	cmd, err := command.New("ls")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	model := newTestList(t, cmd, &fakeRunner{}, 0)

	if got := model.View(); !strings.Contains(got, "refresh") {
		t.Errorf("View() = %q, want refresh in short help", got)
	}
}

func TestListDisplaysRowsAfterSkippedLines(t *testing.T) {
	cmd, err := command.New("ls", "-l")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner := &fakeRunner{lines: []string{"total 2", "first", "second"}}
	model := newTestList(t, cmd, runner, 1)

	msg := model.Init()()
	updated, _ := model.Update(msg)
	got := updated.(*models.List).View()

	if strings.Contains(got, "total 2") {
		t.Errorf("View() contains skipped line %q:\n%s", "total 2", got)
	}
	for _, row := range []string{"first", "second"} {
		if !strings.Contains(got, row) {
			t.Errorf("View() does not contain row %q:\n%s", row, got)
		}
	}
}
