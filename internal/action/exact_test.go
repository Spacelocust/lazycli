package action_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/action"
)

// TestValidateBindingAcceptsExactFieldPlaceholders proves ${N} is valid grammar
// in any argument position, while $N keeps its existing meaning.
func TestValidateBindingAcceptsExactFieldPlaceholders(t *testing.T) {
	commands := []string{
		"echo ${0}",
		"podman rm ${0}",
		"echo ${8}",
		"cp ${0} $1",
		"echo ${0} ${1}",
		"echo ${2147483647}",
		"echo before ${1} after",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err != nil {
				t.Errorf("ValidateBinding(%q) error = %v, want success", command, err)
			}
		})
	}
}

func TestValidateBindingRejectsMalformedExactFieldPlaceholders(t *testing.T) {
	commands := []string{
		"echo ${}",
		"echo ${01}",
		"echo ${x}",
		"echo ${-1}",
		"echo ${0",
		"echo ${0}}",
		"echo ${{0}}",
		"echo a${0}",
		"echo ${0}$1",
		"echo ${0}x",
		"echo ${2147483648}",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err == nil {
				t.Errorf("ValidateBinding(%q) error = nil, want placeholder error", command)
			}
		})
	}
}

// TestValidateBindingRejectsBracedMove pins that Move stays the exact cd $N
// form: cd ${N} is not a Move.
func TestValidateBindingRejectsBracedMove(t *testing.T) {
	err := action.ValidateBinding(action.Binding{Command: "cd ${0}"})
	if err == nil {
		t.Fatal("ValidateBinding(cd ${0}) error = nil, want Move form error")
	}
	if !strings.Contains(err.Error(), "only exact cd $N") {
		t.Errorf("ValidateBinding(cd ${0}) error = %q, want it to name the exact cd $N form", err.Error())
	}
}

// TestPrepareExactFieldPlaceholderFinal contrasts ${N} in final position
// (exactly field N) with $N in final position (field N through end of row).
func TestPrepareExactFieldPlaceholderFinal(t *testing.T) {
	row := action.Row("a1b2c3  nginx  Up 2 hours  myweb")

	exact, err := action.Prepare(action.Binding{Command: "podman rm ${0}"}, row, true)
	if err != nil {
		t.Fatalf("Prepare(${0}) error = %v, want success", err)
	}
	if want := []string{"podman", "rm", "a1b2c3"}; !reflect.DeepEqual(exact.Argv(), want) {
		t.Errorf("Prepare(${0}).Argv() = %q, want %q", exact.Argv(), want)
	}

	trailing, err := action.Prepare(action.Binding{Command: "podman rm $0"}, row, true)
	if err != nil {
		t.Fatalf("Prepare($0) error = %v, want success", err)
	}
	if want := []string{"podman", "rm", string(row)}; !reflect.DeepEqual(trailing.Argv(), want) {
		t.Errorf("Prepare($0).Argv() = %q, want the whole row %q", trailing.Argv(), want)
	}

	middle, err := action.Prepare(action.Binding{Command: "podman rm ${1}"}, row, true)
	if err != nil {
		t.Fatalf("Prepare(${1}) error = %v, want success", err)
	}
	if want := []string{"podman", "rm", "nginx"}; !reflect.DeepEqual(middle.Argv(), want) {
		t.Errorf("Prepare(${1}).Argv() = %q, want %q", middle.Argv(), want)
	}
}

func TestPrepareExactFieldPlaceholderNonFinalAndEdges(t *testing.T) {
	// ${N} non-final behaves like $N non-final: exactly field N.
	plan, err := action.Prepare(action.Binding{Command: "echo ${1} end"}, action.Row("a1b2c3 nginx myweb"), true)
	if err != nil {
		t.Fatalf("Prepare() error = %v, want success", err)
	}
	if want := []string{"echo", "nginx", "end"}; !reflect.DeepEqual(plan.Argv(), want) {
		t.Errorf("Argv() = %q, want %q", plan.Argv(), want)
	}

	// Exact fields do not preserve leading whitespace, unlike trailing $0.
	padded, err := action.Prepare(action.Binding{Command: "echo ${0}"}, action.Row("  padded  row"), true)
	if err != nil {
		t.Fatalf("Prepare() error = %v, want success", err)
	}
	if want := []string{"echo", "padded"}; !reflect.DeepEqual(padded.Argv(), want) {
		t.Errorf("Argv() = %q, want %q", padded.Argv(), want)
	}

	// Missing fields stay preparation errors.
	if _, err := action.Prepare(action.Binding{Command: "echo ${9}"}, action.Row("a b"), true); err == nil {
		t.Error("Prepare(${9}) error = nil, want missing-field error")
	} else if !strings.Contains(err.Error(), "row has no field 9") {
		t.Errorf("Prepare(${9}) error = %q, want it to name the missing field", err.Error())
	}
}
