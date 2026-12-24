//go:build linux

package ui_test

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/unix"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/ui"
)

// openPTY returns a master/slave pseudo-terminal pair sized 80x24, skipping
// the test when the sandbox cannot provide a PTY.
func openPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal available: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		t.Skipf("cannot unlock pseudo-terminal: %v", err)
	}
	n, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		t.Skipf("cannot get pseudo-terminal number: %v", err)
	}
	slave, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR, 0)
	if err != nil {
		t.Skipf("cannot open pseudo-terminal slave: %v", err)
	}
	// The slave is deliberately not closed on cleanup: bubbletea's
	// RestoreTerminal spawns an unjoined checkResize goroutine (tea.go:914)
	// that can still read slave.Fd() after Run returns, and Close races
	// that read (Close writes poll.FD.Sysfd; Fd reads it lock-free).
	// The descriptor is reclaimed when the test binary exits.
	if err := unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 24, Col: 80}); err != nil {
		t.Fatalf("IoctlSetWinsize() error = %v", err)
	}
	return master, slave
}

// ptyOutput accumulates everything written to the master side of a PTY by a
// dedicated reader goroutine, so waits never depend on read deadlines.
type ptyOutput struct {
	mu  sync.Mutex
	buf strings.Builder
	ch  chan struct{}
}

func newPTYOutput(master *os.File) *ptyOutput {
	o := &ptyOutput{ch: make(chan struct{}, 1)}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			if n > 0 {
				o.mu.Lock()
				o.buf.Write(buf[:n])
				o.mu.Unlock()
				select {
				case o.ch <- struct{}{}:
				default:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return o
}

func (o *ptyOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

// waitFor blocks until the accumulated PTY output contains want or the
// timeout elapses, returning the accumulated output either way.
func (o *ptyOutput) waitFor(want string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		if s := o.String(); strings.Contains(s, want) {
			return s, nil
		}
		if time.Now().After(deadline) {
			return o.String(), fmt.Errorf("timed out waiting for %q", want)
		}
		select {
		case <-o.ch:
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// handoffResult records what the model observed when the handoff completion
// message was processed.
type handoffResult struct {
	err       error
	rawAtDone bool // terminal back under program control (raw) at completion
}

// handoffModel is a minimal Bubble Tea model that hands one immutable command
// off on Init and records the completion message together with the terminal
// state observed while processing it.
type handoffModel struct {
	cmd   tea.Cmd
	slave *os.File
	done  chan handoffResult
}

func (m handoffModel) Init() tea.Cmd { return m.cmd }

func (m handoffModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if done, ok := msg.(ui.HandoffDoneMsg); ok {
		raw := false
		if state, err := unix.IoctlGetTermios(int(m.slave.Fd()), unix.TCGETS); err == nil {
			raw = state.Lflag&unix.ICANON == 0
		}
		m.done <- handoffResult{err: done.Err, rawAtDone: raw}
		return m, tea.Quit
	}
	return m, nil
}

func (m handoffModel) View() string { return "program-view\r\n" }

// TestExecHandoffYieldsTerminalAndReportsExitResultAfterRestore proves the
// production Handoff adapter in a real pseudo-terminal: the child inherits
// the terminal I/O, the terminal is released before the child starts and
// restored before completion is reported, the completion carries the child's
// exit result, the child runs in the command's logical directory, and the
// child is reaped rather than leaked.
func TestExecHandoffYieldsTerminalAndReportsExitResultAfterRestore(t *testing.T) {
	for _, test := range []struct {
		name     string
		exitCode string
		wantErr  string // empty means a nil exit result
	}{
		{name: "success exit result", exitCode: "0", wantErr: ""},
		{name: "failure exit result", exitCode: "7", wantErr: "exit status 7"},
	} {
		t.Run(test.name, func(t *testing.T) {
			master, slave := openPTY(t)
			dir := t.TempDir()
			pidFile := filepath.Join(dir, "pid")
			termiosFile := filepath.Join(dir, "termios")
			wdFile := filepath.Join(dir, "wd")

			cmd, err := command.New(os.Args[0], "-test.run=TestHandoffHelperProcess",
				"lazycli-handoff-helper", "interactive", pidFile, termiosFile, wdFile, test.exitCode)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			cmd = cmd.WithDir(dir)

			done := make(chan handoffResult, 1)
			model := handoffModel{cmd: ui.ExecHandoff{}.HandOff(cmd), slave: slave, done: done}
			program := tea.NewProgram(model, tea.WithInput(slave), tea.WithOutput(slave))
			var programErr error
			programDone := make(chan struct{})
			go func() {
				_, err := program.Run()
				programErr = err
				close(programDone)
			}()
			t.Cleanup(func() {
				program.Kill()
				select {
				case <-programDone:
				case <-time.After(5 * time.Second):
				}
			})

			out := newPTYOutput(master)
			wait := func(want string) {
				t.Helper()
				if _, err := out.waitFor(want, 10*time.Second); err != nil {
					select {
					case <-programDone:
						t.Fatalf("waiting for %q: %v (program exited early, error = %v); PTY output: %q", want, err, programErr, out.String())
					default:
						t.Fatalf("waiting for %q: %v; PTY output: %q", want, err, out.String())
					}
				}
			}

			// The child owns the terminal and signals it is ready to read.
			wait("child-ready")

			// The child inherited the terminal stdin: a line typed on the
			// master reaches the child.
			if _, err := master.Write([]byte("hello\n")); err != nil {
				t.Fatalf("master.Write() error = %v", err)
			}
			// The child inherited the terminal stdout: its reply arrives on
			// the master.
			wait("child-saw:hello")

			// Completion is reported only after terminal restoration and
			// carries the child's exit result.
			var result handoffResult
			select {
			case result = <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("timed out waiting for the handoff completion message")
			}
			if test.wantErr == "" {
				if result.err != nil {
					t.Errorf("HandoffDoneMsg.Err = %v, want nil exit result", result.err)
				}
			} else if result.err == nil || !strings.Contains(result.err.Error(), test.wantErr) {
				t.Errorf("HandoffDoneMsg.Err = %v, want the exit result containing %q", result.err, test.wantErr)
			}
			if !result.rawAtDone {
				t.Error("terminal still released (cooked) when the completion was processed, want restoration before completion")
			}

			// The terminal was released to the child before it started: the
			// child observed a cooked terminal on its own stdin.
			content, err := os.ReadFile(termiosFile)
			if err != nil {
				t.Fatalf("ReadFile(termios) error = %v", err)
			}
			if got := strings.TrimSpace(string(content)); got != "cooked" {
				t.Errorf("child stdin termios = %q, want cooked: the terminal must be released before the child starts", got)
			}

			// The child ran in the command's logical directory.
			content, err = os.ReadFile(wdFile)
			if err != nil {
				t.Fatalf("ReadFile(wd) error = %v", err)
			}
			wantDir, err := filepath.EvalSymlinks(dir)
			if err != nil {
				t.Fatalf("EvalSymlinks() error = %v", err)
			}
			if got := strings.TrimSpace(string(content)); got != wantDir {
				t.Errorf("child working directory = %q, want the command's logical directory %q", got, wantDir)
			}

			// The Handoff owns the child lifecycle: the child is reaped, not
			// leaked, once the handoff completes.
			content, err = os.ReadFile(pidFile)
			if err != nil {
				t.Fatalf("ReadFile(pid) error = %v", err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
			if err != nil {
				t.Fatalf("Atoi(pid) error = %v", err)
			}
			if err := unix.Kill(pid, 0); !errors.Is(err, unix.ESRCH) {
				t.Errorf("kill(pid, 0) error = %v, want ESRCH: the interactive child must be reaped after handoff", err)
			}

			select {
			case <-programDone:
				if programErr != nil {
					t.Errorf("program.Run() error = %v, want clean exit", programErr)
				}
			case <-time.After(10 * time.Second):
				t.Error("program did not exit after the handoff completion")
			}
		})
	}
}

// TestHandoffHelperProcess is the helper entry point for the PTY handoff
// tests. The marker keeps direct `go test` runs inert.
func TestHandoffHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "lazycli-handoff-helper" || i+1 >= len(os.Args) {
			continue
		}
		if os.Args[i+1] != "interactive" || i+5 >= len(os.Args) {
			return
		}
		pidFile, termiosFile, wdFile := os.Args[i+2], os.Args[i+3], os.Args[i+4]
		exitCode, err := strconv.Atoi(os.Args[i+5])
		if err != nil {
			os.Exit(2)
		}

		if err := os.WriteFile(pidFile, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
			os.Exit(2)
		}
		termios := "raw"
		if state, err := unix.IoctlGetTermios(0, unix.TCGETS); err == nil && state.Lflag&unix.ICANON != 0 {
			termios = "cooked"
		}
		if err := os.WriteFile(termiosFile, []byte(termios), 0o600); err != nil {
			os.Exit(2)
		}
		if wd, err := os.Getwd(); err == nil {
			_ = os.WriteFile(wdFile, []byte(wd), 0o600)
		}

		if _, err := fmt.Fprintln(os.Stdout, "child-ready"); err != nil {
			os.Exit(2)
		}
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			os.Exit(2)
		}
		if _, err := fmt.Fprintf(os.Stdout, "child-saw:%s\n", strings.TrimRight(line, "\r\n")); err != nil {
			os.Exit(2)
		}
		os.Exit(exitCode)
	}
}
