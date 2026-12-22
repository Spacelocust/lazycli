package models_test

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/Spacelocust/lazycli/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

// TestListIdleShortHelpShowsProfileAndCoreEntries proves the idle short help
// line lists the Profile Key bindings plus the core refresh/help/quit entries
// in merged order, with blank labels falling back to the command, and omits
// the Bubbles default navigation entries.
func TestListIdleShortHelpShowsProfileAndCoreEntries(t *testing.T) {
	runner := &recordingRunner{}
	deleteLabel, moveLabel := "delete", "move"
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Label: &deleteLabel, Command: "rm -rf $0", Confirm: true},
		{Key: "o", Command: "open $0"},
		{Key: "u", Label: &moveLabel, Command: "cd $0"},
	}}
	model := newActionList(t, runner, profile, "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	view := model.View()
	last := -1
	for _, want := range []string{"r refresh", "? help", "q/esc quit", "d delete", "u move", "o open $0"} {
		idx := strings.Index(view, want)
		if idx < 0 {
			t.Errorf("View() missing short help entry %q:\n%s", want, view)
			continue
		}
		if idx < last {
			t.Errorf("short help entry %q appears out of merged order:\n%s", want, view)
		}
		last = idx
	}
	for _, unwanted := range []string{"↑/k", "↓/j", "next page", "go to start"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("View() contains Bubbles default help %q, want Profile plus core entries only:\n%s", unwanted, view)
		}
	}
}

// TestListIdleShortHelpTruncatesWithEllipsis proves the short help stays on
// one line and truncates with an ellipsis when it would exceed the terminal
// width, without growing the view past the terminal height.
func TestListIdleShortHelpTruncatesWithEllipsis(t *testing.T) {
	runner := &recordingRunner{}
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "rm -rf $0"},
		{Key: "o", Command: "open $0"},
		{Key: "u", Command: "cd $0"},
	}}
	model := newActionList(t, runner, profile, "file1")
	model.Update(tea.WindowSizeMsg{Width: 30, Height: 10})

	view := model.View()
	if !strings.Contains(view, "…") {
		t.Errorf("View() = %q, want the short help to truncate with an ellipsis", view)
	}
	if got := lipgloss.Height(view); got != 10 {
		t.Errorf("View() height = %d, want terminal height 10", got)
	}
	helpLines := 0
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "refresh") {
			helpLines++
		}
	}
	if helpLines != 1 {
		t.Errorf("short help spans %d lines, want exactly one line:\n%s", helpLines, view)
	}
}

// TestListShortHelpReflectsProfilePrecedence proves the short help shows the
// Profile entries in the conflicted defaults' slots with updated key text,
// and that a Profile-claimed key still dispatches the Profile action.
func TestListShortHelpReflectsProfilePrecedence(t *testing.T) {
	runner := &recordingRunner{}
	runLabel, quitLabel, helpLabel := "run", "quit app", "profile help"
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "r", Label: &runLabel, Command: "top"},
		{Key: "q", Label: &quitLabel, Command: "echo q"},
		{Key: "?", Label: &helpLabel, Command: "echo help"},
	}}
	model := newActionList(t, runner, profile, "file1")
	model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	view := model.View()
	for _, want := range []string{"r run", "? profile help", "q quit app", "esc quit"} {
		if !strings.Contains(view, want) {
			t.Errorf("View() missing %q after Profile conflicts:\n%s", want, view)
		}
	}
	for _, unwanted := range []string{"r refresh", "? help", "q/esc quit"} {
		if strings.Contains(view, unwanted) {
			t.Errorf("View() still shows the conflicted default label %q:\n%s", unwanted, view)
		}
	}

	// The Profile ? binding dispatches its action ahead of the help default.
	if _, cmd := pressKey(model, keyRunes('?')); cmd == nil {
		t.Error("Update(?) = nil command, want the Profile action to run ahead of the help default")
	}
}
