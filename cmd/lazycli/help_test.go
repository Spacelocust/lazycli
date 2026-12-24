package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
)

// helpScreenGolden is the byte-exact help screen contract from the spec
// (ticket 06), with <path> marking the live Location line value. It is an
// independent literal: the production screen lives in help.go and must match
// this byte for byte.
const helpScreenGolden = `Usage:
  lazycli <command> [args...]       run a registered command
  lazycli create keybinding         create a key binding with guided prompts
  lazycli config edit               edit the config in $VISUAL or $EDITOR
  lazycli help                      show this help
  lazycli --help                    same as: lazycli help
  lazycli --version                 print version information
  lazycli -- <command> [args...]    run a command that collides with the forms above

Registered commands:
  Arguments select a profile by exact, whitespace-normalized match against
  its registered_commands. If the first argument is create, config, help,
  or --help, escape it with a leading -- (for example: lazycli -- help).

Config:
  Location: <path>
  Override: set the LAZYCLI_CONFIG environment variable to a file path.
  Edit:    lazycli config edit
  Create:  lazycli create keybinding

Inside the TUI:
  Press ? for the help overlay (key bindings for the current profile).

Full documentation: README.md
`

// goldenScreen substitutes the live Location line value into the golden.
func goldenScreen(location string) string {
	return strings.ReplaceAll(helpScreenGolden, "<path>", location)
}

// forbidConfigLoad points the Config-load double at a spy that fails the
// test when called, pinning that help never loads the Config: it only
// resolves the path for the Location line, which performs no file read.
func forbidConfigLoad(t *testing.T) {
	t.Helper()

	original := loadGlobalConfig
	t.Cleanup(func() { loadGlobalConfig = original })
	loadGlobalConfig = func(func(string) string, func() (string, error)) (config.Config, error) {
		t.Error("loadGlobalConfig called, want no Config access")
		return config.Config{}, errors.New("forbidden")
	}
}

// expectHelpSuccess runs run(args) and asserts it succeeds with exactly the
// golden screen on stdout — substituted with wantLocation — and zero stderr.
func expectHelpSuccess(t *testing.T, args []string, wantLocation string) string {
	t.Helper()

	stdout, stderr, err := captureRun(t, args)
	if err != nil {
		t.Errorf("run(%q) error = %v, want nil", args, err)
	}
	if want := goldenScreen(wantLocation); stdout != want {
		t.Errorf("run(%q) stdout = %q, want %q", args, stdout, want)
	}
	if stderr != "" {
		t.Errorf("run(%q) stderr = %q, want empty", args, stderr)
	}
	return stdout
}

func TestRunHelpPrintsByteExactScreen(t *testing.T) {
	// The config-dir double pins the Location line; the Config-load and TTY
	// spies pin that help neither loads the Config nor checks for a
	// terminal. stdout is a pipe here, so this is also the non-TTY case.
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	forbidConfigLoad(t)
	forbidTerminal(t)

	wantLocation := filepath.Join(dir, "lazycli", "config.yml")
	helpOut := expectHelpSuccess(t, []string{"help"}, wantLocation)
	flagOut := expectHelpSuccess(t, []string{"--help"}, wantLocation)

	// Both spellings print byte-identical output.
	if helpOut != flagOut {
		t.Errorf("help and --help differ:\nhelp:   %q\n--help: %q", helpOut, flagOut)
	}
}

func TestRunHelpLocationEnvOverride(t *testing.T) {
	// A set LAZYCLI_CONFIG wins: the Location line shows the value verbatim
	// — relative values included — suffixed with its origin. The file need
	// not exist; help never reads it.
	absolute := filepath.Join(t.TempDir(), "custom.yml")

	cases := []struct {
		name         string
		value        string
		wantLocation string
	}{
		{"absolute", absolute, absolute + " (from LAZYCLI_CONFIG)"},
		{"relative", "configs/custom.yml", "configs/custom.yml (from LAZYCLI_CONFIG)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubDiscovery(t, t.TempDir(), map[string]string{"LAZYCLI_CONFIG": tc.value})
			forbidConfigLoad(t)

			expectHelpSuccess(t, []string{"help"}, tc.wantLocation)
		})
	}
}

func TestRunHelpLocationEnvOverrideEmptyIsUnset(t *testing.T) {
	// An empty or whitespace-only LAZYCLI_CONFIG is treated as unset: the
	// default Global config path shows with no origin suffix.
	for _, value := range []string{"", " ", "\t\n"} {
		t.Run(fmt.Sprintf("%q", value), func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, map[string]string{"LAZYCLI_CONFIG": value})
			forbidConfigLoad(t)

			expectHelpSuccess(t, []string{"help"}, filepath.Join(dir, "lazycli", "config.yml"))
		})
	}
}

func TestRunHelpLocationUnavailableStillSucceeds(t *testing.T) {
	// When the path cannot be resolved, the Location line reads
	// "unavailable (<reason>)" with the bare cause — ResolvePath's
	// "resolve config path: " wrapper is dropped — and help still succeeds:
	// help never fails.
	originalDir, originalGetenv := userConfigDir, getenv
	t.Cleanup(func() { userConfigDir, getenv = originalDir, originalGetenv })
	userConfigDir = func() (string, error) {
		return "", errors.New("neither $XDG_CONFIG_HOME nor $HOME are defined")
	}
	getenv = func(string) string { return "" }
	forbidConfigLoad(t)

	stdout := expectHelpSuccess(t, []string{"help"},
		"unavailable (neither $XDG_CONFIG_HOME nor $HOME are defined)")
	if strings.Contains(stdout, "resolve config path") {
		t.Errorf("stdout = %q, want the bare reason without the resolve config path wrapper", stdout)
	}
}

func TestRunHelpIdenticalAcrossStartupStates(t *testing.T) {
	// Help never reads the Config, so missing, empty, invalid, and valid
	// configs all print the same screen and succeed, for both spellings.
	states := []struct {
		name     string
		contents string
		write    bool
	}{
		{"missing config", "", false},
		{"empty config", "", true},
		{"invalid config", "profiles:\n  - name: ls\n    bogus: 1\n", true},
		{"valid config", "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n", true},
	}
	for _, state := range states {
		t.Run(state.name, func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, nil)
			forbidConfigLoad(t)
			if state.write {
				writeGlobalConfig(t, dir, state.contents)
			}

			wantLocation := filepath.Join(dir, "lazycli", "config.yml")
			expectHelpSuccess(t, []string{"help"}, wantLocation)
			expectHelpSuccess(t, []string{"--help"}, wantLocation)
		})
	}
}

func TestRunHelpLongPathIsNotWrapped(t *testing.T) {
	// Plain text with no width detection and no wrapping: a long path may
	// exceed 80 columns and stays on one Location line.
	longValue := filepath.Join(t.TempDir(), strings.Repeat("long-directory/", 10), "config.yml")
	if len(longValue) <= 80 {
		t.Fatalf("test path %q is not long enough", longValue)
	}
	stubDiscovery(t, t.TempDir(), map[string]string{"LAZYCLI_CONFIG": longValue})
	forbidConfigLoad(t)

	expectHelpSuccess(t, []string{"help"}, longValue+" (from LAZYCLI_CONFIG)")
}

func TestRunHelpIsPlainTextNoANSIEscapes(t *testing.T) {
	stubDiscovery(t, t.TempDir(), nil)
	forbidConfigLoad(t)

	for _, args := range [][]string{{"help"}, {"--help"}} {
		stdout, _, err := captureRun(t, args)
		if err != nil {
			t.Errorf("run(%q) error = %v, want nil", args, err)
		}
		if strings.Contains(stdout, "\x1b") {
			t.Errorf("run(%q) output contains an ANSI escape: %q", args, stdout)
		}
	}
}

func TestRunHelpSyntaxErrors(t *testing.T) {
	// Help is top-level only, no topics: any argument is a syntax error,
	// firing before any Config discovery or load, with zero stdout.
	forbidDiscovery(t)
	forbidConfigLoad(t)

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"help", "config"}, `"help" accepts no arguments`},
		{[]string{"help", "config", "extra"}, `"help" accepts no arguments`},
		{[]string{"help", "--help"}, `"help" accepts no arguments`},
		{[]string{"--help", "extra"}, `"--help" accepts no arguments`},
		{[]string{"--help", "help"}, `"--help" accepts no arguments`},
	}
	for _, tc := range cases {
		expectRunError(t, tc.args, tc.want)
	}
}
