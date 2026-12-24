package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRunConfigNamespaceSyntaxErrors(t *testing.T) {
	// Syntax errors fire before any TTY check, Config discovery, or editor
	// launch: the exact two-token form is validated first.
	forbidDiscovery(t)
	forbidTerminal(t)
	forbidEditor(t)

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"config"}, `expected "config edit"`},
		{[]string{"config", "path"}, `expected "config edit"`},
		{[]string{"config", "edit", "extra"}, `"config edit" accepts no arguments`},
		{[]string{"config", "edit", "extra", "more"}, `"config edit" accepts no arguments`},
	}
	for _, tc := range cases {
		expectRunError(t, tc.args, tc.want)
	}
}

func TestRunConfigEditRequiresTerminalBeforeDiscovery(t *testing.T) {
	// The TTY check precedes path resolution: with discovery forbidden, the
	// terminal error must still be the one returned.
	forbidDiscovery(t)
	forbidEditor(t)
	stubTerminal(t, false, false)

	expectRunError(t, []string{"config", "edit"}, "config edit requires a terminal")
}

func TestRunConfigEditRequiresBothStandardStreams(t *testing.T) {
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
			stubTerminal(t, tc.stdin, tc.stdout)

			expectRunError(t, []string{"config", "edit"}, "config edit requires a terminal")

			// The refusal happens before any file creation.
			path := filepath.Join(dir, "lazycli", "config.yml")
			if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("config file created despite the TTY refusal: stat error = %v", err)
			}
		})
	}
}

func TestRunLeadingDashDashAloneIsNoCommand(t *testing.T) {
	// A leading -- with no remaining tokens fails before Config access.
	forbidDiscovery(t)
	expectRunError(t, []string{"--"}, "no command provided")
}

func TestRunDashDashEscapePassesRestVerbatimToRegisteredPath(t *testing.T) {
	// One leading -- is stripped; every remaining token reaches registered
	// matching verbatim — management names, global flags, even another --.
	useGlobalConfig(t) // registers only "ls"

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--", "config", "edit"}, "command not registered: config edit"},
		{[]string{"--", "create", "keybinding"}, "command not registered: create keybinding"},
		{[]string{"--", "help"}, "command not registered: help"},
		{[]string{"--", "--help"}, "command not registered: --help"},
		{[]string{"--", "--version"}, "command not registered: --version"},
		{[]string{"--", "--"}, "command not registered: --"},
		{[]string{"--", "ls", "--version"}, "command not registered: ls --version"},
	}
	for _, tc := range cases {
		expectRunError(t, tc.args, tc.want)
	}
}

func TestRunDashDashEscapeStillLoadsConfig(t *testing.T) {
	// Missing Config still wins over unknown-Profile matching on the escape
	// path, byte-identical to the ordinary registered path.
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)

	want := `no config found at ` + filepath.Join(dir, "lazycli", "config.yml") + `; run "lazycli config edit" to create one`
	expectRunError(t, []string{"--", "config", "edit"}, want)
}

func TestRunUnreservedLeadingTokensKeepRegisteredPath(t *testing.T) {
	// The config, create, and help namespaces, the --help and --version
	// flags, and the leading -- escape are reserved; every other leading
	// token keeps the Registered-command path, including -h, bare version,
	// and registered invocations carrying --help. The reserved names stay
	// reachable as Registered commands through the -- escape (pinned above).
	useGlobalConfig(t)

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"-h"}, "command not registered: -h"},
		{[]string{"version"}, "command not registered: version"},
		{[]string{"ls", "--help"}, "command not registered: ls --help"},
	}
	for _, tc := range cases {
		expectRunError(t, tc.args, tc.want)
	}
}
