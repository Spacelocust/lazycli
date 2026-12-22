package command_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/command"
)

func TestCmdWithDirReturnsCopiedCommandWithDirectory(t *testing.T) {
	cmd, err := command.New("ls", "-l")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	moved := cmd.WithDir("/tmp/logical")

	if got := moved.Dir(); got != "/tmp/logical" {
		t.Errorf("WithDir().Dir() = %q, want %q", got, "/tmp/logical")
	}
	if got := cmd.Dir(); got != "" {
		t.Errorf("original Dir() = %q, want empty: WithDir must not mutate the receiver", got)
	}
	if got := moved.String(); got != "ls -l" {
		t.Errorf("String() = %q, want %q: the string form excludes directory", got, "ls -l")
	}
	if got := moved.Name(); got != "ls" {
		t.Errorf("Name() = %q, want %q", got, "ls")
	}
	if got := cmd.Name(); got != "ls" {
		t.Errorf("original Name() = %q, want %q", got, "ls")
	}
}

// TestCmdArgsStaysArgsOnlyWithDirectory keeps Args an args-only copy now that
// Cmd also carries a name and a directory (ticket 10 compatibility).
func TestCmdArgsStaysArgsOnlyWithDirectory(t *testing.T) {
	cmd, err := command.New("open", "my file.txt", "-v")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	moved := cmd.WithDir("/tmp/logical")
	want := []string{"my file.txt", "-v"}
	got := moved.Args()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Args() = %q, want args-only %q", got, want)
	}
	got[0] = "mutated"
	if again := moved.Args(); !reflect.DeepEqual(again, want) {
		t.Errorf("Args() after mutating a returned copy = %q, want %q", again, want)
	}
}

// TestOSRunnerCaptureLinesUsesLogicalDirectory proves with a real helper
// process that a Cmd directory runs the child there without changing the
// process-global directory.
func TestOSRunnerCaptureLinesUsesLogicalDirectory(t *testing.T) {
	dir := t.TempDir()
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	before, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}

	cmd := helperCommand(t, "pwd").WithDir(dir)
	got, err := (command.OSRunner{}).CaptureLines(context.Background(), cmd)
	if err != nil {
		t.Fatalf("CaptureLines() error = %v", err)
	}
	if len(got) != 1 || got[0] != want {
		t.Errorf("CaptureLines() = %q, want the logical directory %q", got, want)
	}
	after, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if after != before {
		t.Errorf("process directory changed from %q to %q, want no process-wide chdir", before, after)
	}
}

func TestOSRunnerRunUsesLogicalDirectory(t *testing.T) {
	dir := t.TempDir()
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	before, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}

	cmd := helperCommand(t, "pwd-fail").WithDir(dir)
	err = (command.OSRunner{}).Run(context.Background(), cmd)
	if err == nil {
		t.Fatal("Run() error = nil, want helper failure carrying the working directory")
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("Run() error = %q, want it to contain the logical directory %q", err, want)
	}
	after, getErr := os.Getwd()
	if getErr != nil {
		t.Fatalf("Getwd() error = %v", getErr)
	}
	if after != before {
		t.Errorf("process directory changed from %q to %q, want no process-wide chdir", before, after)
	}
}
