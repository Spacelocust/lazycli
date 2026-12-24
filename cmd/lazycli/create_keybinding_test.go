package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/ui"
)

// The creation goldens below pin the exact user-facing strings of the ticket:
// the two amended prompt blocks (taken-keys list and synthetic example row),
// the profile list rows, the notices, the cancellation line, and the
// three-line success output. Prompt strings carry a trailing space after the
// colon, matching the prototyped prompt feel; the ticket's fenced blocks
// cannot show a trailing space.

// twoBindingConfig reproduces the amended taken-keys block exactly: profile
// "ls" with a labelled "d" binding (label distinct from the command, so the
// list shows it) and an unlabelled "o" binding (its label falls back to the
// command text at load, so the list shows just the command).
const twoBindingConfig = `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        label: delete
        command: rm -rf $0
        confirm: true
      - key: o
        command: nano $0
`

// multiProfileConfig holds two Profiles so the numbered list and the
// profile [1-N] prompt are exercised; the first row matches the ticket's
// example `1. ls (registered: ls, ls -a)`.
const multiProfileConfig = `profiles:
  - name: ls
    registered_commands: [ls, ls -a]
    key_bindings:
      - key: d
        command: rm -rf $0
  - name: ll
    registered_commands: [ls -l]
`

// noBindingsConfig holds one Profile with no Key bindings, so the taken-keys
// list shows the empty marker and the ticket's default-key example key "d"
// is free to claim.
const noBindingsConfig = `profiles:
  - name: ls
    registered_commands: [ls]
`

// Amended prompt blocks, quoted as independent literals from the ticket.
const takenKeysBlock = `current bindings in profile "ls":
  d      delete       rm -rf $0
  o      nano $0
`

const keyHintBlock = `key: single character or named key
  names: enter, esc, tab, shift+tab, backspace, up, down, left, right,
         home, end, pgup, pgdown, delete, insert, f1-f12 (ctrl+c is reserved)
`

const commandHintBlock = `command: direct argv, no shell, no quotes. Placeholders reference fields of the selected row:
  example row: a1b2c3  nginx  Up 2 hours
  $0=a1b2c3  $1=nginx  $2=Up  $3=2  $4=hours
  $N = field N; final $N = field N through end of row; ${N} = exact field N; cd $N = Move
`

// scriptStep is one scripted prompt input: either a line the user typed or a
// ctrl+c interrupt.
type scriptStep struct {
	line      string
	interrupt bool
	// before runs just before the step is delivered, so a test can change
	// the world mid-flow (for example edit the Config in another window).
	before func()
}

// input scripts one typed line; ctrlC scripts a ctrl+c (SIGINT) at that
// prompt.
func input(line string) scriptStep { return scriptStep{line: line} }
func ctrlC() scriptStep            { return scriptStep{interrupt: true} }

// scriptedSource is a test lineSource delivering scripted steps; when the
// steps run out it reports io.EOF, which is stdin EOF at that prompt.
type scriptedSource struct {
	steps []scriptStep
	pos   int
}

func (s *scriptedSource) next() (string, error) {
	if s.pos >= len(s.steps) {
		return "", io.EOF
	}
	step := s.steps[s.pos]
	s.pos++
	if step.before != nil {
		step.before()
	}
	if step.interrupt {
		return "", errInterrupted
	}
	return step.line, nil
}

func (s *scriptedSource) Close() {}

// stubPromptScript replaces the prompt input double with a scripted source
// for the duration of the test.
func stubPromptScript(t *testing.T, steps ...scriptStep) {
	t.Helper()

	original := promptInput
	t.Cleanup(func() { promptInput = original })
	promptInput = func() lineSource { return &scriptedSource{steps: steps} }
}

// forbidPromptInput points the prompt input double at a spy that fails the
// test when called, pinning that a code path never reaches the prompts.
func forbidPromptInput(t *testing.T) {
	t.Helper()

	original := promptInput
	t.Cleanup(func() { promptInput = original })
	promptInput = func() lineSource {
		t.Error("promptInput called, want no prompts")
		return &scriptedSource{}
	}
}

// captureRun runs run(args) with os.Stdout and os.Stderr redirected to pipes
// and returns everything printed to each stream, along with run's error.
func captureRun(t *testing.T, args []string) (stdout, stderr string, err error) {
	t.Helper()

	originalOut, originalErr := os.Stdout, os.Stderr
	outReader, outWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	errReader, errWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	os.Stdout, os.Stderr = outWriter, errWriter
	defer func() { os.Stdout, os.Stderr = originalOut, originalErr }()

	runErr := run(args)

	if err := outWriter.Close(); err != nil {
		t.Fatalf("closing stdout pipe writer: %v", err)
	}
	if err := errWriter.Close(); err != nil {
		t.Fatalf("closing stderr pipe writer: %v", err)
	}
	var outBuf, errBuf bytes.Buffer
	if _, err := io.Copy(&outBuf, outReader); err != nil {
		t.Fatalf("reading captured stdout: %v", err)
	}
	if _, err := io.Copy(&errBuf, errReader); err != nil {
		t.Fatalf("reading captured stderr: %v", err)
	}
	_ = outReader.Close()
	_ = errReader.Close()
	return outBuf.String(), errBuf.String(), runErr
}

// readFile returns the exact contents of path.
func readFile(t *testing.T, path string) string {
	t.Helper()

	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(contents)
}

// setupCreate points Config discovery at a temp directory holding contents,
// stubs both standard streams as terminals, scripts the prompt input, and
// returns the directory and the Global config path.
func setupCreate(t *testing.T, contents string, steps ...scriptStep) (dir, path string) {
	t.Helper()

	dir = t.TempDir()
	stubDiscovery(t, dir, nil)
	path = writeGlobalConfig(t, dir, contents)
	stubTerminal(t, true, true)
	stubPromptScript(t, steps...)
	return dir, path
}

// assertInOrder asserts that each substring appears in s, in the given order.
func assertInOrder(t *testing.T, s string, subs ...string) {
	t.Helper()

	rest := s
	for _, sub := range subs {
		i := strings.Index(rest, sub)
		if i < 0 {
			t.Errorf("transcript missing %q in order\ntranscript:\n%s", sub, s)
			return
		}
		rest = rest[i+len(sub):]
	}
}

func TestRunCreateNamespaceSyntaxErrors(t *testing.T) {
	// Syntax errors fire before any TTY check, Config discovery, or prompt:
	// the exact two-token form is validated first.
	forbidDiscovery(t)
	forbidTerminal(t)
	forbidEditor(t)
	forbidPromptInput(t)

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"create"}, `expected "create keybinding"`},
		{[]string{"create", "profile"}, `expected "create keybinding"`},
		{[]string{"create", "Keybinding"}, `expected "create keybinding"`},
		{[]string{"create", "keybinding", "extra"}, `"create keybinding" accepts no arguments`},
		{[]string{"create", "keybinding", "extra", "more"}, `"create keybinding" accepts no arguments`},
	}
	for _, tc := range cases {
		expectRunError(t, tc.args, tc.want)
	}
}

func TestRunCreateKeybindingRequiresTerminalBeforeConfigLoad(t *testing.T) {
	// The TTY check precedes Config load: with discovery and prompts
	// forbidden, the terminal error must still be the one returned — it wins
	// over the missing-config error.
	forbidDiscovery(t)
	forbidEditor(t)
	forbidPromptInput(t)
	stubTerminal(t, false, false)

	expectRunError(t, []string{"create", "keybinding"}, "create keybinding requires a terminal")
}

func TestRunCreateKeybindingRequiresBothStandardStreams(t *testing.T) {
	cases := []struct {
		name          string
		stdin, stdout bool
	}{
		{"stdin not a terminal", false, true},
		{"stdout not a terminal", true, false},
		{"neither a terminal", false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, nil)
			forbidEditor(t)
			forbidPromptInput(t)
			stubTerminal(t, tc.stdin, tc.stdout)

			expectRunError(t, []string{"create", "keybinding"}, "create keybinding requires a terminal")

			// The refusal happens before any Config access.
			path := filepath.Join(dir, "lazycli", "config.yml")
			if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("config file created despite the TTY refusal: stat error = %v", err)
			}
		})
	}
}

func TestRunCreateKeybindingMissingConfig(t *testing.T) {
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	stubTerminal(t, true, true)
	forbidEditor(t)
	forbidPromptInput(t)

	want := `no config found at ` + filepath.Join(dir, "lazycli", "config.yml") + `; run "lazycli config edit" to create one`
	expectRunError(t, []string{"create", "keybinding"}, want)
}

func TestRunCreateKeybindingInvalidConfigFailsBeforePrompts(t *testing.T) {
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	path := writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    bogus: 1\n")
	stubTerminal(t, true, true)
	forbidEditor(t)
	forbidPromptInput(t)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err == nil {
		t.Fatal("run() error = nil, want the parse error")
	}
	if want := `parse config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("run() error = %q, want prefix %q", err, want)
	}
	if stdout != "" {
		t.Errorf("run() printed stdout %q, want zero stdout", stdout)
	}
	if stderr != "" {
		t.Errorf("run() printed stderr %q, want no prompts before the parse error", stderr)
	}
}

func TestRunCreateKeybindingZeroProfiles(t *testing.T) {
	// Zero Profiles fails before any prompt; Profile creation stays out of
	// scope. An empty file and an explicit empty list are both a zero Config.
	for _, contents := range []string{"", "profiles: []\n"} {
		t.Run(strings.ReplaceAll(contents, "\n", "\\n"), func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, nil)
			writeGlobalConfig(t, dir, contents)
			stubTerminal(t, true, true)
			forbidEditor(t)
			forbidPromptInput(t)

			stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
			want := `no profiles in config; add one with "lazycli config edit"`
			if err == nil || err.Error() != want {
				t.Errorf("run() error = %v, want %q", err, want)
			}
			if stdout != "" {
				t.Errorf("run() printed stdout %q, want zero stdout", stdout)
			}
			if stderr != "" {
				t.Errorf("run() printed stderr %q, want no prompts before the zero-Profile error", stderr)
			}
		})
	}
}

func TestRunCreateKeybindingHappyPath(t *testing.T) {
	// Single Profile: auto-selected with the notice. The transcript pins the
	// amended taken-keys block, the amended synthetic-example command block,
	// every prompt string, and the summary confirm; stdout pins the exact
	// three-line success; the file pins the appended Key binding.
	_, path := setupCreate(t, twoBindingConfig,
		input("x"),       // key
		input(""),        // label: empty omits it (load-time fallback)
		input("echo $0"), // command
		input("y"),       // confirm: true
		input(""),        // interactive: default No
		input("y"),       // final confirm: yes
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}

	wantStderr := "using profile \"ls\" (only profile)\n" +
		takenKeysBlock +
		keyHintBlock +
		"key: " +
		"label (optional; empty falls back to the command text): " +
		commandHintBlock +
		"command: " +
		"confirm before running? [y/N]: " +
		"interactive (yield the terminal to the command)? [y/N]: " +
		"create this binding in profile \"ls\"?\n" +
		"key: x\n" +
		"command: echo $0\n" +
		"confirm: true\n" +
		"interactive: false\n" +
		"create this binding? [y/N]: "
	if stderr != wantStderr {
		t.Errorf("stderr transcript =\n%q\nwant:\n%q", stderr, wantStderr)
	}

	wantStdout := "created key binding \"x\" in profile \"ls\"\n" +
		"config updated: " + path + "\n" +
		"restart any running lazycli session to load the new binding\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}

	// The mutation appends exactly one Key binding: key and command always,
	// label omitted (empty input), confirm emitted because true, interactive
	// omitted because false. Existing entries and the flow-style list are
	// untouched.
	wantFile := `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        label: delete
        command: rm -rf $0
        confirm: true
      - key: o
        command: nano $0
      - key: x
        command: echo $0
        confirm: true
`
	if got := readFile(t, path); got != wantFile {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, wantFile)
	}
}

func TestRunCreateKeybindingKeyValidationRetries(t *testing.T) {
	// Every key failure prints the exact reason and re-asks: the reserved
	// ctrl+c, a multi-character key, empty input (required prompt), and a
	// duplicate of an existing binding.
	_, path := setupCreate(t, twoBindingConfig,
		input("ctrl+c"),
		input("ab"),
		input(""),
		input("d"), // already bound in profile "ls"
		input("x"),
		input(""),        // label
		input("echo $0"), // command
		input(""),        // confirm: default No
		input(""),        // interactive: default No
		input("y"),       // final confirm
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}

	wantStderr := "using profile \"ls\" (only profile)\n" +
		takenKeysBlock +
		keyHintBlock +
		"key: key \"ctrl+c\" is globally reserved\n" +
		"key: key \"ab\" must be a single printable character or a curated key name\n" +
		"key: key must not be empty\n" +
		"key: key \"d\" is already bound in profile \"ls\"\n" +
		"key: " +
		"label (optional; empty falls back to the command text): " +
		commandHintBlock +
		"command: " +
		"confirm before running? [y/N]: " +
		"interactive (yield the terminal to the command)? [y/N]: " +
		"create this binding in profile \"ls\"?\n" +
		"key: x\n" +
		"command: echo $0\n" +
		"confirm: false\n" +
		"interactive: false\n" +
		"create this binding? [y/N]: "
	if stderr != wantStderr {
		t.Errorf("stderr transcript =\n%q\nwant:\n%q", stderr, wantStderr)
	}
	if stdout == "" {
		t.Error("stdout is empty, want the success summary")
	}
	if got := readFile(t, path); !strings.Contains(got, "      - key: x\n        command: echo $0\n") {
		t.Errorf("mutated config missing the appended binding:\n%s", got)
	}
}

func TestRunCreateKeybindingDefaultKeyNotice(t *testing.T) {
	// A key that collides with a TUI default is accepted with the pinned
	// notice; the empty taken-keys list shows the empty marker.
	_, path := setupCreate(t, noBindingsConfig,
		input("d"),     // free key, but the TUI default next-page key
		input(""),      // label
		input("rm $0"), // command
		input(""),      // confirm: default No
		input(""),      // interactive: default No
		input("y"),     // final confirm
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}

	wantStderr := "using profile \"ls\" (only profile)\n" +
		"current bindings in profile \"ls\":\n" +
		"  (none yet)\n" +
		keyHintBlock +
		"key: note: \"d\" overrides the default next-page key\n" +
		"label (optional; empty falls back to the command text): " +
		commandHintBlock +
		"command: " +
		"confirm before running? [y/N]: " +
		"interactive (yield the terminal to the command)? [y/N]: " +
		"create this binding in profile \"ls\"?\n" +
		"key: d\n" +
		"command: rm $0\n" +
		"confirm: false\n" +
		"interactive: false\n" +
		"create this binding? [y/N]: "
	if stderr != wantStderr {
		t.Errorf("stderr transcript =\n%q\nwant:\n%q", stderr, wantStderr)
	}
	if stdout == "" {
		t.Error("stdout is empty, want the success summary")
	}

	// The profile had no key_bindings list: the mutation creates it at the
	// end of the profile's mapping.
	wantFile := `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        command: rm $0
`
	if got := readFile(t, path); got != wantFile {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, wantFile)
	}
}

func TestRunCreateKeybindingCommandValidationRetries(t *testing.T) {
	// Every command failure prints the action grammar validator's exact
	// error and re-asks: shell metacharacter, invalid placeholder, unsupported
	// cd form, and empty input (required prompt).
	_, _ = setupCreate(t, twoBindingConfig,
		input("x"),         // key
		input(""),          // label
		input("ls | grep"), // shell metacharacter
		input("ls $x"),     // invalid placeholder
		input("cd foo"),    // unsupported cd form
		input(""),          // empty command
		input("echo $0"),   // valid
		input(""),          // confirm: default No
		input(""),          // interactive: default No
		input("y"),         // final confirm
	)

	_, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}

	assertInOrder(t, stderr,
		commandHintBlock+
			"command: command must not contain shell metacharacter \"|\"\n"+
			"command: invalid placeholder \"$x\": must be $N with a canonical decimal index\n"+
			"command: unsupported cd form \"cd foo\": only exact cd $N is recognized as Move\n"+
			"command: command must not be empty\n"+
			"command: confirm before running? [y/N]: ",
		"create this binding? [y/N]: ",
	)
}

func TestRunCreateKeybindingMultiProfileListAndInvalidChoice(t *testing.T) {
	// Several Profiles: the numbered list shows names and Registered
	// commands, the profile [1-N] prompt re-asks on invalid choices, and the
	// chosen Profile receives the binding.
	_, path := setupCreate(t, multiProfileConfig,
		input("9"),   // out of range
		input("abc"), // not a number
		input("2"),   // select the second Profile, "ll"
		input("x"),   // key
		input(""),    // label
		input("echo $0"),
		input(""), // confirm: default No
		input(""), // interactive: default No
		input("y"),
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}

	wantStderr := "1. ls (registered: ls, ls -a)\n" +
		"2. ll (registered: ls -l)\n" +
		"profile [1-2]: enter a number between 1 and 2\n" +
		"profile [1-2]: enter a number between 1 and 2\n" +
		"profile [1-2]: " +
		"current bindings in profile \"ll\":\n" +
		"  (none yet)\n" +
		keyHintBlock +
		"key: " +
		"label (optional; empty falls back to the command text): " +
		commandHintBlock +
		"command: " +
		"confirm before running? [y/N]: " +
		"interactive (yield the terminal to the command)? [y/N]: " +
		"create this binding in profile \"ll\"?\n" +
		"key: x\n" +
		"command: echo $0\n" +
		"confirm: false\n" +
		"interactive: false\n" +
		"create this binding? [y/N]: "
	if stderr != wantStderr {
		t.Errorf("stderr transcript =\n%q\nwant:\n%q", stderr, wantStderr)
	}

	wantStdout := "created key binding \"x\" in profile \"ll\"\n" +
		"config updated: " + path + "\n" +
		"restart any running lazycli session to load the new binding\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}

	// Only the selected Profile gains the binding; the other Profile stays
	// byte-identical.
	wantFile := `profiles:
  - name: ls
    registered_commands: [ls, ls -a]
    key_bindings:
      - key: d
        command: rm -rf $0
  - name: ll
    registered_commands: [ls -l]
    key_bindings:
      - key: x
        command: echo $0
`
	if got := readFile(t, path); got != wantFile {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, wantFile)
	}
}

func TestRunCreateKeybindingCancelAtEachPrompt(t *testing.T) {
	// ctrl+c (SIGINT) or stdin EOF at any prompt cancels: the bare
	// "cancelled" line on stderr, errCancelled, zero stdout, and the Config
	// file byte-identical (the write happens only after the final confirm).
	prefixes := []struct {
		name       string
		steps      []scriptStep
		wantSuffix string
	}{
		{"key", nil, "key: cancelled\n"},
		{"label", []scriptStep{input("x")}, "label (optional; empty falls back to the command text): cancelled\n"},
		{"command", []scriptStep{input("x"), input("")}, "command: cancelled\n"},
		{"confirm", []scriptStep{input("x"), input(""), input("echo $0")}, "confirm before running? [y/N]: cancelled\n"},
		{"interactive", []scriptStep{input("x"), input(""), input("echo $0"), input("")}, "interactive (yield the terminal to the command)? [y/N]: cancelled\n"},
		{"final confirm", []scriptStep{input("x"), input(""), input("echo $0"), input(""), input("")}, "create this binding? [y/N]: cancelled\n"},
	}
	for _, prefix := range prefixes {
		for _, mode := range []string{"ctrl+c", "EOF"} {
			t.Run(prefix.name+"/"+mode, func(t *testing.T) {
				steps := append([]scriptStep(nil), prefix.steps...)
				if mode == "ctrl+c" {
					steps = append(steps, ctrlC())
				}
				// EOF: the script simply ends, so the source reports io.EOF.
				_, path := setupCreate(t, twoBindingConfig, steps...)

				stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
				if !errors.Is(err, errCancelled) {
					t.Errorf("run() error = %v, want errCancelled", err)
				}
				if stdout != "" {
					t.Errorf("run() printed stdout %q, want zero stdout on cancel", stdout)
				}
				if !strings.HasSuffix(stderr, prefix.wantSuffix) {
					t.Errorf("stderr = %q, want suffix %q", stderr, prefix.wantSuffix)
				}
				if got := readFile(t, path); got != twoBindingConfig {
					t.Errorf("config changed on cancel:\n%s\nwant byte-identical:\n%s", got, twoBindingConfig)
				}
			})
		}
	}

	// The profile prompt itself (multi-Profile config) cancels the same way.
	for _, mode := range []string{"ctrl+c", "EOF"} {
		t.Run("profile/"+mode, func(t *testing.T) {
			var steps []scriptStep
			if mode == "ctrl+c" {
				steps = []scriptStep{ctrlC()}
			}
			_, path := setupCreate(t, multiProfileConfig, steps...)

			stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
			if !errors.Is(err, errCancelled) {
				t.Errorf("run() error = %v, want errCancelled", err)
			}
			if stdout != "" {
				t.Errorf("run() printed stdout %q, want zero stdout on cancel", stdout)
			}
			if !strings.HasSuffix(stderr, "profile [1-2]: cancelled\n") {
				t.Errorf("stderr = %q, want the profile prompt followed by cancelled", stderr)
			}
			if got := readFile(t, path); got != multiProfileConfig {
				t.Errorf("config changed on cancel:\n%s", got)
			}
		})
	}
}

func TestRunCreateKeybindingDeclinedFinalConfirm(t *testing.T) {
	// Only y/yes writes: declining (or taking the default No with empty
	// input) cancels with nothing written.
	for _, answer := range []string{"n", "no", "", "maybe"} {
		t.Run(fmt.Sprintf("answer %q", answer), func(t *testing.T) {
			_, path := setupCreate(t, twoBindingConfig,
				input("x"), input(""), input("echo $0"), input(""), input(""),
				input(answer), // final confirm
			)

			stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
			if !errors.Is(err, errCancelled) {
				t.Errorf("run() error = %v, want errCancelled", err)
			}
			if stdout != "" {
				t.Errorf("run() printed stdout %q, want zero stdout on decline", stdout)
			}
			if !strings.HasSuffix(stderr, "create this binding? [y/N]: cancelled\n") {
				t.Errorf("stderr = %q, want the final prompt followed by cancelled", stderr)
			}
			if got := readFile(t, path); got != twoBindingConfig {
				t.Errorf("config changed on decline:\n%s", got)
			}
		})
	}
}

func TestRunCreateKeybindingMoveSkipsInteractivePrompt(t *testing.T) {
	// A Move command (exact cd $N) skips the interactive prompt, forces the
	// field false, and prints the pinned note. The script deliberately has
	// no input for an interactive prompt: if one were asked, it would
	// consume the final confirm's answer and the flow would cancel on EOF.
	_, path := setupCreate(t, twoBindingConfig,
		input("x"),     // key
		input(""),      // label
		input("cd $0"), // Move command
		input("y"),     // confirm: true
		input("y"),     // final confirm (no interactive prompt in between)
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}

	wantStderr := "using profile \"ls\" (only profile)\n" +
		takenKeysBlock +
		keyHintBlock +
		"key: " +
		"label (optional; empty falls back to the command text): " +
		commandHintBlock +
		"command: " +
		"confirm before running? [y/N]: " +
		"note: Move bindings (cd $N) cannot be interactive\n" +
		"create this binding in profile \"ls\"?\n" +
		"key: x\n" +
		"command: cd $0\n" +
		"confirm: true\n" +
		"interactive: false\n" +
		"create this binding? [y/N]: "
	if stderr != wantStderr {
		t.Errorf("stderr transcript =\n%q\nwant:\n%q", stderr, wantStderr)
	}
	if strings.Contains(stderr, "interactive (yield the terminal") {
		t.Errorf("stderr asked the interactive prompt for a Move binding:\n%s", stderr)
	}
	if stdout == "" {
		t.Error("stdout is empty, want the success summary")
	}

	// The emitted binding carries no interactive field (forced false).
	wantFile := `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        label: delete
        command: rm -rf $0
        confirm: true
      - key: o
        command: nano $0
      - key: x
        command: cd $0
        confirm: true
`
	if got := readFile(t, path); got != wantFile {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, wantFile)
	}
}

// spyRunner and spyHandoff fail the test when any execution method is
// called: creation must validate but never execute the new Action command.
type spyRunner struct{ t *testing.T }

func (s spyRunner) CaptureLines(_ context.Context, c command.Cmd) ([]string, error) {
	s.t.Errorf("Runner.CaptureLines called with %q, want no execution during creation", c)
	return nil, nil
}

func (s spyRunner) Run(_ context.Context, c command.Cmd) error {
	s.t.Errorf("Runner.Run called with %q, want no execution during creation", c)
	return nil
}

type spyHandoff struct{ t *testing.T }

func (s spyHandoff) HandOff(c command.Cmd) tea.Cmd {
	s.t.Errorf("Handoff.HandOff called with %q, want no execution during creation", c)
	return nil
}

func TestRunCreateKeybindingNeverExecutes(t *testing.T) {
	// Spies on every execution surface behind the run(args) seam: the editor
	// exec, the TUI command Runner, and the UI handoff. Across the whole
	// flow — prompts, validation, summary confirm, mutation — none may be
	// called: creation constructs no Plan and runs no command.
	forbidEditor(t)

	originalRunner, originalHandoff := tuiRunner, tuiHandoff
	t.Cleanup(func() { tuiRunner, tuiHandoff = originalRunner, originalHandoff })
	tuiRunner = func() command.Runner {
		t.Error("tuiRunner called, want no command execution during creation")
		return spyRunner{t}
	}
	tuiHandoff = func() ui.Handoff {
		t.Error("tuiHandoff called, want no UI handoff during creation")
		return spyHandoff{t}
	}

	_, _ = setupCreate(t, twoBindingConfig,
		input("x"), input(""), input("echo $0"), input("y"), input("y"), input("yes"),
	)

	stdout, _, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}
	if stdout == "" {
		t.Error("stdout is empty, want the success summary")
	}
}

func TestRunCreateKeybindingConcurrentEditAborts(t *testing.T) {
	// Another window edits the Config while the prompts run: the mutation's
	// byte-compare covers the whole prompt window and aborts rather than
	// clobbering the concurrent edit.
	concurrent := "profiles:\n  - name: ls\n    registered_commands: [ls]\n    lines_to_skip: 2\n"
	var path string
	_, path = setupCreate(t, twoBindingConfig,
		input("x"), input(""), input("echo $0"), input(""), input(""),
		scriptStep{line: "y", before: func() {
			if err := os.WriteFile(path, []byte(concurrent), 0o600); err != nil {
				t.Errorf("writing the concurrent edit: %v", err)
			}
		}},
	)

	stdout, _, err := captureRun(t, []string{"create", "keybinding"})
	want := "config changed on disk during creation; no changes written"
	if err == nil || err.Error() != want {
		t.Errorf("run() error = %v, want %q", err, want)
	}
	if stdout != "" {
		t.Errorf("run() printed stdout %q, want zero stdout", stdout)
	}
	if got := readFile(t, path); got != concurrent {
		t.Errorf("config = %q, want the concurrent edit preserved verbatim", got)
	}
	// The aborted mutation leaves no staged temp file behind.
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".config.yml.new.*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Errorf("staged temp files left behind: %v", matches)
	}
}

func TestRunCreateKeybindingEnvOverride(t *testing.T) {
	// LAZYCLI_CONFIG wins for creation too: the flow loads and mutates the
	// override file, and the success line names the override path verbatim.
	target := filepath.Join(t.TempDir(), "custom.yml")
	if err := os.WriteFile(target, []byte(twoBindingConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	stubDiscovery(t, t.TempDir(), map[string]string{"LAZYCLI_CONFIG": target})
	stubTerminal(t, true, true)
	stubPromptScript(t, input("x"), input(""), input("echo $0"), input(""), input(""), input("y"))

	stdout, _, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}
	wantStdout := "created key binding \"x\" in profile \"ls\"\n" +
		"config updated: " + target + "\n" +
		"restart any running lazycli session to load the new binding\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want %q", stdout, wantStdout)
	}
	if got := readFile(t, target); !strings.Contains(got, "      - key: x\n        command: echo $0\n") {
		t.Errorf("override config missing the appended binding:\n%s", got)
	}
}

func TestRunCreateKeybindingLabelAndInteractiveEmission(t *testing.T) {
	// A non-blank label is emitted, interactive: true is emitted, and "yes"
	// (not just "y") confirms the final gate.
	_, path := setupCreate(t, twoBindingConfig,
		input("x"),
		input("say hi"),  // label
		input("echo $0"), // command
		input("y"),       // confirm: true
		input("yes"),     // interactive: yes
		input("yes"),     // final confirm: yes writes
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}
	if stdout == "" {
		t.Error("stdout is empty, want the success summary")
	}
	assertInOrder(t, stderr,
		"create this binding in profile \"ls\"?\n"+
			"key: x\n"+
			"label: say hi\n"+
			"command: echo $0\n"+
			"confirm: true\n"+
			"interactive: true\n"+
			"create this binding? [y/N]: ",
	)

	wantFile := `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        label: delete
        command: rm -rf $0
        confirm: true
      - key: o
        command: nano $0
      - key: x
        label: say hi
        command: echo $0
        confirm: true
        interactive: true
`
	if got := readFile(t, path); got != wantFile {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, wantFile)
	}
}

func TestRunCreateKeybindingSuccessOutputExact(t *testing.T) {
	// The ticket's success example, byte-exact on stdout, with the
	// default-key notice for "u" confined to stderr (stdout stays clean).
	_, path := setupCreate(t, twoBindingConfig,
		input("u"), // free key, but the TUI default previous-page key
		input(""),
		input("echo $0"),
		input(""),
		input(""),
		input("y"),
	)

	stdout, stderr, err := captureRun(t, []string{"create", "keybinding"})
	if err != nil {
		t.Fatalf("run() error = %v, want success", err)
	}
	wantStdout := "created key binding \"u\" in profile \"ls\"\n" +
		"config updated: " + path + "\n" +
		"restart any running lazycli session to load the new binding\n"
	if stdout != wantStdout {
		t.Errorf("stdout = %q, want the exact success bytes %q", stdout, wantStdout)
	}
	if !strings.Contains(stderr, "note: \"u\" overrides the default previous-page key\n") {
		t.Errorf("stderr missing the default-key notice for u:\n%s", stderr)
	}
}
