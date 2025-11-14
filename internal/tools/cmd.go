package tools

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type ErrorMsg struct{ err error }

func (e ErrorMsg) Error() error {
	return e.err
}

type Cmd struct {
	name string
	args []string
}

func NewCmd(args ...string) Cmd {
	return Cmd{
		name: args[0],
		args: args[1:],
	}
}

func (c Cmd) ExecInteractiveCommand() tea.Cmd {
	return tea.ExecProcess(exec.Command(c.name, c.args...), func(err error) tea.Msg {
		return ErrorMsg{err}
	})
}

func (c Cmd) ExecCommand() (string, ErrorMsg) {
	output, err := exec.Command(c.name, c.args...).CombinedOutput()

	if err != nil {
		if len(output) > 0 {
			return "", ErrorMsg{err: fmt.Errorf("%v: %s", err, string(output))}
		}
		return "", ErrorMsg{err: err}
	}

	return string(output), ErrorMsg{err: nil}
}

// func AsyncExecCommand[T any](c *Cmd) ErrorMsg {
// 	output := []T{}

// 	cmd := exec.Command(c.name, c.args...)
// 	stdout, err := cmd.StdoutPipe()
// 	if err != nil {
// 		return ErrorMsg{err: err}
// 	}

// 	if err := cmd.Start(); err != nil {
// 		return ErrorMsg{err: err}
// 	}

// 	scanner := bufio.NewScanner(stdout)
// 	for scanner.Scan() {
// 		line := scanner.Text()
// 		var x any = line
// 		if converted, ok := x.(T); ok {
// 			output = append(output, converted)
// 		}
// 	}

// 	if err := scanner.Err(); err != nil {
// 		return ErrorMsg{err: err}
// 	}

// 	if err := cmd.Wait(); err != nil {
// 		return ErrorMsg{err: err}
// 	}

// 	return ErrorMsg{err: nil}
// }

type CommandResult struct {
	Output []string
	Err    error
}

func CastInto[T any](slice []string) []T {
	result := []T{}
	for s := range slice {
		result = append(result, T(s))
	}
	return result
}

func (c Cmd) AsyncExecCommand() tea.Msg {
	output := []string{}
	cmd := exec.Command(c.name, c.args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return CommandResult{Err: err}
	}

	if err := cmd.Start(); err != nil {
		return CommandResult{Err: err}
	}

	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				// Process last line if it doesn't end with \n
				if line != "" {
					output = append(output, strings.TrimSpace(line))
				}
				break
			}
			return CommandResult{Output: output, Err: err}
		}
		output = append(output, strings.TrimSpace(line))
	}

	if err := cmd.Wait(); err != nil {
		return CommandResult{Output: output, Err: err}
	}

	// fmt.Printf("%+v\n", output)

	return CommandResult{Output: output, Err: nil}
}
