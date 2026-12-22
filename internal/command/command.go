package command

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Cmd is an immutable direct-argv command. Its name and args are hidden; New
// copies the argument slice.
type Cmd struct {
	name string
	args []string
}

// Runner executes commands. Both calls accept context cancellation so that
// quitting can terminate in-flight background actions and refreshes.
type Runner interface {
	CaptureLines(ctx context.Context, c Cmd) ([]string, error)
	Run(ctx context.Context, c Cmd) error
}

type OSRunner struct{}

// CaptureLines runs the command in the current working directory and returns
// its stdout lines. Stderr is included in failures.
func (OSRunner) CaptureLines(ctx context.Context, c Cmd) ([]string, error) {
	var output []string
	var stderr strings.Builder

	cmd := exec.CommandContext(ctx, c.name, c.args...)
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		output = append(output, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		return output, err
	}

	if err := cmd.Wait(); err != nil {
		if diagnostic := strings.TrimSpace(stderr.String()); diagnostic != "" {
			return output, fmt.Errorf("%w: %s", err, diagnostic)
		}
		return output, err
	}

	return output, nil
}

// Run executes a background action in the current working directory. The
// child receives no stdin, successful stdout is discarded so it cannot
// corrupt the TUI, and failures include stderr.
func (OSRunner) Run(ctx context.Context, c Cmd) error {
	var stderr strings.Builder

	cmd := exec.CommandContext(ctx, c.name, c.args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if diagnostic := strings.TrimSpace(stderr.String()); diagnostic != "" {
			return fmt.Errorf("%w: %s", err, diagnostic)
		}
		return err
	}
	return nil
}

func New(args ...string) (Cmd, error) {
	if len(args) == 0 {
		return Cmd{}, errors.New("no command provided")
	}

	return Cmd{
		name: args[0],
		args: append([]string(nil), args[1:]...),
	}, nil
}

func (c Cmd) String() string {
	return strings.Join(append([]string{c.name}, c.args...), " ")
}

// Args returns a copy of the Cmd's arguments, excluding the name, so callers
// such as fake Runners can inspect the exact direct-argv entries.
func (c Cmd) Args() []string { return append([]string(nil), c.args...) }
