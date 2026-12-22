package command_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Spacelocust/lazycli/internal/command"
)

// helperCommand builds a command that re-executes this test binary and runs
// only TestCommandHelperProcess with the given marker, mode, and payload.
func helperCommand(t *testing.T, mode string, payload ...string) command.Cmd {
	t.Helper()
	args := append([]string{os.Args[0], "-test.run=TestCommandHelperProcess", "lazycli-helper", mode}, payload...)
	cmd, err := command.New(args...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return cmd
}

func TestOSRunnerRunPassesDirectArgvWithoutShell(t *testing.T) {
	cmd := helperCommand(t, "argv", "a b", "*", "x|y", "$0")
	err := (command.OSRunner{}).Run(context.Background(), cmd)
	if err == nil {
		t.Fatal("Run() error = nil, want helper failure carrying argv")
	}
	for _, want := range []string{"arg:a b", "arg:*", "arg:x|y", "arg:$0"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run() error = %q, want it to contain %q (direct argv, no shell)", err, want)
		}
	}
}

func TestOSRunnerRunProvidesNoStdin(t *testing.T) {
	cmd := helperCommand(t, "stdin")
	err := (command.OSRunner{}).Run(context.Background(), cmd)
	if err == nil {
		t.Fatal("Run() error = nil, want helper failure reporting stdin state")
	}
	if !strings.Contains(err.Error(), "no-stdin") {
		t.Errorf("Run() error = %q, want helper to report no stdin", err)
	}
}

func TestOSRunnerRunDiscardsSuccessfulStdout(t *testing.T) {
	cmd := helperCommand(t, "spam")
	done := make(chan error, 1)
	go func() { done <- (command.OSRunner{}).Run(context.Background(), cmd) }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run() error = %v, want success with stdout discarded", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run() did not return within 10s, want successful stdout discarded without blocking")
	}
}

func TestOSRunnerRunIncludesStderrInFailures(t *testing.T) {
	cmd := helperCommand(t, "fail")
	err := (command.OSRunner{}).Run(context.Background(), cmd)
	if err == nil {
		t.Fatal("Run() error = nil, want helper failure")
	}
	if !strings.Contains(err.Error(), "helper diagnostic") {
		t.Errorf("Run() error = %q, want command stderr", err)
	}
}

func TestOSRunnerRunCancellationKillsChild(t *testing.T) {
	cmd := helperCommand(t, "sleep")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- (command.OSRunner{}).Run(ctx, cmd) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("Run() error = nil after cancellation, want context error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run() did not return within 5s of cancellation, want the child killed")
	}
}

func TestOSRunnerRunPreservesInvocationDirectory(t *testing.T) {
	cmd := helperCommand(t, "pwd-fail")
	err := (command.OSRunner{}).Run(context.Background(), cmd)
	if err == nil {
		t.Fatal("Run() error = nil, want helper failure carrying the working directory")
	}
	wd, werr := os.Getwd()
	if werr != nil {
		t.Fatalf("Getwd() error = %v", werr)
	}
	if !strings.Contains(err.Error(), wd) {
		t.Errorf("Run() error = %q, want it to contain the invocation directory %q", err, wd)
	}
}

func TestOSRunnerCaptureLinesCancellationKillsChild(t *testing.T) {
	cmd := helperCommand(t, "sleep")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := (command.OSRunner{}).CaptureLines(ctx, cmd)
		done <- err
	}()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Error("CaptureLines() error = nil after cancellation, want context error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("CaptureLines() did not return within 5s of cancellation, want the child killed")
	}
}

func TestOSRunnerCaptureLinesPreservesInvocationDirectory(t *testing.T) {
	cmd := helperCommand(t, "pwd")
	got, err := (command.OSRunner{}).CaptureLines(context.Background(), cmd)
	if err != nil {
		t.Fatalf("CaptureLines() error = %v", err)
	}
	wd, werr := os.Getwd()
	if werr != nil {
		t.Fatalf("Getwd() error = %v", werr)
	}
	if len(got) != 1 || got[0] != wd {
		t.Errorf("CaptureLines() = %q, want the invocation directory %q", got, wd)
	}
}
