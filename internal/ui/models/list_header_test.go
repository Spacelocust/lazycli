package models_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
	tea "github.com/charmbracelet/bubbletea"
)

// TestListShowHeader proves the opt-in header renders the skipped lines above
// the Rows without becoming a Row itself: the first Row keeps index 0, so an
// action on it still targets the first output line after the skip.
func TestListShowHeader(t *testing.T) {
	for _, tc := range []struct {
		name       string
		showHeader bool
		wantHeader bool
	}{
		{name: "opt in shows the skipped line above the Rows", showHeader: true, wantHeader: true},
		{name: "default hides the skipped line", showHeader: false, wantHeader: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd, err := command.New("ls -al")
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			runner := &recordingRunner{lines: []string{"total 2", "a.txt", "b.txt"}}
			profile := config.Profile{Name: "ls -l", RegisteredCommands: []string{"ls -al"}, KeyBindings: []config.KeyBinding{
				{Key: "x", Command: "cat $0"},
			}}
			model := models.NewList(models.Deps{
				Cmd:         cmd,
				Profile:     profile,
				Runner:      runner,
				LinesToSkip: 1,
				ShowHeader:  tc.showHeader,
				Handoff:     &fakeHandoff{},
				Workspace:   workspace.New(t.TempDir()),
			})
			model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
			updated, _ := model.Update(model.Init()())
			model = updated.(*models.List)

			view := model.View()
			if got := strings.Contains(view, "total 2"); got != tc.wantHeader {
				t.Errorf("View() header presence = %v, want %v; view = %q", got, tc.wantHeader, view)
			}
			if tc.wantHeader && strings.Index(view, "total 2") > strings.Index(view, "a.txt") {
				t.Errorf("View() = %q, want the header above the first Row", view)
			}

			// The header is not a Row: the action key on the first Row must
			// target a.txt, never the header line.
			model, runCmd := pressKey(model, keyRunes('x'))
			if runCmd == nil {
				t.Fatal("Update(x) command = nil, want action command")
			}
			runCmd()
			// Cmd.Args excludes the command name, so only the target remains.
			want := [][]string{{"a.txt"}}
			if got := runner.runArgs(); !reflect.DeepEqual(got, want) {
				t.Errorf("action argv = %v, want %v (header must not shift Row indexing)", got, want)
			}
		})
	}
}

// TestListShowHeaderFitsTerminal proves the header height is subtracted from
// the List: at a realistic terminal size the view still fits, header included
// (without the subtraction the header would add its lines on top).
func TestListShowHeaderFitsTerminal(t *testing.T) {
	cmd, err := command.New("ls -al")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runner := &recordingRunner{lines: []string{"total 4", "a.txt", "b.txt", "c.txt", "d.txt"}}
	model := models.NewList(models.Deps{
		Cmd:         cmd,
		Runner:      runner,
		LinesToSkip: 1,
		ShowHeader:  true,
		Handoff:     &fakeHandoff{},
		Workspace:   workspace.New(t.TempDir()),
	})
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	updated, _ := model.Update(model.Init()())
	view := updated.(*models.List).View()
	if !strings.Contains(view, "total 4") {
		t.Fatalf("View() = %q, want the header rendered", view)
	}
	if lines := strings.Count(view, "\n") + 1; lines > 24 {
		t.Errorf("View() renders %d lines in a 24-row terminal, want <= 24; view = %q", lines, view)
	}
}
