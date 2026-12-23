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
	"unicode"
	"unicode/utf8"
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
	// Move is an exact cd $N operation that changes the logical Workspace to
	// its captured target. It cannot be interactive.
	Move
)

// Plan is a prepared Action for a selected Row. It is opaque: Prepare is its
// sole constructor and its accessors return read-only views.
type Plan struct {
	kind        Kind
	argv        []string
	target      string
	interactive bool
}

// Kind returns the operation kind of the Plan.
func (p Plan) Kind() Kind { return p.kind }

// Argv returns a copy of the Plan's direct argument array. It is empty for
// Move Plans, which expose Target instead.
func (p Plan) Argv() []string { return append([]string(nil), p.argv...) }

// Target returns the Move Plan's captured directory target. It is empty for
// external Plans. Relative targets are resolved against the current logical
// Workspace at execution time, not during preparation.
func (p Plan) Target() string { return p.target }

// Interactive reports whether the Plan's Action yields the terminal.
func (p Plan) Interactive() bool { return p.interactive }

// Prepare validates a Key binding against a selected Row and returns the
// resulting Plan. The selected flag distinguishes an empty selected Row from
// no selection. A Placeholder in the final command argument is a Trailing
// placeholder: it captures the original Row substring from the start of field
// N through the end as one argument, preserving repeated, internal, and
// trailing spaces; a final $0 starts at the Row start. Earlier Placeholders
// remain single whitespace-separated fields. A ${N} Placeholder always
// captures exactly field N, including in the final argument position. Error precedence is no
// selection, then invalid grammar or Move form, then missing field or empty
// capture, then ambiguous whitespace. Preparation failures perform no
// operation.
//
// An exact cd $N binding prepares a Move Plan whose Target is the captured
// directory, using the same final-argument Trailing placeholder capture.
// Move Plans are always non-interactive and carry no external argv. Prepare
// performs no directory checks: the Workspace resolves relative targets
// against the current logical directory, requires an existing directory, and
// updates state at execution time.
func Prepare(binding Binding, row Row, selected bool) (Plan, error) {
	if !selected {
		return Plan{}, errors.New("no row selected")
	}
	parsed, err := parseBinding(binding)
	if err != nil {
		return Plan{}, err
	}
	raw := string(row)
	spans := scanFields(raw)
	if parsed.move {
		target, err := trailingCapture(raw, spans, parsed.placeholders[1])
		if err != nil {
			return Plan{}, err
		}
		return Plan{kind: Move, target: target}, nil
	}
	argv := make([]string, len(parsed.argv))
	for i, arg := range parsed.argv {
		index := parsed.placeholders[i]
		if index < 0 {
			argv[i] = arg
			continue
		}
		if i == len(parsed.argv)-1 && !parsed.exact[i] {
			capture, err := trailingCapture(raw, spans, index)
			if err != nil {
				return Plan{}, err
			}
			argv[i] = capture
			continue
		}
		if index >= len(spans) {
			return Plan{}, fmt.Errorf("row has no field %d", index)
		}
		argv[i] = spans[index].text
	}
	return Plan{kind: External, argv: argv, interactive: parsed.interactive}, nil
}

// fieldSpan is one whitespace-separated field of a Row together with its
// byte offset, so a Trailing placeholder can capture the original Row
// substring instead of a normalized field.
type fieldSpan struct {
	text  string
	start int
}

// scanFields splits a raw Row into its whitespace-separated fields, keeping
// each field's byte offset. It follows strings.Fields semantics.
func scanFields(raw string) []fieldSpan {
	var spans []fieldSpan
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRuneInString(raw[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		start := i
		for i < len(raw) {
			r, size = utf8.DecodeRuneInString(raw[i:])
			if unicode.IsSpace(r) {
				break
			}
			i += size
		}
		spans = append(spans, fieldSpan{text: raw[start:i], start: start})
	}
	return spans
}

// trailingCapture returns the original Row substring from the start of field
// index through the end of the Row as one direct-argv argument, preserving
// repeated, internal, and trailing spaces exactly. A final $0 starts at the
// Row start, preserving leading whitespace. For non-zero fields the
// whitespace prefix before the field must be a single whitespace character: a
// multi-space prefix is ambiguous about where the captured substring starts
// and fails closed with a visible error instead of guessing.
func trailingCapture(raw string, spans []fieldSpan, index int) (string, error) {
	if index == 0 {
		if strings.TrimSpace(raw) == "" {
			return "", fmt.Errorf("trailing placeholder $%d capture is empty", index)
		}
		return raw, nil
	}
	if index >= len(spans) {
		return "", fmt.Errorf("row has no field %d", index)
	}
	start := spans[index].start
	if whitespaceRun(raw[:start]) > 1 {
		return "", fmt.Errorf("trailing placeholder $%d has an ambiguous multi-space prefix", index)
	}
	return raw[start:], nil
}

// whitespaceRun counts the trailing whitespace runes of s.
func whitespaceRun(s string) int {
	run := 0
	for i := len(s); i > 0; {
		r, size := utf8.DecodeLastRuneInString(s[:i])
		if !unicode.IsSpace(r) {
			break
		}
		run++
		i -= size
	}
	return run
}

// parsedBinding is the internal parsed form of a Binding shared by
// ValidateBinding and Prepare, so no second parser is introduced.
type parsedBinding struct {
	argv         []string
	placeholders []int  // Placeholder index per argv entry, -1 for literal arguments.
	exact        []bool // `${N}` entries: exact field even in final position.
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
	exact := make([]bool, len(argv))
	for i, arg := range argv {
		index, isExact, ok, err := parsePlaceholder(arg)
		if err != nil {
			return nil, err
		}
		if ok {
			placeholders[i] = index
			exact[i] = isExact
		} else {
			placeholders[i] = -1
		}
	}
	parsed := &parsedBinding{argv: argv, placeholders: placeholders, exact: exact, interactive: binding.Interactive}
	if argv[0] == "cd" {
		if len(argv) != 2 || placeholders[1] < 0 || exact[1] {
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
// parsePlaceholder parses one argv entry. It returns the zero-based field
// index, whether the ${N} exact-field form was used, whether the entry is a
// placeholder at all, and any grammar error. $N and ${N} share the canonical
// decimal index rules; they differ only in Prepare, where a final $N captures
// through the end of the Row while ${N} always captures exactly field N.
func parsePlaceholder(arg string) (index int, exact bool, ok bool, err error) {
	if !strings.ContainsRune(arg, '$') {
		return 0, false, false, nil
	}
	form := "$N"
	var digits string
	switch {
	case strings.HasPrefix(arg, "${"):
		if !strings.HasSuffix(arg, "}") {
			return 0, false, false, fmt.Errorf("invalid placeholder %q: must be ${N} with a closing brace", arg)
		}
		form = "${N}"
		exact = true
		digits = arg[2 : len(arg)-1]
	case strings.HasPrefix(arg, "$"):
		digits = arg[1:]
	default:
		return 0, false, false, fmt.Errorf("invalid placeholder %q: must occupy a whole argument of the form $N or ${N}", arg)
	}
	if digits == "" || strings.ContainsRune(digits, '$') {
		return 0, false, false, fmt.Errorf("invalid placeholder %q: must be %s with a canonical decimal index", arg, form)
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, false, false, fmt.Errorf("invalid placeholder %q: must be %s with a canonical decimal index", arg, form)
		}
	}
	if len(digits) > 1 && digits[0] == '0' {
		return 0, false, false, fmt.Errorf("invalid placeholder %q: leading zeros are not allowed", arg)
	}
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || n > math.MaxInt32 {
		return 0, false, false, fmt.Errorf("invalid placeholder %q: index must be between 0 and %d", arg, math.MaxInt32)
	}
	return int(n), exact, true, nil
}
