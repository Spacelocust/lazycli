package command

import (
	"bufio"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type Cmd struct {
	name string
	args []string
}

type Runner interface {
	CaptureLines(Cmd) ([]string, error)
}

type OSRunner struct{}

func (OSRunner) CaptureLines(c Cmd) ([]string, error) {
	var output []string
	var stderr strings.Builder

	cmd := exec.Command(c.name, c.args...)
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
