// Package action owns the static grammar of Key binding commands and, later,
// the preparation of an Action for a selected Row into a Plan. It imports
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

// parsedBinding is the internal parsed form of a Binding shared by
// ValidateBinding and later preparation, so no second parser is introduced.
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
