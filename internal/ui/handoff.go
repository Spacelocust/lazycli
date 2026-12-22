package ui

import (
	"fmt"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/command"
)

// Handoff is the UI adapter that yields the terminal to an Interactive
// action's child. It accepts an immutable command and returns a Bubble Tea
// command. During handoff the child owns terminal input and its own
// lifecycle, so List cleanup remains responsible only for background work.
// Completion is reported as a HandoffDoneMsg only after the terminal is
// restored, and it includes the child's exit result.
type Handoff interface {
	HandOff(c command.Cmd) tea.Cmd
}

// ExecHandoff is the production Handoff adapter. It hands the immutable
// command to Bubble Tea's ExecProcess: the program releases the terminal and
// cancels its input reader, the child inherits the terminal I/O, and the
// terminal is restored before the completion message is produced.
type ExecHandoff struct{}

// HandOff returns a Bubble Tea command that runs c with the terminal yielded
// to the child. The child inherits the terminal stdin, stdout, and stderr and
// runs in the command's logical directory. The resulting HandoffDoneMsg is
// produced only after the terminal is restored and carries the child's exit
// result, wrapped with the command for diagnosability.
func (ExecHandoff) HandOff(c command.Cmd) tea.Cmd {
	cmd := exec.Command(c.Name(), c.Args()...)
	if dir := c.Dir(); dir != "" {
		cmd.Dir = dir
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		if err != nil {
			return HandoffDoneMsg{Err: fmt.Errorf("%s: %w", c, err)}
		}
		return HandoffDoneMsg{}
	})
}
