package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Spacelocust/lazycli/internal/action"
	"github.com/Spacelocust/lazycli/internal/config"
)

// errCancelled reports that the guided creation flow was cancelled: ctrl+c,
// stdin EOF at any prompt, or a declined final confirm. The flow prints the
// bare "cancelled" line itself — the ticket pins it without the "lazycli: "
// prefix that every other fatal error gets — so main exits 1 without
// printing it again.
var errCancelled = errors.New("cancelled")

// errInterrupted is reported by the production line source when ctrl+c
// (SIGINT) arrives while a prompt is waiting for input. Like stdin EOF, it
// cancels the flow.
var errInterrupted = errors.New("interrupted")

// lineSource is the prompt input stream double behind the run(args) seam: it
// yields one input line per next call. Production reads buffered lines from
// stdin and reports ctrl+c (SIGINT) and stdin EOF as errors; tests
// substitute scripted lines, EOF, and interrupts. Any next error cancels the
// flow, so the flow never distinguishes them.
type lineSource interface {
	next() (string, error)
	// Close releases the source's resources; production unregisters its
	// SIGINT watch. The flow defers it.
	Close()
}

// promptInput returns the line source for the guided-creation prompts.
// Tests replace it to script the whole prompt conversation.
var promptInput = func() lineSource { return newStdinLineSource() }

// stdinLineSource is the production lineSource: buffered line reads from
// stdin with ctrl+c (SIGINT) caught while a read is blocked, so cancelling
// never requires the user to press enter first.
type stdinLineSource struct {
	reader    *bufio.Reader
	interrupt chan os.Signal
}

func newStdinLineSource() *stdinLineSource {
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	return &stdinLineSource{reader: bufio.NewReader(os.Stdin), interrupt: interrupt}
}

func (s *stdinLineSource) Close() { signal.Stop(s.interrupt) }

// next reads one line. A final line without a trailing newline is still
// delivered; EOF with no data, a read failure, and ctrl+c are reported as
// errors. The read runs in a goroutine so the select can catch ctrl+c while
// it is blocked; when ctrl+c wins, the flow unwinds and the process exits,
// which releases the blocked read.
func (s *stdinLineSource) next() (string, error) {
	type readResult struct {
		line string
		err  error
	}
	read := make(chan readResult, 1)
	go func() {
		line, err := s.reader.ReadString('\n')
		read <- readResult{line, err}
	}()
	select {
	case <-s.interrupt:
		return "", errInterrupted
	case result := <-read:
		if result.err != nil {
			if errors.Is(result.err, io.EOF) && len(result.line) > 0 {
				return strings.TrimRight(result.line, "\r\n"), nil
			}
			return "", result.err
		}
		return strings.TrimRight(result.line, "\r\n"), nil
	}
}

// runCreate dispatches the create management namespace. The only exact form
// is the two-token "create keybinding"; a missing or unknown second token
// and any extra arguments are syntax errors before TTY or Config access.
func runCreate(args []string) error {
	if len(args) == 0 || args[0] != "keybinding" {
		return errors.New(`expected "create keybinding"`)
	}
	if len(args) > 1 {
		return errors.New(`"create keybinding" accepts no arguments`)
	}
	return runCreateKeybinding()
}

// runCreateKeybinding walks the user through line-based prompts and appends
// one Key binding to an existing Profile. Order of operations: TTY check →
// load + strict-validate Config → zero-Profile check → prompts → summary
// confirm → mutation → success output. Creation validates but never
// executes the new Action command.
func runCreateKeybinding() error {
	// stdin and stdout must both be terminals, checked BEFORE Config load:
	// the refusal wins over the missing-config error.
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return errors.New("create keybinding requires a terminal")
	}

	// The retained File handle keeps the exact pre-prompt bytes and the
	// resolved target path, so the mutation's byte-compare covers the whole
	// prompt window and aborts rather than clobbering a concurrent edit.
	file, err := config.LoadGlobalFile(getenv, userConfigDir)
	if err != nil {
		return err
	}
	if len(file.Config.Profiles) == 0 {
		// Profile creation stays out of scope: point at config edit before
		// any prompt.
		return errors.New(`no profiles in config; add one with "lazycli config edit"`)
	}

	lines := promptInput()
	defer lines.Close()
	// Every prompt, hint, notice, and validation message goes to stderr;
	// only the success summary below goes to stdout.
	p := &prompter{lines: lines, out: os.Stderr}

	binding, profileIndex, err := promptKeyBinding(p, file.Config)
	if errors.Is(err, errCancelled) {
		_, _ = fmt.Fprintln(p.out, "cancelled")
		return errCancelled
	}
	if err != nil {
		return err
	}

	profileName := file.Config.Profiles[profileIndex].Name
	if err := file.AppendKeyBinding(profileIndex, binding); err != nil {
		return err
	}

	fmt.Printf("created key binding %q in profile %q\n", binding.Key, profileName)
	fmt.Printf("config updated: %s\n", file.Path())
	fmt.Println("restart any running lazycli session to load the new binding")
	return nil
}

// prompter writes line-based prompts to stderr and reads one input line per
// prompt from the line source. Prompts carry no trailing newline, so the
// user's answer appears on the prompt line itself.
type prompter struct {
	lines lineSource
	out   io.Writer
}

// ask prints prompt and reads one line. Any source error — stdin EOF or
// ctrl+c — cancels the flow with errCancelled.
func (p *prompter) ask(prompt string) (string, error) {
	_, _ = fmt.Fprint(p.out, prompt)
	line, err := p.lines.next()
	if err != nil {
		return "", errCancelled
	}
	return line, nil
}

// promptKeyBinding walks the guided prompts — Profile, key, label, command,
// confirm, interactive, summary confirm — and returns the new Key binding
// and the index of its target Profile (its position in Config.Profiles).
// Creation validates but never executes: the only grammar checks are the
// Config key validator and the action grammar validator, both pure parses
// that construct no Plan.
func promptKeyBinding(p *prompter, cfg config.Config) (config.KeyBinding, int, error) {
	profileIndex, err := pickProfile(p, cfg)
	if err != nil {
		return config.KeyBinding{}, 0, err
	}
	profile := cfg.Profiles[profileIndex]

	key, err := askKey(p, profile)
	if err != nil {
		return config.KeyBinding{}, 0, err
	}

	label, err := p.ask("label (optional; empty falls back to the command text): ")
	if err != nil {
		return config.KeyBinding{}, 0, err
	}

	command, move, err := askCommand(p)
	if err != nil {
		return config.KeyBinding{}, 0, err
	}

	confirmAnswer, err := p.ask("confirm before running? [y/N]: ")
	if err != nil {
		return config.KeyBinding{}, 0, err
	}

	interactive := false
	if move {
		// Move bindings cannot be interactive: the prompt is skipped and the
		// field is forced false.
		_, _ = fmt.Fprintln(p.out, "note: Move bindings (cd $N) cannot be interactive")
	} else {
		interactiveAnswer, err := p.ask("interactive (yield the terminal to the command)? [y/N]: ")
		if err != nil {
			return config.KeyBinding{}, 0, err
		}
		interactive = yesNo(interactiveAnswer)
	}

	binding := config.KeyBinding{
		Key:         key,
		Command:     command,
		Confirm:     yesNo(confirmAnswer),
		Interactive: interactive,
	}
	// Empty input omits the label; the load-time fallback to the command
	// text then applies. config.LabelOrCommand is the single source of that
	// rule.
	if _, present := config.LabelOrCommand(&label, command); present {
		binding.Label = &label
	}

	// Summary confirm: the YAML snippet of the new binding plus the target
	// Profile, defaulting to No. Only y/yes writes.
	_, _ = fmt.Fprintf(p.out, "create this binding in profile %q?\n", profile.Name)
	snippet, err := summaryYAML(binding)
	if err != nil {
		return config.KeyBinding{}, 0, err
	}
	_, _ = fmt.Fprint(p.out, snippet)
	answer, err := p.ask("create this binding? [y/N]: ")
	if err != nil {
		return config.KeyBinding{}, 0, err
	}
	if !yesNo(answer) {
		return config.KeyBinding{}, 0, errCancelled
	}
	return binding, profileIndex, nil
}

// pickProfile selects the target Profile. One Profile is auto-selected with
// a notice; several are listed as a numbered list with a profile [1-N]
// prompt that re-asks on an invalid choice. Zero Profiles is rejected by the
// caller before any prompt.
func pickProfile(p *prompter, cfg config.Config) (int, error) {
	if len(cfg.Profiles) == 1 {
		_, _ = fmt.Fprintf(p.out, "using profile %q (only profile)\n", cfg.Profiles[0].Name)
		return 0, nil
	}
	for i, profile := range cfg.Profiles {
		_, _ = fmt.Fprintf(p.out, "%d. %s (registered: %s)\n",
			i+1, profile.Name, strings.Join(profile.RegisteredCommands, ", "))
	}
	for {
		line, err := p.ask(fmt.Sprintf("profile [1-%d]: ", len(cfg.Profiles)))
		if err != nil {
			return 0, err
		}
		n, err := strconv.Atoi(strings.TrimSpace(line))
		if err == nil && n >= 1 && n <= len(cfg.Profiles) {
			return n - 1, nil
		}
		_, _ = fmt.Fprintf(p.out, "enter a number between 1 and %d\n", len(cfg.Profiles))
	}
}

// askKey prints the selected Profile's existing bindings (so taken keys are
// visible), the curated-names hint, and then prompts until a valid,
// unbound key is entered. A key that collides with a TUI default key is
// accepted with a notice: Profile keys override the defaults.
func askKey(p *prompter, profile config.Profile) (string, error) {
	printCurrentBindings(p.out, profile)
	_, _ = fmt.Fprintln(p.out, "key: single character or named key")
	_, _ = fmt.Fprintln(p.out, "  names: enter, esc, tab, shift+tab, backspace, up, down, left, right,")
	_, _ = fmt.Fprintln(p.out, "         home, end, pgup, pgdown, delete, insert, f1-f12 (ctrl+c is reserved)")

	taken := make(map[string]bool, len(profile.KeyBindings))
	for _, binding := range profile.KeyBindings {
		taken[binding.Key] = true
	}
	for {
		key, err := p.ask("key: ")
		if err != nil {
			return "", err
		}
		if err := config.ValidateKey(key); err != nil {
			// The validator's exact error, then re-ask.
			_, _ = fmt.Fprintln(p.out, err)
			continue
		}
		if taken[key] {
			_, _ = fmt.Fprintf(p.out, "key %q is already bound in profile %q\n", key, profile.Name)
			continue
		}
		if description, ok := defaultKeyDescriptions[key]; ok {
			_, _ = fmt.Fprintf(p.out, "note: %q overrides the default %s key\n", key, description)
		}
		return key, nil
	}
}

// printCurrentBindings lists the Profile's existing Key bindings. The label
// is shown when present and distinct from the command; otherwise just the
// command is shown, matching the load-time label fallback.
func printCurrentBindings(out io.Writer, profile config.Profile) {
	_, _ = fmt.Fprintf(out, "current bindings in profile %q:\n", profile.Name)
	if len(profile.KeyBindings) == 0 {
		_, _ = fmt.Fprintln(out, "  (none yet)")
		return
	}
	for _, binding := range profile.KeyBindings {
		// Show the label when present and distinct from the command;
		// otherwise show just the command, matching the load-time label
		// fallback. config.LabelOrCommand is the single source of the rule.
		label, present := config.LabelOrCommand(binding.Label, binding.Command)
		if present && label != binding.Command {
			_, _ = fmt.Fprintf(out, "  %-6s %-12s %s\n", binding.Key, label, binding.Command)
		} else {
			_, _ = fmt.Fprintf(out, "  %-6s %s\n", binding.Key, binding.Command)
		}
	}
}

// defaultKeyDescriptions maps the TUI default keys to their README
// descriptions for the override notice. The wording follows the README's
// "Using the TUI" key table, with the page forms hyphenated as in the pinned
// notice `note: "d" overrides the default next-page key`. Filtering keys are
// absent because filtering is disabled.
var defaultKeyDescriptions = map[string]string{
	"r": "refresh", "?": "help", "q": "quit", "esc": "quit",
	"k": "up", "up": "up", "j": "down", "down": "down",
	"h": "previous-page", "b": "previous-page", "u": "previous-page",
	"pgup": "previous-page", "left": "previous-page",
	"l": "next-page", "f": "next-page", "d": "next-page",
	"pgdown": "next-page", "right": "next-page",
	"g": "first row", "home": "first row", "G": "last row", "end": "last row",
}

// askCommand prints the synthetic example row with field indices (no command
// is executed during creation), the rules line, and then prompts until the
// action grammar validator accepts the command. It also reports whether the
// command is a Move.
func askCommand(p *prompter) (string, bool, error) {
	_, _ = fmt.Fprintln(p.out, "command: direct argv, no shell, no quotes. Placeholders reference fields of the selected row:")
	_, _ = fmt.Fprintln(p.out, "  example row: a1b2c3  nginx  Up 2 hours")
	_, _ = fmt.Fprintln(p.out, "  $0=a1b2c3  $1=nginx  $2=Up  $3=2  $4=hours")
	_, _ = fmt.Fprintln(p.out, "  $N = field N; final $N = field N through end of row; ${N} = exact field N; cd $N = Move")
	for {
		line, err := p.ask("command: ")
		if err != nil {
			return "", false, err
		}
		if err := action.ValidateBinding(action.Binding{Command: line}); err != nil {
			// The validator's exact error, then re-ask.
			_, _ = fmt.Fprintln(p.out, err)
			continue
		}
		// A command that validates non-interactive but fails interactive
		// validation is exactly the cd $N Move form: the grammar's only
		// interactive-specific rule is "move cannot be interactive". Reusing
		// the validator this way keeps the action package unchanged — no
		// second parser and no new exported API.
		move := action.ValidateBinding(action.Binding{Command: line, Interactive: true}) != nil
		return line, move, nil
	}
}

// yesNo interprets a yes/no prompt answer: only y and yes (any case) mean
// yes; empty input and everything else take the default No.
func yesNo(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// summaryYAML renders the YAML snippet of the new Key binding for the
// summary confirm: key and command always, the label only when non-blank,
// and the confirm and interactive flags shown explicitly so the defaults are
// visible at the final gate.
func summaryYAML(binding config.KeyBinding) (string, error) {
	str := func(value string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	}
	boolean := func(value bool) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(value)}
	}
	content := []*yaml.Node{str("key"), str(binding.Key)}
	if label, present := config.LabelOrCommand(binding.Label, binding.Command); present {
		content = append(content, str("label"), str(label))
	}
	content = append(content, str("command"), str(binding.Command))
	content = append(content, str("confirm"), boolean(binding.Confirm))
	content = append(content, str("interactive"), boolean(binding.Interactive))
	out, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Content: content})
	if err != nil {
		return "", fmt.Errorf("render binding summary: %w", err)
	}
	return string(out), nil
}
