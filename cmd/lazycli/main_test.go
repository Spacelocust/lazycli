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

	output, err := captureStdout(t, func() error { return run(nil) })
	if err == nil {
		t.Fatal("run(nil) error = nil, want missing command error")
	}
	if got, want := err.Error(), "no command provided"; got != want {
		t.Errorf("run(nil) error = %q, want %q", got, want)
	}
	if output != "" {
		t.Errorf("run(nil) printed %q, want no output", output)
	}
}

func TestRunUnknownInvocationStillFails(t *testing.T) {
	useConfigDir(t)

	output, err := captureStdout(t, func() error { return run([]string{"frobnicate"}) })
	if err == nil {
		t.Fatal("run(frobnicate) error = nil, want unregistered command error")
	}
	if got, want := err.Error(), "command not registered: frobnicate"; got != want {
		t.Errorf("run(frobnicate) error = %q, want %q", got, want)
	}
	if output != "" {
		t.Errorf("run(frobnicate) printed %q, want no output", output)
	}
}

func TestRunVersionFlagOutsideFirstPositionIsNotHandled(t *testing.T) {
	useConfigDir(t)

	// "ls --version" is an ordinary invocation whose Registered command
	// selects no Profile; only a leading --version prints build information.
	output, err := captureStdout(t, func() error { return run([]string{"ls", "--version"}) })
	if err == nil {
		t.Fatal("run(ls --version) error = nil, want unregistered command error")
	}
	if got, want := err.Error(), "command not registered: ls --version"; got != want {
		t.Errorf("run(ls --version) error = %q, want %q", got, want)
	}
	if output != "" {
		t.Errorf("run(ls --version) printed %q, want no output", output)
	}
}
