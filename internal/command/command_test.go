package command_test

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/command"
)

func TestNewBuildsCommandString(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "with arguments", args: []string{"ls", "-l"}, want: "ls -l"},
		{name: "without arguments", args: []string{"ls"}, want: "ls"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd, err := command.New(test.args...)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if got := cmd.String(); got != test.want {
				t.Errorf("String() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestNewRejectsMissingCommand(t *testing.T) {
	if _, err := command.New(); err == nil {
		t.Error("New() error = nil, want missing command error")
	}
}

func TestOSRunnerCapturesOutputLines(t *testing.T) {
	cmd, err := command.New(os.Args[0], "-test.run=TestCommandHelperProcess", "--")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := (command.OSRunner{}).CaptureLines(cmd)
	if err != nil {
		t.Fatalf("CaptureLines() error = %v", err)
	}
	want := []string{"first", "second"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CaptureLines() = %q, want %q", got, want)
	}
}

func TestOSRunnerIncludesStderrInErrors(t *testing.T) {
	cmd, err := command.New(os.Args[0], "-test.run=TestCommandHelperProcess", "fail")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	_, err = (command.OSRunner{}).CaptureLines(cmd)
	if err == nil {
		t.Fatal("CaptureLines() error = nil, want helper failure")
	}
	if !strings.Contains(err.Error(), "helper diagnostic") {
		t.Errorf("CaptureLines() error = %q, want command stderr", err)
	}
}

func TestCommandHelperProcess(t *testing.T) {
	if len(os.Args) == 0 {
		return
	}

	switch os.Args[len(os.Args)-1] {
	case "--":
		fmt.Fprintln(os.Stdout, "first")
		fmt.Fprintln(os.Stdout, "second")
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "helper diagnostic")
		os.Exit(2)
	}
}
