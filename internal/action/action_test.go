package action_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/action"
)

func TestValidateBindingAcceptsDirectArgvCommands(t *testing.T) {
	commands := []string{
		"ls",
		"ls -l",
		"ls -1 -a",
		"rm *",
		"echo ?",
		"ls [abc]",
		"echo foo*bar",
		"echo {a,b}",
		"cdx",
		"CD",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err != nil {
				t.Errorf("ValidateBinding(%q) error = %v, want success", command, err)
			}
		})
	}
}

func TestValidateBindingRejectsEmptyCommand(t *testing.T) {
	for _, command := range []string{"", " ", "   ", "\t\n "} {
		t.Run(strconv.Quote(command), func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err == nil {
				t.Errorf("ValidateBinding(%q) error = nil, want empty command error", command)
			}
		})
	}
}

func TestValidateBindingRejectsShellMetacharacters(t *testing.T) {
	commands := []string{
		"rm `x`",
		"`rm`",
		"a | b",
		"| a",
		"a |",
		"fo|o",
		"a & b",
		"a && b",
		"a ; b",
		"a < b",
		"a > b",
		"a >> b",
		"it's",
		`'a'`,
		`say "hi"`,
		`"a`,
		`a \ b`,
		`a\`,
		`\a`,
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err == nil {
				t.Errorf("ValidateBinding(%q) error = nil, want shell metacharacter error", command)
			}
		})
	}
}

func TestValidateBindingMetacharacterErrorNamesCharacter(t *testing.T) {
	err := action.ValidateBinding(action.Binding{Command: "a | b"})
	if err == nil {
		t.Fatal("ValidateBinding() error = nil, want an error")
	}
	if !strings.Contains(err.Error(), "|") {
		t.Errorf("ValidateBinding() error = %q, want it to name the rejected character", err.Error())
	}
}

func TestValidateBindingAcceptsWholeArgumentPlaceholders(t *testing.T) {
	commands := []string{
		"$0",
		"rm $0",
		"rm -rf $0",
		"open $8",
		"echo $10",
		"cp $0 $1",
		"echo $0 $0",
		"cp $0 $1 $2",
		"echo $2147483647",
		"echo before $1 after $0",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err != nil {
				t.Errorf("ValidateBinding(%q) error = %v, want success", command, err)
			}
		})
	}
}

func TestValidateBindingRejectsInvalidPlaceholders(t *testing.T) {
	commands := []string{
		"echo $",
		"echo $$",
		"echo $x",
		"echo $-1",
		"echo ${0}",
		"echo $0.5",
		"echo $ 0",
		"echo $0a",
		"echo a$0",
		"echo $0$1",
		"echo pre$1post",
		"echo $00",
		"echo $01",
		"echo $007",
		"echo $2147483648",
		"echo $99999999999999999999",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err == nil {
				t.Errorf("ValidateBinding(%q) error = nil, want placeholder error", command)
			}
		})
	}
}

func TestValidateBindingPlaceholderErrorReasons(t *testing.T) {
	cases := []struct {
		command string
		want    string
	}{
		{"echo a$0", "whole argument"},
		{"echo $00", "leading zeros"},
		{"echo $2147483648", "2147483647"},
	}
	for _, tc := range cases {
		t.Run(tc.command, func(t *testing.T) {
			err := action.ValidateBinding(action.Binding{Command: tc.command})
			if err == nil {
				t.Fatal("ValidateBinding() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("ValidateBinding() error = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestValidateBindingAcceptsExactMoveAndInteractiveExternal(t *testing.T) {
	cases := []struct {
		name    string
		binding action.Binding
	}{
		{"move zero", action.Binding{Command: "cd $0"}},
		{"move field", action.Binding{Command: "cd $8"}},
		{"move max index", action.Binding{Command: "cd $2147483647"}},
		{"move extra whitespace", action.Binding{Command: "cd  $0"}},
		{"interactive external", action.Binding{Command: "vim $0", Interactive: true}},
		{"interactive external no placeholder", action.Binding{Command: "top", Interactive: true}},
		{"cd-prefixed external", action.Binding{Command: "cdx $0"}},
		{"uppercase CD external", action.Binding{Command: "CD $0"}},
		{"uppercase CD interactive external", action.Binding{Command: "CD $0", Interactive: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := action.ValidateBinding(tc.binding); err != nil {
				t.Errorf("ValidateBinding(%+v) error = %v, want success", tc.binding, err)
			}
		})
	}
}

func TestValidateBindingRejectsOtherCdForms(t *testing.T) {
	commands := []string{
		"cd",
		"cd foo",
		"cd .",
		"cd $0 extra",
		"cd $0 $1",
		"cd foo $0",
		"cd $00",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if err := action.ValidateBinding(action.Binding{Command: command}); err == nil {
				t.Errorf("ValidateBinding(%q) error = nil, want Move form error", command)
			}
		})
	}
}

func TestValidateBindingRejectsInteractiveMove(t *testing.T) {
	err := action.ValidateBinding(action.Binding{Command: "cd $0", Interactive: true})
	if err == nil {
		t.Fatal("ValidateBinding() error = nil, want interactive Move error")
	}
	if !strings.Contains(err.Error(), "interactive") {
		t.Errorf("ValidateBinding() error = %q, want it to mention interactivity", err.Error())
	}
}

func TestValidateBindingCdFormErrorNamesExactMove(t *testing.T) {
	err := action.ValidateBinding(action.Binding{Command: "cd foo"})
	if err == nil {
		t.Fatal("ValidateBinding() error = nil, want an error")
	}
	if !strings.Contains(err.Error(), "cd $N") {
		t.Errorf("ValidateBinding() error = %q, want it to name the exact cd $N Move form", err.Error())
	}
}
