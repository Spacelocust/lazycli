package models_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
)

// TestListRunsActionThroughRealRunner proves the public List seam end to end
// with the real OSRunner: a Profile key press prepares the selected Row into a
// Plan, executes it as a real direct-argv child process, and triggers exactly
// one real Registered-command refresh on success.
func TestListRunsActionThroughRealRunner(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "argv.txt")
	binding := fmt.Sprintf("%s -test.run=TestListHelperProcess lazycli-e2e-helper mark %s $0 tail", os.Args[0], outFile)
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: binding},
	}}
	registered, err := command.New(os.Args[0], "-test.run=TestListHelperProcess", "lazycli-e2e-helper", "lines")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	model := models.NewList(models.Deps{Cmd: registered, Profile: profile, Runner: command.OSRunner{}, Handoff: &fakeHandoff{}, Workspace: workspace.New(t.TempDir())})
	model.Update(ui.UpdateMsg[[]list.Item]{Value: []list.Item{components.Row("hello")}})

	updated, runCmd := model.Update(keyRunes('d'))
	if runCmd == nil {
		t.Fatal("Update(d) command = nil, want action command")
	}
	model = updated.(*models.List)
	if msg := runCmd(); msg != (ui.ActionSucceededMsg{}) {
		t.Fatalf("action message = %#v, want ui.ActionSucceededMsg from the real child", msg)
	}

	content, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("ReadFile() error = %v, want the real child to record its argv", err)
	}
	if got, want := string(content), "hello\ntail"; got != want {
		t.Errorf("child argv record = %q, want %q (direct argv with the captured Row field)", got, want)
	}

	updated, refreshCmd := model.Update(ui.ActionSucceededMsg{})
	if refreshCmd == nil {
		t.Fatal("Update(ActionSucceededMsg) command = nil, want exactly one refresh")
	}
	model = updated.(*models.List)
	model.Update(refreshCmd())
	if got := model.View(); !strings.Contains(got, "fresh-row") {
		t.Errorf("View() = %q, want the real Registered-command refresh Rows", got)
	}
}

// TestListHelperProcess is the helper entry point for the real-runner List
// test. The marker keeps direct `go test` runs inert.
func TestListHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "lazycli-e2e-helper" || i+1 >= len(os.Args) {
			continue
		}
		mode := os.Args[i+1]
		payload := os.Args[i+2:]
		switch mode {
		case "mark":
			if len(payload) < 1 {
				os.Exit(2)
			}
			if err := os.WriteFile(payload[0], []byte(strings.Join(payload[1:], "\n")), 0o600); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			os.Exit(0)
		case "lines":
			fmt.Fprintln(os.Stdout, "fresh-row")
			os.Exit(0)
		}
		return
	}
}
