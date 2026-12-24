package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStdout runs fn with os.Stdout redirected to a pipe and returns
// everything fn printed to standard output, along with fn's error.
func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()

	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	os.Stdout = writer
	defer func() { os.Stdout = original }()

	runErr := fn()

	if err := writer.Close(); err != nil {
		t.Fatalf("closing stdout pipe writer: %v", err)
	}
	var printed bytes.Buffer
	if _, err := io.Copy(&printed, reader); err != nil {
		t.Fatalf("reading captured stdout: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("closing stdout pipe reader: %v", err)
	}
	return printed.String(), runErr
}

// expectRunError runs run(args) with stdout captured and asserts the run
// fails with exactly wantErr and prints nothing to standard output.
func expectRunError(t *testing.T, args []string, wantErr string) {
	t.Helper()

	output, err := captureStdout(t, func() error { return run(args) })
	if err == nil {
		t.Fatalf("run(%q) error = nil, want %q", args, wantErr)
	}
	if got := err.Error(); got != wantErr {
		t.Errorf("run(%q) error = %q, want %q", args, got, wantErr)
	}
	if output != "" {
		t.Errorf("run(%q) printed %q, want no output", args, output)
	}
}

// stubDiscovery replaces the config-dir and environment doubles behind the
// run(args) seam for the duration of the test. dir is the per-OS user config
// directory the double reports; env backs the environment lookup.
func stubDiscovery(t *testing.T, dir string, env map[string]string) {
	t.Helper()

	originalDir, originalGetenv := userConfigDir, getenv
	t.Cleanup(func() { userConfigDir, getenv = originalDir, originalGetenv })
	userConfigDir = func() (string, error) { return dir, nil }
	getenv = func(key string) string { return env[key] }
}

// forbidDiscovery points both discovery doubles at spies that fail the test
// when called, pinning that a code path never touches Config discovery.
func forbidDiscovery(t *testing.T) {
	t.Helper()

	originalDir, originalGetenv := userConfigDir, getenv
	t.Cleanup(func() { userConfigDir, getenv = originalDir, originalGetenv })
	userConfigDir = func() (string, error) {
		t.Error("userConfigDir called, want no Config discovery")
		return "", errors.New("forbidden")
	}
	getenv = func(key string) string {
		t.Errorf("getenv(%q) called, want no Config discovery", key)
		return ""
	}
}

// writeGlobalConfig writes contents to <dir>/lazycli/config.yml and returns
// the path.
func writeGlobalConfig(t *testing.T, dir, contents string) string {
	t.Helper()

	path := filepath.Join(dir, "lazycli", "config.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating Global config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("writing Global config: %v", err)
	}
	return path
}

// useGlobalConfig points the config-dir double at a temp directory holding a
// minimal Global config whose only Profile registers the "ls" Registered
// command, and returns that directory.
func useGlobalConfig(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n")
	return dir
}

// writeLegacyLocalConfig writes a valid invocation-directory config.yml
// (a Local config, inert since the Global config discovery landed) into dir
// and switches the test's working directory to it.
func writeLegacyLocalConfig(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	contents := []byte("profiles:\n  - name: ls\n    registered_commands:\n      - ls\n")
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), contents, 0o600); err != nil {
		t.Fatalf("writing legacy Local config: %v", err)
	}
	t.Chdir(dir)
}

func TestRunVersionPrintsBuildInformation(t *testing.T) {
	// --version is handled before command parsing and Config discovery, so
	// it succeeds with discovery forbidden entirely.
	forbidDiscovery(t)

	for _, args := range [][]string{{"--version"}, {"--version", "extra"}} {
		output, err := captureStdout(t, func() error { return run(args) })
		if err != nil {
			t.Errorf("run(%q) error = %v, want nil", args, err)
		}
		// The test binary is unstamped: version defaults to dev and commit and
		// date hold their empty defaults.
		want := "version: dev\ncommit: \ndate: \n"
		if output != want {
			t.Errorf("run(%q) output = %q, want %q", args, output, want)
		}
	}
}

func TestRunNoArgumentsStillFails(t *testing.T) {
	// No arguments fails before Config discovery.
	forbidDiscovery(t)

	expectRunError(t, nil, "no command provided")
}

func TestRunUnknownInvocationStillFails(t *testing.T) {
	useGlobalConfig(t)

	expectRunError(t, []string{"frobnicate"}, "command not registered: frobnicate")
}

func TestRunVersionFlagOutsideFirstPositionIsNotHandled(t *testing.T) {
	useGlobalConfig(t)

	// "ls --version" is an ordinary invocation whose Registered command
	// selects no Profile; only a leading --version prints build information.
	expectRunError(t, []string{"ls", "--version"}, "command not registered: ls --version")
}

func TestRunMissingGlobalConfigPointsAtConfigEdit(t *testing.T) {
	// The invocation directory holds a legacy Local config that must stay
	// unread: discovery uses only the Global config path.
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	writeLegacyLocalConfig(t)

	want := `no config found at ` + filepath.Join(dir, "lazycli", "config.yml") + `; run "lazycli config edit" to create one`
	expectRunError(t, []string{"ls"}, want)
}

func TestRunEmptyGlobalConfigIsZeroConfigAndIgnoresLocal(t *testing.T) {
	// An empty Global config is a valid zero Config, so the invocation fails
	// with command-not-registered; the valid legacy ./config.yml stays inert.
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	writeGlobalConfig(t, dir, "")
	writeLegacyLocalConfig(t)

	expectRunError(t, []string{"ls"}, "command not registered: ls")
}

func TestRunInvalidGlobalConfigNamesResolvedPath(t *testing.T) {
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	path := writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    bogus: 1\n")

	output, err := captureStdout(t, func() error { return run([]string{"ls"}) })
	if err == nil {
		t.Fatal("run() error = nil, want a parse error")
	}
	if want := `parse config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("run() error = %q, want prefix %q", err, want)
	}
	if output != "" {
		t.Errorf("run() printed %q, want no output", output)
	}
}

func TestRunEnvOverrideWinsOverGlobalPath(t *testing.T) {
	// Both files are invalid with distinct errors, so the failure names
	// whichever file discovery chose; neither can reach the TUI.
	dir := t.TempDir()
	globalPath := writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    bogus: 1\n")

	envPath := filepath.Join(t.TempDir(), "custom.yml")
	if err := os.WriteFile(envPath, []byte("profiles:\n  - name: ls\n    lines_to_skip: -1\n"), 0o600); err != nil {
		t.Fatalf("writing override config: %v", err)
	}
	stubDiscovery(t, dir, map[string]string{"LAZYCLI_CONFIG": envPath})

	output, err := captureStdout(t, func() error { return run([]string{"ls"}) })
	if err == nil {
		t.Fatal("run() error = nil, want a parse error")
	}
	if want := `parse config "` + envPath + `": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("run() error = %q, want prefix %q naming the LAZYCLI_CONFIG path", err, want)
	}
	if strings.Contains(err.Error(), globalPath) {
		t.Errorf("run() error = %q, want no reference to the default Global config path", err)
	}
	if output != "" {
		t.Errorf("run() printed %q, want no output", output)
	}
}

func TestRunEnvOverrideRelativeResolvesAgainstInvocationDir(t *testing.T) {
	// The override file exists only under the invocation directory, so a
	// parse error naming the verbatim value proves both the resolution base
	// and the message wording.
	dir := t.TempDir()
	stubDiscovery(t, dir, map[string]string{"LAZYCLI_CONFIG": "configs/custom.yml"})

	invocationDir := t.TempDir()
	t.Chdir(invocationDir)
	path := filepath.Join(invocationDir, "configs", "custom.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("profiles:\n  - name: ls\n    bogus: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	output, err := captureStdout(t, func() error { return run([]string{"ls"}) })
	if err == nil {
		t.Fatal("run() error = nil, want a parse error")
	}
	if want := `parse config "configs/custom.yml": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("run() error = %q, want prefix %q", err, want)
	}
	if output != "" {
		t.Errorf("run() printed %q, want no output", output)
	}
}

func TestRunEnvOverrideEmptyOrWhitespaceIsUnset(t *testing.T) {
	for _, value := range []string{"", " ", "   ", "\t\n"} {
		t.Run(fmt.Sprintf("%q", value), func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, map[string]string{"LAZYCLI_CONFIG": value})

			want := `no config found at ` + filepath.Join(dir, "lazycli", "config.yml") + `; run "lazycli config edit" to create one`
			expectRunError(t, []string{"ls"}, want)
		})
	}
}

func TestRunConfigDirErrorPropagates(t *testing.T) {
	originalDir, originalGetenv := userConfigDir, getenv
	t.Cleanup(func() { userConfigDir, getenv = originalDir, originalGetenv })
	userConfigDir = func() (string, error) {
		return "", errors.New("neither $XDG_CONFIG_HOME nor $HOME are defined")
	}
	getenv = func(string) string { return "" }

	output, err := captureStdout(t, func() error { return run([]string{"ls"}) })
	if err == nil {
		t.Fatal("run() error = nil, want the config-dir failure")
	}
	if !strings.Contains(err.Error(), "neither $XDG_CONFIG_HOME nor $HOME are defined") {
		t.Errorf("run() error = %q, want it to contain the config-dir reason", err)
	}
	if output != "" {
		t.Errorf("run() printed %q, want no output", output)
	}
}
