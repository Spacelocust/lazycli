package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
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

// useConfigDir writes a minimal config.yml whose only Profile registers the
// "ls" Registered command, then switches the test's working directory to it.
func useConfigDir(t *testing.T) {
	t.Helper()

	dir := t.TempDir()
	contents := []byte("profiles:\n  - name: ls\n    registered_commands:\n      - ls\n")
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), contents, 0o600); err != nil {
		t.Fatalf("writing config.yml: %v", err)
	}
	t.Chdir(dir)
}

func TestRunVersionPrintsBuildInformation(t *testing.T) {
	// The directory holds no config.yml: --version is handled before command
	// parsing and config loading, so it succeeds in any directory.
	t.Chdir(t.TempDir())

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
	t.Chdir(t.TempDir())

	expectRunError(t, nil, "no command provided")
}

func TestRunUnknownInvocationStillFails(t *testing.T) {
	useConfigDir(t)

	expectRunError(t, []string{"frobnicate"}, "command not registered: frobnicate")
}

func TestRunVersionFlagOutsideFirstPositionIsNotHandled(t *testing.T) {
	useConfigDir(t)

	// "ls --version" is an ordinary invocation whose Registered command
	// selects no Profile; only a leading --version prints build information.
	expectRunError(t, []string{"ls", "--version"}, "command not registered: ls --version")
}
