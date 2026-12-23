package action_test

import (
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/action"
)

// TestPrepareBuildsMovePlanWithCapturedTarget proves exact cd $N preparation
// returns a Move Plan carrying its captured target and non-interactive
// metadata, using the same Trailing placeholder capture as external Plans.
func TestPrepareBuildsMovePlanWithCapturedTarget(t *testing.T) {
	for _, test := range []struct {
		name       string
		command    string
		row        action.Row
		wantTarget string
	}{
		{name: "final zero captures the whole Row", command: "cd $0", row: "my dir", wantTarget: "my dir"},
		{name: "final zero preserves leading spaces", command: "cd $0", row: "  padded row", wantTarget: "  padded row"},
		{name: "final zero preserves repeated and trailing spaces", command: "cd $0", row: "a  b ", wantTarget: "a  b "},
		{name: "final field captures the raw Row substring", command: "cd $1", row: "a b c", wantTarget: "b c"},
		{name: "distant field captures the raw Row substring", command: "cd $8", row: "p u g s m d y t my dir", wantTarget: "my dir"},
		{name: "extra whitespace keeps the exact Move form", command: "cd  $0", row: "sub", wantTarget: "sub"},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, err := action.Prepare(action.Binding{Command: test.command}, test.row, true)
			if err != nil {
				t.Fatalf("Prepare() error = %v, want success", err)
			}
			if got := plan.Kind(); got != action.Move {
				t.Errorf("Kind() = %v, want Move", got)
			}
			if got := plan.Target(); got != test.wantTarget {
				t.Errorf("Target() = %q, want %q", got, test.wantTarget)
			}
			if plan.Interactive() {
				t.Error("Interactive() = true, want false: Move Plans are non-interactive")
			}
			if got := plan.Argv(); len(got) != 0 {
				t.Errorf("Argv() = %q, want empty: Move Plans expose Target, not an external argv", got)
			}
		})
	}
}

func TestPrepareExternalPlanHasNoMoveTarget(t *testing.T) {
	plan, err := action.Prepare(action.Binding{Command: "open $0"}, action.Row("my dir"), true)
	if err != nil {
		t.Fatalf("Prepare() error = %v, want success", err)
	}
	if got := plan.Kind(); got != action.External {
		t.Errorf("Kind() = %v, want External", got)
	}
	if got := plan.Target(); got != "" {
		t.Errorf("Target() = %q, want empty for an external Plan", got)
	}
}

func TestPrepareMoveTargetCaptureErrorsRemainVisible(t *testing.T) {
	for _, test := range []struct {
		name    string
		command string
		row     action.Row
		want    string
	}{
		{name: "missing field", command: "cd $5", row: "a b", want: "field 5"},
		{name: "missing field precedes ambiguous prefix", command: "cd $5", row: "a  b", want: "field 5"},
		{name: "empty capture", command: "cd $0", row: "", want: "empty"},
		{name: "whitespace-only capture", command: "cd $0", row: "   ", want: "empty"},
		{name: "ambiguous multi-space prefix", command: "cd $1", row: "a  b", want: "ambiguous"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := action.Prepare(action.Binding{Command: test.command}, test.row, true)
			if err == nil {
				t.Fatal("Prepare() error = nil, want a visible preparation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("Prepare() error = %q, want it to contain %q", err, test.want)
			}
		})
	}
}

func TestPrepareMoveErrorPrecedence(t *testing.T) {
	for _, test := range []struct {
		name     string
		binding  action.Binding
		row      action.Row
		selected bool
		want     string
		notWant  string
	}{
		{name: "no selection precedes Move capture", binding: action.Binding{Command: "cd $0"}, row: "sub", selected: false, want: "no row selected", notWant: "field"},
		{name: "no selection precedes ambiguous prefix", binding: action.Binding{Command: "cd $1"}, row: "a  b", selected: false, want: "no row selected", notWant: "ambiguous"},
		{name: "invalid Move form precedes capture", binding: action.Binding{Command: "cd foo"}, row: "a  b", selected: true, want: "cd $N", notWant: "ambiguous"},
		{name: "interactive Move is rejected", binding: action.Binding{Command: "cd $0", Interactive: true}, row: "sub", selected: true, want: "interactive", notWant: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := action.Prepare(test.binding, test.row, test.selected)
			if err == nil {
				t.Fatal("Prepare() error = nil, want a visible preparation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("Prepare() error = %q, want it to contain %q", err, test.want)
			}
			if test.notWant != "" && strings.Contains(err.Error(), test.notWant) {
				t.Errorf("Prepare() error = %q, want %q to take precedence over %q", err, test.want, test.notWant)
			}
		})
	}
}
