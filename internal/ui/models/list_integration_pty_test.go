//go:build linux

package models_test

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

// This file is the ticket-16 integration smoke: it drives the real TUI in a
// pseudo-terminal with the real config loader, OS Runner, production Handoff,
// and logical Workspace, and proves the vertical slices work together:
// confirmation, Help overlay dismissal and scrolling, refresh failure, the
// interactive handoff, Move refresh behavior, and quit cleanup. Every command
// it executes is a helper mode of this test binary; no destructive real
// delete or open command is ever run.

// smokeTUI is one running TUI on a pseudo-terminal.
type smokeTUI struct {
	master  *os.File
	out     *smokeOutput
	done    chan struct{}
	err     error
	program *tea.Program
	model   *models.List
}

// startSmokeTUI loads the given Profile bindings from a written config.yml,
// builds the List with the production adapters rooted at dir, and starts the
// Bubble Tea program on a cols x rows pseudo-terminal.
func startSmokeTUI(t *testing.T, cols, rows int, dir string, registered command.Cmd, bindingsYAML string) *smokeTUI {
	t.Helper()
	master, slave := openSmokePTY(t, cols, rows)

	configYAML := fmt.Sprintf("profiles:\n  - name: ls\n    registered_commands:\n      - %q\n    key_bindings:\n%s", registered.String(), bindingsYAML)
	configPath := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(configPath, []byte(configYAML), 0o600); err != nil {
		t.Fatalf("WriteFile(config) error = %v", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	profile, err := cfg.ProfileFor(registered.String())
	if err != nil {
		t.Fatalf("ProfileFor() error = %v", err)
	}

	model := models.NewList(models.Deps{
		Cmd:         registered,
		Profile:     profile,
		Runner:      command.OSRunner{},
		Handoff:     ui.ExecHandoff{},
		LinesToSkip: profile.LinesToSkip,
		Workspace:   workspace.New(dir),
	})
	s := &smokeTUI{master: master, done: make(chan struct{}), model: model}
	s.program = tea.NewProgram(model, tea.WithInput(slave), tea.WithOutput(slave))
	go func() {
		_, err := s.program.Run()
		s.err = err
		close(s.done)
	}()
	t.Cleanup(func() {
		model.Close()
		s.program.Kill()
		select {
		case <-s.done:
		case <-time.After(5 * time.Second):
		}
	})
	s.out = newSmokeOutput(master)
	return s
}

// wait blocks until the PTY output accumulated after offset contains want.
func (s *smokeTUI) wait(t *testing.T, offset int, want string) {
	t.Helper()
	str, err := s.out.waitForSince(offset, want, 15*time.Second)
	if err != nil {
		select {
		case <-s.done:
			t.Fatalf("waiting for %q: %v (program exited early, error = %v); PTY output: %q", want, err, s.err, str)
		default:
			t.Fatalf("waiting for %q: %v; PTY output: %q", want, err, str)
		}
	}
}

// press writes raw key bytes to the pseudo-terminal master.
func (s *smokeTUI) press(t *testing.T, keys string) {
	t.Helper()
	if _, err := s.master.Write([]byte(keys)); err != nil {
		t.Fatalf("master.Write(%q) error = %v", keys, err)
	}
}

func (s *smokeTUI) offset() int { return s.out.offset() }

// running reports whether the program is still up.
func (s *smokeTUI) running() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}

// expectExit waits for a clean program exit.
func (s *smokeTUI) expectExit(t *testing.T) {
	t.Helper()
	select {
	case <-s.done:
		if s.err != nil {
			t.Errorf("program.Run() error = %v, want clean exit", s.err)
		}
	case <-time.After(15 * time.Second):
		t.Error("program did not exit")
	}
}

// smokeHelperCmd builds the direct-argv command that invokes this test binary
// in one helper mode.
func smokeHelperCmd(t *testing.T, mode string, args ...string) command.Cmd {
	t.Helper()
	argv := append([]string{os.Args[0], "-test.run=TestIntegrationSmokeHelperProcess", "lazycli-integration-smoke", mode}, args...)
	cmd, err := command.New(argv...)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return cmd
}

func readSmokeCounter(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(counter) error = %v", err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatalf("Atoi(counter) error = %v", err)
	}
	return n
}

// waitForSmokeCounter blocks until the helper recorded want refreshes,
// polling like waitForSmokeRefreshes but without the directory log. Screen
// redraws can precede the asynchronous post-action refresh, so assertions on
// the counter must poll instead of reading immediately (under -race the
// immediate read reliably wins the race and sees one refresh too few).
func waitForSmokeCounter(t *testing.T, path string, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n == want {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d recorded refreshes (counter %q)", want, b)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func readSmokeLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// TestListIntegrationPTYSmokeConfirmation drives confirmation end to end: d
// opens the centered modal over the frozen Row and Plan, q is ignored while
// confirmation is pending, n cancels with no operation and no refresh, and
// d then y executes exactly the frozen Plan and causes exactly one refresh.
func TestListIntegrationPTYSmokeConfirmation(t *testing.T) {
	dir := t.TempDir()
	outFile := filepath.Join(dir, "argv.txt")
	counterFile := filepath.Join(dir, "count")
	registered := smokeHelperCmd(t, "countlines", counterFile)
	action := smokeHelperCmd(t, "mark", outFile)
	bindings := fmt.Sprintf("      - key: d\n        label: delete\n        command: %s $0\n        confirm: true\n", action.String())
	// The prepared command line is long and the modal centers shorter lines
	// within its box, so the smoke uses a wide terminal to keep the frozen
	// Row and the instructions visible.
	s := startSmokeTUI(t, 160, 30, dir, registered, bindings)

	// The initial Registered-command refresh renders its Rows.
	s.wait(t, 0, "alpha")
	if got := readSmokeCounter(t, counterFile); got != 1 {
		t.Fatalf("refresh count = %d, want 1 after the initial refresh", got)
	}

	// d opens the confirmation modal for the frozen Row and Plan.
	off := s.offset()
	s.press(t, "d")
	s.wait(t, off, "Confirm action")
	s.wait(t, off, "Row: alpha")
	s.wait(t, off, "y/enter confirm")

	// q is ignored while confirmation is pending.
	s.press(t, "q")
	time.Sleep(400 * time.Millisecond)
	if !s.running() {
		t.Fatal("program exited after q during confirmation, want q ignored")
	}

	// n cancels: no operation and no refresh run.
	off = s.offset()
	s.press(t, "n")
	s.wait(t, off, "> alpha")
	if _, err := os.Stat(outFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("action output file exists after cancellation, want no operation executed")
	}
	if got := readSmokeCounter(t, counterFile); got != 1 {
		t.Errorf("refresh count = %d after cancellation, want 1 (no refresh)", got)
	}

	// d then y executes exactly the frozen Plan and causes exactly one refresh.
	off = s.offset()
	s.press(t, "d")
	s.wait(t, off, "Confirm action")
	off = s.offset()
	s.press(t, "y")
	s.wait(t, off, "alpha")
	// The post-action refresh runs only after the action completes, so the
	// counter reaching 2 proves the confirmed action finished and its output
	// file is fully written; reading either before that poll races the child.
	waitForSmokeCounter(t, counterFile, 2)
	content, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("ReadFile(action output) error = %v, want the confirmed action to run", err)
	}
	if got := string(content); got != "alpha" {
		t.Errorf("action argv record = %q, want %q", got, "alpha")
	}
	if got := readSmokeCounter(t, counterFile); got != 2 {
		t.Errorf("refresh count = %d, want exactly 2 (initial + one post-action refresh)", got)
	}

	// q quits cleanly from idle.
	s.press(t, "q")
	s.expectExit(t)
}

// TestListIntegrationPTYSmokeHelpDismissalAndScroll drives the Help overlay:
// ? opens it, the overflowing help shows the scroll hint, pgdown scrolls a
// page, ? and esc dismiss it back to the unchanged List, and opening and
// closing help runs no action and no refresh.
func TestListIntegrationPTYSmokeHelpDismissalAndScroll(t *testing.T) {
	dir := t.TempDir()
	counterFile := filepath.Join(dir, "count")
	registered := smokeHelperCmd(t, "countlines", counterFile)
	var bindings strings.Builder
	for i, key := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "x", "y"} {
		fmt.Fprintf(&bindings, "      - key: %s\n        label: label-%02d\n        command: echo cmd-%02d $0\n", key, i, i)
	}
	s := startSmokeTUI(t, 70, 10, dir, registered, bindings.String())

	s.wait(t, 0, "alpha")

	// ? opens the Help overlay; the overflowing help shows the scroll hint.
	off := s.offset()
	s.press(t, "?")
	s.wait(t, off, "? / esc close • q quit • ctrl+c quit")
	s.wait(t, off, "toggle help")
	s.wait(t, off, "↑/↓ row • pgup/pgdn page")

	// pgdown scrolls one visible page into the overflowing help.
	off = s.offset()
	s.press(t, "\x1b[6~")
	s.wait(t, off, "label-08")

	// ? dismisses the overlay and restores the unchanged List.
	off = s.offset()
	s.press(t, "?")
	s.wait(t, off, "> alpha")

	// esc also dismisses.
	off = s.offset()
	s.press(t, "?")
	s.wait(t, off, "? / esc close")
	off = s.offset()
	s.press(t, "\x1b")
	s.wait(t, off, "> alpha")

	// Opening and closing help ran no action and no refresh.
	if got := readSmokeCounter(t, counterFile); got != 1 {
		t.Errorf("refresh count = %d, want 1 (help opens and closes no refresh)", got)
	}

	s.press(t, "q")
	s.expectExit(t)
}

// TestListIntegrationPTYSmokeRefreshFailure drives a failed Registered-command
// refresh: the distinct refresh error banner appears, and r retries the
// refresh only, which then succeeds and renders the Rows.
func TestListIntegrationPTYSmokeRefreshFailure(t *testing.T) {
	dir := t.TempDir()
	stateFile := filepath.Join(dir, "state")
	registered := smokeHelperCmd(t, "flaky", stateFile)
	bindings := "      - key: d\n        label: delete\n        command: echo never $0\n"
	s := startSmokeTUI(t, 80, 24, dir, registered, bindings)

	// The first refresh fails: the distinct refresh error text appears.
	s.wait(t, 0, "refresh boom")
	s.wait(t, 0, "Press r to retry")

	// r retries the refresh only: the second attempt succeeds.
	off := s.offset()
	s.press(t, "r")
	s.wait(t, off, "alpha")

	s.press(t, "q")
	s.expectExit(t)
}

// TestListIntegrationPTYSmokeInteractiveHandoff drives an Interactive action:
// o yields the terminal to the child, a line typed on the terminal reaches the
// child, and the child's exit causes exactly one refresh after restoration.
func TestListIntegrationPTYSmokeInteractiveHandoff(t *testing.T) {
	dir := t.TempDir()
	outFile := filepath.Join(dir, "interactive.txt")
	counterFile := filepath.Join(dir, "count")
	registered := smokeHelperCmd(t, "countlines", counterFile)
	action := smokeHelperCmd(t, "interactive", outFile)
	bindings := fmt.Sprintf("      - key: o\n        label: open\n        command: %s $0\n        interactive: true\n", action.String())
	s := startSmokeTUI(t, 80, 24, dir, registered, bindings)

	s.wait(t, 0, "alpha")

	// o hands the terminal to the interactive child, which owns input.
	off := s.offset()
	s.press(t, "o")
	s.wait(t, off, "child-ready")

	// A line typed on the terminal reaches the child through the handoff.
	if _, err := s.master.Write([]byte("hello\n")); err != nil {
		t.Fatalf("master.Write(hello) error = %v", err)
	}

	// The child exits, the terminal is restored, and completion causes exactly
	// one refresh that renders the Rows again.
	off = s.offset()
	s.wait(t, off, "alpha")
	// Completion causes the refresh only after the child exits, so polling the
	// counter first guarantees the child's output file is fully written.
	waitForSmokeCounter(t, counterFile, 2)
	content, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("ReadFile(interactive output) error = %v, want the child to record its input and argv", err)
	}
	if got := string(content); !strings.Contains(got, "saw:hello") || !strings.Contains(got, "alpha") {
		t.Errorf("interactive child record = %q, want the typed line and the captured Row", got)
	}
	if got := readSmokeCounter(t, counterFile); got != 2 {
		t.Errorf("refresh count = %d, want exactly 2 (initial + one post-handoff refresh)", got)
	}

	s.press(t, "q")
	s.expectExit(t)
}

// TestListIntegrationPTYSmokeMoveRefresh drives a Move: u on the selected Row
// changes the logical Workspace, exactly one refresh runs in the new directory,
// and the process-global directory never changes.
func TestListIntegrationPTYSmokeMoveRefresh(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	counterFile := filepath.Join(dir, "count")
	wdFile := filepath.Join(dir, "wd")
	registered := smokeHelperCmd(t, "pwdlines", counterFile, wdFile)
	bindings := "      - key: u\n        label: move\n        command: cd $0\n"
	before, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	s := startSmokeTUI(t, 80, 24, dir, registered, bindings)

	s.wait(t, 0, "alpha")

	// Navigate to the "sub" Row and Move into it.
	off := s.offset()
	s.press(t, "\x1b[B")
	s.wait(t, off, "> sub")
	s.press(t, "u")

	// The renderer only writes changed lines and the post-Move view is
	// identical to the pre-Move one, so the smoke proves the Move through the
	// helper's recorded refreshes: exactly one refresh ran, in the new
	// Workspace directory.
	waitForSmokeRefreshes(t, counterFile, wdFile, 2)
	if got := readSmokeCounter(t, counterFile); got != 2 {
		t.Errorf("refresh count = %d, want exactly 2 (initial + one post-Move refresh)", got)
	}
	wdLines := readSmokeLines(t, wdFile)
	wantRoot, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	wantSub, err := filepath.EvalSymlinks(filepath.Join(dir, "sub"))
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	if len(wdLines) != 2 || wdLines[0] != wantRoot || wdLines[1] != wantSub {
		t.Errorf("refresh directories = %q, want [%q %q]", wdLines, wantRoot, wantSub)
	}

	// The Move never changed the process-global directory.
	after, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd() error = %v", err)
	}
	if after != before {
		t.Errorf("process directory changed from %q to %q, want no process-wide chdir", before, after)
	}

	s.press(t, "q")
	s.expectExit(t)
}

// TestListIntegrationPTYSmokeQuitCleanup drives quit cleanup: q during a
// blocking background action cancels the child and quits, and the child is
// terminated and reaped rather than leaked.
func TestListIntegrationPTYSmokeQuitCleanup(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	registered := smokeHelperCmd(t, "lines")
	action := smokeHelperCmd(t, "block", pidFile)
	bindings := fmt.Sprintf("      - key: d\n        label: delete\n        command: %s $0\n", action.String())
	s := startSmokeTUI(t, 80, 24, dir, registered, bindings)

	s.wait(t, 0, "alpha")

	// d starts a background action whose child blocks.
	s.press(t, "d")
	pid := waitForSmokePid(t, pidFile)

	// q cancels the background child and quits.
	s.press(t, "q")
	s.expectExit(t)

	// The background child is terminated and reaped, not leaked.
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := unix.Kill(pid, 0)
		if errors.Is(err, unix.ESRCH) {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("kill(pid, 0) error = %v, want ESRCH: quitting must terminate the background child", err)
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// waitForSmokeRefreshes blocks until the helper recorded want refreshes (the
// counter reached want and the directory log has want lines).
func waitForSmokeRefreshes(t *testing.T, counterFile, wdFile string, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		counter, counterErr := os.ReadFile(counterFile)
		wd, wdErr := os.ReadFile(wdFile)
		if counterErr == nil && wdErr == nil {
			n, err := strconv.Atoi(strings.TrimSpace(string(counter)))
			if err == nil && n == want && len(strings.Split(strings.TrimSpace(string(wd)), "\n")) == want {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d recorded refreshes (counter %q, directories %q)", want, counter, wd)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func waitForSmokePid(t *testing.T, pidFile string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if b, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return pid
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for the background child pid file %s", pidFile)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// TestIntegrationSmokeHelperProcess is the helper entry point for the
// integration PTY smoke tests. The marker keeps direct `go test` runs inert.
func TestIntegrationSmokeHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "lazycli-integration-smoke" || i+1 >= len(os.Args) {
			continue
		}
		mode := os.Args[i+1]
		payload := os.Args[i+2:]
		switch mode {
		case "lines":
			printSmokeRows()
			os.Exit(0)
		case "countlines":
			bumpSmokeCounter(payload[0])
			printSmokeRows()
			os.Exit(0)
		case "pwdlines":
			bumpSmokeCounter(payload[0])
			wd, _ := os.Getwd()
			f, err := os.OpenFile(payload[1], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				os.Exit(2)
			}
			if _, err := fmt.Fprintln(f, wd); err != nil {
				os.Exit(2)
			}
			_ = f.Close()
			printSmokeRows()
			os.Exit(0)
		case "mark":
			if err := os.WriteFile(payload[0], []byte(strings.Join(payload[1:], "\n")), 0o600); err != nil {
				os.Exit(2)
			}
			os.Exit(0)
		case "flaky":
			if _, err := os.Stat(payload[0]); err == nil {
				printSmokeRows()
				os.Exit(0)
			}
			if err := os.WriteFile(payload[0], []byte("failed"), 0o600); err != nil {
				os.Exit(2)
			}
			fmt.Fprintln(os.Stderr, "refresh boom")
			os.Exit(1)
		case "block":
			if err := os.WriteFile(payload[0], []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
				os.Exit(2)
			}
			time.Sleep(60 * time.Second)
			os.Exit(0)
		case "interactive":
			if _, err := fmt.Fprintln(os.Stdout, "child-ready"); err != nil {
				os.Exit(2)
			}
			line, err := bufio.NewReader(os.Stdin).ReadString('\n')
			if err != nil && line == "" {
				os.Exit(2)
			}
			content := "saw:" + strings.TrimRight(line, "\r\n") + "\n" + strings.Join(payload[1:], "\n")
			if err := os.WriteFile(payload[0], []byte(content), 0o600); err != nil {
				os.Exit(2)
			}
			os.Exit(0)
		}
		return
	}
}

func printSmokeRows() {
	fmt.Println("alpha")
	fmt.Println("sub")
	fmt.Println("omega")
}

func bumpSmokeCounter(path string) {
	n := 0
	if b, err := os.ReadFile(path); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	_ = os.WriteFile(path, []byte(strconv.Itoa(n+1)), 0o600)
}
