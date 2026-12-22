// Package action owns the static grammar of Key binding commands and the
// preparation of an Action for a selected Row into a Plan. It imports
// neither config nor Bubble Tea.
package action

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Binding is the static part of a Key binding that grammar validation and
// later preparation share.
type Binding struct {
	Command     string
	Interactive bool
}

// shellMetacharacters are rejected anywhere in a Key binding command. Actions
// use direct argv without a shell, so pipes, redirection, substitution,
// quoting, and escapes must not appear to work. Glob characters remain literal.
const shellMetacharacters = "`|&;<>'\"\\"

// ValidateBinding reports whether a Key binding's static command, Placeholder,
// Move, and interactivity grammar is valid. It constructs no Plan; Prepare
// reuses the same internal parser after its no-selection check.
func ValidateBinding(binding Binding) error {
	_, err := parseBinding(binding)
	return err
}

// Row is one opaque line of command output that an Action targets.
type Row string

// Kind identifies the operation a Plan performs.
type Kind uint8

const (
	// External is a direct-argv command executed against the selected Row.
	External Kind = iota
)

// Plan is a prepared Action for a selected Row. It is opaque: Prepare is its
// sole constructor and its accessors return read-only views.
type Plan struct {
	kind        Kind
	argv        []string
	interactive bool
}

// Kind returns the operation kind of the Plan.
func (p Plan) Kind() Kind { return p.kind }

// Argv returns a copy of the Plan's direct argument array.
func (p Plan) Argv() []string { return append([]string(nil), p.argv...) }

// Interactive reports whether the Plan's Action yields the terminal.
func (p Plan) Interactive() bool { return p.interactive }

// Prepare validates a Key binding against a selected Row and returns the
// resulting external Plan. The selected flag distinguishes an empty selected
// Row from no selection. Error precedence is no selection, then invalid
// grammar or Move form, then missing field. Preparation failures perform no
// operation. Move Plans and final-argument Trailing placeholder capture are
// delivered separately; until then they fail visibly rather than running with
// incorrect single-field semantics.
func Prepare(binding Binding, row Row, selected bool) (Plan, error) {
	if !selected {
		return Plan{}, errors.New("no row selected")
	}
	parsed, err := parseBinding(binding)
	if err != nil {
		return Plan{}, err
	}
	if parsed.move {
		return Plan{}, errors.New("Move actions are not supported yet")
	}
	fields := strings.Fields(string(row))
	argv := make([]string, len(parsed.argv))
	for i, arg := range parsed.argv {
		index := parsed.placeholders[i]
		if index < 0 {
			argv[i] = arg
			continue
		}
		if i == len(parsed.argv)-1 {
			return Plan{}, fmt.Errorf("trailing placeholder $%d is not supported yet", index)
		}
		if index >= len(fields) {
			return Plan{}, fmt.Errorf("row has no field %d", index)
		}
		argv[i] = fields[index]
	}
	return Plan{kind: External, argv: argv, interactive: parsed.interactive}, nil
}

// parsedBinding is the internal parsed form of a Binding shared by
// ValidateBinding and Prepare, so no second parser is introduced.
type parsedBinding struct {
	argv         []string
	placeholders []int // Placeholder index per argv entry, -1 for literal arguments.
	interactive  bool
	move         bool // Move: only the exact cd $N argv form.
}

func parseBinding(binding Binding) (*parsedBinding, error) {
	argv := strings.Fields(binding.Command)
	if len(argv) == 0 {
		return nil, errors.New("command must not be empty")
	}
	for _, r := range binding.Command {
		if strings.ContainsRune(shellMetacharacters, r) {
			return nil, fmt.Errorf("command must not contain shell metacharacter %q", string(r))
		}
	}
	placeholders := make([]int, len(argv))
	for i, arg := range argv {
		index, ok, err := parsePlaceholder(arg)
		if err != nil {
			return nil, err
		}
		if ok {
			placeholders[i] = index
		} else {
			placeholders[i] = -1
		}
	}
	parsed := &parsedBinding{argv: argv, placeholders: placeholders, interactive: binding.Interactive}
	if argv[0] == "cd" {
		if len(argv) != 2 || placeholders[1] < 0 {
			return nil, fmt.Errorf("unsupported cd form %q: only exact cd $N is recognized as Move", binding.Command)
		}
		parsed.move = true
		if binding.Interactive {
			return nil, errors.New("Move cannot be interactive")
		}
	}
	return parsed, nil
}

// parsePlaceholder classifies one argv entry: a literal argument, a
// whole-argument Placeholder $N with a canonical decimal index from 0 through
// math.MaxInt32, or an invalid $ form. Multiple Placeholders per command are
// allowed; leading zeros, overflow, embedded Placeholders, and every other $
// form are rejected.
func parsePlaceholder(arg string) (index int, ok bool, err error) {
	if !strings.ContainsRune(arg, '$') {
		return 0, false, nil
	}
	if !strings.HasPrefix(arg, "$") {
		return 0, false, fmt.Errorf("invalid placeholder %q: must occupy a whole argument of the form $N", arg)
	}
	digits := arg[1:]
	if digits == "" || strings.ContainsRune(digits, '$') {
		return 0, false, fmt.Errorf("invalid placeholder %q: must be $N with a canonical decimal index", arg)
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false, fmt.Errorf("invalid placeholder %q: must be $N with a canonical decimal index", arg)
		}
	}
	if len(digits) > 1 && digits[0] == '0' {
		return 0, false, fmt.Errorf("invalid placeholder %q: leading zeros are not allowed", arg)
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n > math.MaxInt32 {
		return 0, false, fmt.Errorf("invalid placeholder %q: index must be between 0 and %d", arg, math.MaxInt32)
	}
	return int(n), true, nil
}
