//go:build linux

package models_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/sys/unix"

	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/models"
	"github.com/Spacelocust/lazycli/internal/workspace"
)

// openSmokePTY returns a master/slave pseudo-terminal pair sized cols x rows,
// skipping the test when the sandbox cannot provide a PTY.
func openSmokePTY(t *testing.T, cols, rows int) (master, slave *os.File) {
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
	t.Cleanup(func() { _ = slave.Close() })
	if err := unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: uint16(rows), Col: uint16(cols)}); err != nil {
		t.Fatalf("IoctlSetWinsize() error = %v", err)
	}
	return master, slave
}

// smokeOutput accumulates everything written to the master side of a PTY by a
// dedicated reader goroutine, so waits never depend on read deadlines.
type smokeOutput struct {
	mu  sync.Mutex
	buf strings.Builder
	ch  chan struct{}
}

func newSmokeOutput(master *os.File) *smokeOutput {
	o := &smokeOutput{ch: make(chan struct{}, 1)}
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

// ansiPattern matches CSI escape sequences so assertions can run on plain
// text regardless of the color profile the terminal negotiates.
var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;:?]*[ -/]*[@-~]")

func (o *smokeOutput) plain() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return ansiPattern.ReplaceAllString(o.buf.String(), "")
}

// waitForSince blocks until the output accumulated after offset contains
// want, returning the plain output either way.
func (o *smokeOutput) waitForSince(offset int, want string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for {
		s := o.plain()
		if len(s) > offset && strings.Contains(s[offset:], want) {
			return s, nil
		}
		if time.Now().After(deadline) {
			return s, fmt.Errorf("timed out waiting for %q after offset %d", want, offset)
		}
		select {
		case <-o.ch:
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (o *smokeOutput) offset() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(ansiPattern.ReplaceAllString(o.buf.String(), ""))
}

// TestOverlaySmokeHelperProcess is the helper entry point for the overlay PTY
// smoke test. The marker keeps direct `go test` runs inert; the "lines" mode
// is the Registered command whose Rows the TUI refreshes.
func TestOverlaySmokeHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "lazycli-overlay-smoke" || i+1 >= len(os.Args) {
			continue
		}
		if os.Args[i+1] != "lines" {
			return
		}
		for n := 0; n < 30; n++ {
			fmt.Printf("row-%02d\n", n)
		}
		os.Exit(0)
	}
}

// TestListOverlayPTYSmokeOverflowingHelp drives the real TUI in a
// pseudo-terminal with the real config loader, OS runner, and workspace: ?
// opens the Help overlay, the overflowing help shows the scroll hint footer,
// pgdown/pgup scroll pages, esc dismisses back to the unchanged List, reopening
// resets to the top, and q quits cleanly from the overlay.
func TestListOverlayPTYSmokeOverflowingHelp(t *testing.T) {
	master, slave := openSmokePTY(t, 70, 10)

	// The Registered command is this test binary in "lines" mode; the config
	// is written so its registered_commands entry matches exactly.
	cmd, err := command.New(os.Args[0], "-test.run=TestOverlaySmokeHelperProcess", "lazycli-overlay-smoke", "lines")
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	dir := t.TempDir()
	var bindings strings.Builder
	for i, key := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "x", "y"} {
		fmt.Fprintf(&bindings, "      - key: %s\n        label: label-%02d\n        command: echo cmd-%02d $0\n", key, i, i)
	}
	configYAML := fmt.Sprintf(`profiles:
  - name: ls
    registered_commands:
      - %q
    key_bindings:
%s`, cmd.String(), bindings.String())
	configPath := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(configPath, []byte(configYAML), 0o600); err != nil {
		t.Fatalf("WriteFile(config) error = %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	profile, err := cfg.ProfileFor(cmd.String())
	if err != nil {
		t.Fatalf("ProfileFor() error = %v", err)
	}

	model := models.NewList(models.Deps{
		Cmd:         cmd,
		Profile:     profile,
		Runner:      command.OSRunner{},
		Handoff:     ui.ExecHandoff{},
		LinesToSkip: profile.LinesToSkip,
		Workspace:   workspace.New(dir),
	})
	defer model.Close()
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

	out := newSmokeOutput(master)
	wait := func(offset int, want string) string {
		t.Helper()
		s, err := out.waitForSince(offset, want, 15*time.Second)
		if err != nil {
			select {
			case <-programDone:
				t.Fatalf("waiting for %q: %v (program exited early, error = %v); PTY output: %q", want, err, programErr, s)
			default:
				t.Fatalf("waiting for %q: %v; PTY output: %q", want, err, s)
			}
		}
		return s
	}

	// The initial Registered-command refresh renders its Rows.
	wait(0, "row-00")

	// ? opens the Help overlay with the settled footer; the help overflows
	// the short terminal, so the scroll hint appears.
	off := out.offset()
	if _, err := master.Write([]byte("?")); err != nil {
		t.Fatalf("master.Write(?) error = %v", err)
	}
	wait(off, "? / esc close • q quit • ctrl+c quit")
	wait(off, "toggle help")
	wait(off, "↑/↓ row • pgup/pgdn page")

	// PgDown scrolls one page per press: two presses reach the clamped last
	// page, where the final bindings become visible.
	off = out.offset()
	if _, err := master.Write([]byte("\x1b[6~")); err != nil {
		t.Fatalf("master.Write(pgdown) error = %v", err)
	}
	wait(off, "label-08")
	off = out.offset()
	if _, err := master.Write([]byte("\x1b[6~")); err != nil {
		t.Fatalf("master.Write(pgdown) error = %v", err)
	}
	wait(off, "label-11")

	// PgUp scrolls back towards the top.
	off = out.offset()
	if _, err := master.Write([]byte("\x1b[5~")); err != nil {
		t.Fatalf("master.Write(pgup) error = %v", err)
	}
	wait(off, "label-00")

	// Esc dismisses the overlay and restores the unchanged List.
	off = out.offset()
	if _, err := master.Write([]byte("\x1b")); err != nil {
		t.Fatalf("master.Write(esc) error = %v", err)
	}
	wait(off, "> row-00")

	// Reopening resets the overlay scroll to the top: the first help row
	// (r refresh) is visible only at scroll offset zero.
	off = out.offset()
	if _, err := master.Write([]byte("?")); err != nil {
		t.Fatalf("master.Write(?) error = %v", err)
	}
	wait(off, "? / esc close")
	wait(off, "refresh")

	// q quits cleanly from the overlay.
	if _, err := master.Write([]byte("q")); err != nil {
		t.Fatalf("master.Write(q) error = %v", err)
	}
	select {
	case <-programDone:
		if programErr != nil {
			t.Errorf("program.Run() error = %v, want clean exit", programErr)
		}
	case <-time.After(15 * time.Second):
		t.Error("program did not exit after q from the overlay")
	}
}
