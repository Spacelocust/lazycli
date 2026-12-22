package action_test

import (
	"reflect"
	"strconv"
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

func TestPrepareTrailingPlaceholderCapturesRawRowRemainderAsOneArgument(t *testing.T) {
	for _, test := range []struct {
		name    string
		command string
		row     action.Row
		want    []string
	}{
		{name: "final zero captures the whole Row", command: "open $0", row: "my file.txt", want: []string{"open", "my file.txt"}},
		{name: "final zero starts at the Row start preserving leading spaces", command: "open $0", row: "  padded row", want: []string{"open", "  padded row"}},
		{name: "final zero preserves repeated and trailing spaces", command: "open $0", row: "a  b ", want: []string{"open", "a  b "}},
		{name: "final field captures the raw remainder", command: "open $1", row: "a b c", want: []string{"open", "b c"}},
		{name: "remainder preserves repeated internal spaces", command: "open $1", row: "a b  c  d", want: []string{"open", "b  c  d"}},
		{name: "remainder preserves trailing spaces", command: "open $1", row: "a b  ", want: []string{"open", "b  "}},
		{name: "earlier placeholders remain single fields", command: "mv $0 $1", row: "a b c", want: []string{"mv", "a", "b c"}},
		{name: "earlier placeholders stay single fields on multi-space rows", command: "cp $0 $1 /tmp", row: "a  b", want: []string{"cp", "a", "b", "/tmp"}},
		{name: "single fields precede the trailing capture", command: "cp $0 $2", row: "a b c d", want: []string{"cp", "a", "c d"}},
		{name: "literal final argument keeps single field semantics", command: "cp $0 $1 /tmp", row: "a b c", want: []string{"cp", "a", "b", "/tmp"}},
		{name: "escape sequences remain raw without decoding", command: "open $0", row: `a\040b`, want: []string{"open", `a\040b`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, err := action.Prepare(action.Binding{Command: test.command}, test.row, true)
			if err != nil {
				t.Fatalf("Prepare() error = %v, want success", err)
			}
			if got := plan.Argv(); !reflect.DeepEqual(got, test.want) {
				t.Errorf("Argv() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestPrepareTrailingPlaceholderRejectsAmbiguousMultiSpacePrefix(t *testing.T) {
	for _, test := range []struct {
		name    string
		command string
		row     action.Row
	}{
		{name: "double space before the field", command: "open $1", row: "a  b"},
		{name: "aligned columns before the field", command: "rm -rf $8", row: "p  u  g  s  m  d  y  t  name"},
		{name: "mixed whitespace run before the field", command: "open $1", row: "a \t b"},
		{name: "ambiguity after earlier single fields", command: "mv $0 $1", row: "a  b"},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, err := action.Prepare(action.Binding{Command: test.command}, test.row, true)
			if err == nil {
				t.Fatalf("Prepare() = %v, nil; want visible ambiguous prefix error, not a guessed capture %q", plan.Argv(), test.command)
			}
			if !strings.Contains(err.Error(), "ambiguous") {
				t.Errorf("Prepare() error = %q, want it to name the ambiguous prefix", err)
			}
		})
	}
}

func TestPrepareTrailingPlaceholderRejectsMissingField(t *testing.T) {
	for _, test := range []struct {
		name    string
		command string
		row     action.Row
		want    string
	}{
		{name: "final field beyond the Row", command: "open $5", row: "a b", want: "field 5"},
		{name: "aligned column index beyond the Row", command: "rm -rf $8", row: "a b", want: "field 8"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := action.Prepare(action.Binding{Command: test.command}, test.row, true)
			if err == nil {
				t.Fatal("Prepare() error = nil, want missing field error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("Prepare() error = %q, want it to name the missing %q", err, test.want)
			}
			if strings.Contains(err.Error(), "ambiguous") {
				t.Errorf("Prepare() error = %q, want missing field, not an ambiguous prefix", err)
			}
		})
	}
}

func TestPrepareTrailingPlaceholderRejectsEmptyCapture(t *testing.T) {
	for _, row := range []action.Row{"", "   ", " \t "} {
		t.Run(strconv.Quote(string(row)), func(t *testing.T) {
			_, err := action.Prepare(action.Binding{Command: "open $0"}, row, true)
			if err == nil {
				t.Fatal("Prepare() error = nil, want empty capture error")
			}
			if !strings.Contains(err.Error(), "empty") {
				t.Errorf("Prepare() error = %q, want it to name the empty capture", err)
			}
			if strings.Contains(err.Error(), "no row selected") {
				t.Errorf("Prepare() error = %q, want an empty selected Row distinct from no selection", err)
			}
		})
	}
}

func TestPrepareErrorPrecedenceWithTrailingPlaceholders(t *testing.T) {
	for _, test := range []struct {
		name     string
		binding  action.Binding
		row      action.Row
		selected bool
		want     string
		notWant  string
	}{
		{name: "no selection precedes ambiguous prefix", binding: action.Binding{Command: "open $1"}, row: "a  b", selected: false, want: "no row selected", notWant: "ambiguous"},
		{name: "no selection precedes empty capture", binding: action.Binding{Command: "open $0"}, row: "", selected: false, want: "no row selected", notWant: "empty"},
		{name: "grammar precedes ambiguous prefix", binding: action.Binding{Command: "open $1 | x"}, row: "a  b", selected: true, want: "|", notWant: "ambiguous"},
		{name: "Move precedes ambiguous prefix", binding: action.Binding{Command: "cd $1"}, row: "a  b", selected: true, want: "Move", notWant: "ambiguous"},
		{name: "missing field precedes ambiguous prefix", binding: action.Binding{Command: "cp $5 $1"}, row: "a  b", selected: true, want: "field", notWant: "ambiguous"},
		{name: "missing trailing field is not ambiguous", binding: action.Binding{Command: "open $5"}, row: "a  b", selected: true, want: "field", notWant: "ambiguous"},
		{name: "missing field precedes empty capture", binding: action.Binding{Command: "cp $5 $0"}, row: "", selected: true, want: "field", notWant: "empty"},
		{name: "empty capture is not no selection", binding: action.Binding{Command: "open $0"}, row: "", selected: true, want: "empty", notWant: "no row selected"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := action.Prepare(test.binding, test.row, test.selected)
			if err == nil {
				t.Fatal("Prepare() error = nil, want a visible preparation error")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Errorf("Prepare() error = %q, want it to contain %q", err, test.want)
			}
			if strings.Contains(err.Error(), test.notWant) {
				t.Errorf("Prepare() error = %q, want %q to take precedence over %q", err, test.want, test.notWant)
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
