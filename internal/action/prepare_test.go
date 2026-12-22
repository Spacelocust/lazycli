package action_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/action"
)

func TestPrepareBuildsExternalPlanWithCopiedArgv(t *testing.T) {
	plan, err := action.Prepare(action.Binding{Command: "cp $0 $1 /tmp"}, action.Row("first second third"), true)
	if err != nil {
		t.Fatalf("Prepare() error = %v, want success", err)
	}
	if got := plan.Kind(); got != action.External {
		t.Errorf("Kind() = %v, want External", got)
	}
	want := []string{"cp", "first", "second", "/tmp"}
	if got := plan.Argv(); !reflect.DeepEqual(got, want) {
		t.Errorf("Argv() = %q, want %q", got, want)
	}
	if plan.Interactive() {
		t.Error("Interactive() = true, want false")
	}

	argv := plan.Argv()
	argv[0] = "mutated"
	if got := plan.Argv(); !reflect.DeepEqual(got, want) {
		t.Errorf("Argv() after mutating a returned copy = %q, want %q", got, want)
	}
}

func TestPrepareSubstitutesMultiplePlaceholdersAsSingleFields(t *testing.T) {
	plan, err := action.Prepare(action.Binding{Command: "cp -r $0 $2 /tmp"}, action.Row("a b c d"), true)
	if err != nil {
		t.Fatalf("Prepare() error = %v, want success", err)
	}
	want := []string{"cp", "-r", "a", "c", "/tmp"}
	if got := plan.Argv(); !reflect.DeepEqual(got, want) {
		t.Errorf("Argv() = %q, want %q", got, want)
	}
}

func TestPrepareCarriesInteractivityMetadata(t *testing.T) {
	plan, err := action.Prepare(action.Binding{Command: "top", Interactive: true}, action.Row("row"), true)
	if err != nil {
		t.Fatalf("Prepare() error = %v, want success", err)
	}
	if !plan.Interactive() {
		t.Error("Interactive() = false, want true")
	}
	if got := plan.Kind(); got != action.External {
		t.Errorf("Kind() = %v, want External", got)
	}
}

func TestPrepareNoSelectionPrecedesInvalidGrammar(t *testing.T) {
	_, err := action.Prepare(action.Binding{Command: "a | b"}, action.Row("row"), false)
	if err == nil {
		t.Fatal("Prepare() error = nil, want no selection error")
	}
	if !strings.Contains(err.Error(), "no row selected") {
		t.Errorf("Prepare() error = %q, want no selection to take precedence over grammar", err)
	}
}

func TestPrepareRejectsInvalidGrammar(t *testing.T) {
	_, err := action.Prepare(action.Binding{Command: "a | b"}, action.Row("row"), true)
	if err == nil {
		t.Fatal("Prepare() error = nil, want grammar error")
	}
	if !strings.Contains(err.Error(), "|") {
		t.Errorf("Prepare() error = %q, want it to name the metacharacter", err)
	}
}

func TestPrepareGrammarPrecedesMissingField(t *testing.T) {
	_, err := action.Prepare(action.Binding{Command: "cp $5 | x"}, action.Row("a"), true)
	if err == nil {
		t.Fatal("Prepare() error = nil, want grammar error")
	}
	if strings.Contains(err.Error(), "field") {
		t.Errorf("Prepare() error = %q, want grammar to take precedence over missing field", err)
	}
}

func TestPrepareRejectsMoveActions(t *testing.T) {
	// Move Plans and their Workspace execution are delivered by the Move
	// ticket; preparation must fail visibly instead of running cd as an
	// external command.
	_, err := action.Prepare(action.Binding{Command: "cd $0"}, action.Row("row"), true)
	if err == nil {
		t.Fatal("Prepare() error = nil, want Move preparation error")
	}
	if !strings.Contains(err.Error(), "Move") {
		t.Errorf("Prepare() error = %q, want it to name Move", err)
	}
}

func TestPrepareRejectsFinalArgumentPlaceholderWithoutSingleFieldSemantics(t *testing.T) {
	// Trailing placeholder capture is delivered by a later ticket; a final
	// argument Placeholder must not silently capture a single field.
	for _, command := range []string{"open $0", "rm -rf $8", "cp $0 $1"} {
		t.Run(command, func(t *testing.T) {
			plan, err := action.Prepare(action.Binding{Command: command}, action.Row("a b"), true)
			if err == nil {
				t.Fatalf("Prepare() = %v, nil; want visible preparation error, not single-field capture %q", plan.Argv(), command)
			}
			if !strings.Contains(err.Error(), "trailing placeholder") {
				t.Errorf("Prepare() error = %q, want it to name the trailing placeholder", err)
			}
		})
	}
}

func TestPrepareRejectsMissingField(t *testing.T) {
	_, err := action.Prepare(action.Binding{Command: "cp $2 /tmp"}, action.Row("a b"), true)
	if err == nil {
		t.Fatal("Prepare() error = nil, want missing field error")
	}
	if !strings.Contains(err.Error(), "field") {
		t.Errorf("Prepare() error = %q, want it to name the missing field", err)
	}
}

func TestPrepareMissingFieldPrecedesTrailingPlaceholder(t *testing.T) {
	_, err := action.Prepare(action.Binding{Command: "cp $5 $0"}, action.Row("a"), true)
	if err == nil {
		t.Fatal("Prepare() error = nil, want missing field error")
	}
	if !strings.Contains(err.Error(), "field") {
		t.Errorf("Prepare() error = %q, want missing field to take precedence over the trailing placeholder", err)
	}
}

func TestPrepareDistinguishesEmptySelectedRowFromNoSelection(t *testing.T) {
	if _, err := action.Prepare(action.Binding{Command: "cp $0 /tmp"}, action.Row(""), false); err == nil || !strings.Contains(err.Error(), "no row selected") {
		t.Errorf("Prepare() with no selection error = %v, want no row selected", err)
	}
	if _, err := action.Prepare(action.Binding{Command: "cp $0 /tmp"}, action.Row(""), true); err == nil || !strings.Contains(err.Error(), "field") {
		t.Errorf("Prepare() with empty selected Row error = %v, want missing field", err)
	}
	plan, err := action.Prepare(action.Binding{Command: "top"}, action.Row(""), true)
	if err != nil {
		t.Fatalf("Prepare() with empty selected Row and literal command error = %v, want success", err)
	}
	if got := plan.Argv(); !reflect.DeepEqual(got, []string{"top"}) {
		t.Errorf("Argv() = %q, want [top]", got)
	}
}
