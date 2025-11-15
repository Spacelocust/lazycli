package tools

import (
	"bufio"
	"os/exec"

	"github.com/Spacelocust/lazycli/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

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

func (c *Cmd) ExecInteractiveCommand() tea.Cmd {
	return tea.ExecProcess(exec.Command(c.name, c.args...), func(err error) tea.Msg {
		return ui.ErrorMsg{Err: err}
	})
}

// func (c Cmd) ExecCommand() (string, ErrorMsg) {
// 	output, err := exec.Command(c.name, c.args...).CombinedOutput()

// 	if err != nil {
// 		if len(output) > 0 {
// 			return "", ErrorMsg{err: fmt.Errorf("%v: %s", err, string(output))}
// 		}
// 		return "", ErrorMsg{err: err}
// 	}

// 	return string(output), ErrorMsg{err: nil}
// }

func (c *Cmd) ExecAndCaptureLines() ([]string, error) {
	var output []string

	cmd := exec.Command(c.name, c.args...)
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
		return output, err
	}

	return output, nil
}
