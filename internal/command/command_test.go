package command_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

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

func TestCmdArgsReturnsCopiedArguments(t *testing.T) {
	cmd, err := command.New("open", "my file.txt", "-v")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	want := []string{"my file.txt", "-v"}
	got := cmd.Args()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Args() = %q, want %q", got, want)
	}
	got[0] = "mutated"
	if again := cmd.Args(); !reflect.DeepEqual(again, want) {
		t.Errorf("Args() after mutating a returned copy = %q, want %q", again, want)
	}
}

func TestOSRunnerCapturesOutputLines(t *testing.T) {
	cmd, err := command.New(os.Args[0], "-test.run=TestCommandHelperProcess", "--")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	got, err := (command.OSRunner{}).CaptureLines(context.Background(), cmd)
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

	_, err = (command.OSRunner{}).CaptureLines(context.Background(), cmd)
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

	for i, arg := range os.Args {
		if arg == "lazycli-helper" && i+1 < len(os.Args) {
			runHelperMode(os.Args[i+1], os.Args[i+2:])
			return
		}
	}

	switch os.Args[len(os.Args)-1] {
	case "--":
		if _, err := fmt.Fprintln(os.Stdout, "first"); err != nil {
			os.Exit(2)
		}
		if _, err := fmt.Fprintln(os.Stdout, "second"); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "helper diagnostic")
		os.Exit(2)
	}
}

// runHelperMode implements the marker-dispatched helper modes used by the
// Runner tests. The marker keeps direct `go test` runs inert.
func runHelperMode(mode string, payload []string) {
	switch mode {
	case "argv":
		for _, arg := range payload {
			fmt.Fprintf(os.Stderr, "arg:%s\n", arg)
		}
		os.Exit(1)
	case "stdin":
		data, _ := io.ReadAll(os.Stdin)
		if len(data) == 0 {
			fmt.Fprintln(os.Stderr, "no-stdin")
		} else {
			fmt.Fprintf(os.Stderr, "got-stdin:%d bytes\n", len(data))
		}
		os.Exit(1)
	case "spam":
		if _, err := fmt.Fprint(os.Stdout, strings.Repeat("x", 1<<20)); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "sleep":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	case "pwd":
		wd, _ := os.Getwd()
		if _, err := fmt.Fprintln(os.Stdout, wd); err != nil {
			os.Exit(2)
		}
		os.Exit(0)
	case "pwd-fail":
		wd, _ := os.Getwd()
		fmt.Fprintln(os.Stderr, wd)
		os.Exit(1)
	case "fail":
		fmt.Fprintln(os.Stderr, "helper diagnostic")
		os.Exit(2)
	}
	os.Exit(0)
}
