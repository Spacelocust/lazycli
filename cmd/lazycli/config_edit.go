package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mattn/go-isatty"

	"github.com/Spacelocust/lazycli/internal/config"
)

// Injectable doubles behind the run(args) seam for the config edit handler.
// Tests replace them to control terminal detection and editor execution
// without touching real process state; production keeps the os defaults.
// The run(args) signature stays stable.
var (
	// isTerminal reports whether f is a terminal. stdin and stdout must both
	// be terminals before config edit creates files or launches an editor.
	isTerminal = func(f *os.File) bool {
		return isatty.IsTerminal(f.Fd())
	}
	// editorExec launches the editor as a plain subprocess with inherited
	// stdin/stdout/stderr and waits for it to exit. The editor owns the
	// terminal while it runs: no alt screen, no termios save/restore.
	editorExec = func(argv []string) error {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
)

// runConfig dispatches the config management namespace. The only exact form
// is the two-token "config edit"; a missing or unknown second token and any
// extra arguments are syntax errors before TTY or Config access.
func runConfig(args []string) error {
	if len(args) == 0 || args[0] != "edit" {
		return errors.New(`expected "config edit"`)
	}
	if len(args) > 1 {
		return errors.New(`"config edit" accepts no arguments`)
	}
	return runConfigEdit()
}

// runConfigEdit opens the Global config in the user's editor, creating it
// with the Starter config on first run, and validates the result when the
// editor exits. Order of operations: TTY check → path resolution → first-run
// creation → editor pre-flight → launch → wait → validate.
func runConfigEdit() error {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return errors.New("config edit requires a terminal")
	}

	path, err := config.ResolvePath(getenv, userConfigDir)
	if err != nil {
		return err
	}

	if err := createStarterConfig(path); err != nil {
		return err
	}

	argv, fromEnv := editorArgv()
	if _, err := exec.LookPath(argv[0]); err != nil {
		if fromEnv {
			return fmt.Errorf("editor %q not found on PATH", argv[0])
		}
		return errors.New("no editor found: set $VISUAL or $EDITOR")
	}

	if err := editorExec(append(argv, path)); err != nil {
		return fmt.Errorf("editor %q: %w", argv[0], err)
	}

	// The editor exited 0: validate once with the existing strict loader. An
	// invalid file stays on disk exactly as edited — no revert, no automatic
	// reopen. Valid, including empty, is a silent success.
	_, err = config.Load(path)
	return err
}

// editorArgv selects the editor: $VISUAL, then $EDITOR, then the platform
// default. Empty or whitespace-only values fall through; a set value splits
// on whitespace into direct argv — no shell, no quote handling. fromEnv
// reports whether the selection came from the environment.
func editorArgv() (argv []string, fromEnv bool) {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if value := getenv(name); strings.TrimSpace(value) != "" {
			return strings.Fields(value), true
		}
	}
	return []string{platformEditor()}, false
}

// platformEditor is the platform default editor: notepad on Windows, vi on
// Linux and macOS.
func platformEditor() string {
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "vi"
}

// createStarterConfig writes the Starter config at path on first run: parent
// directories are created (0755 & umask) and the file is written
// create-exclusive (0666 & umask), so an existing Config is never
// overwritten. Any creation failure — including a raced file appearance —
// is reported and the editor is never launched.
func createStarterConfig(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("create config %q: %w", path, err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config %q: %w", path, err)
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o666)
	if err != nil {
		return fmt.Errorf("create config %q: %w", path, err)
	}
	if _, err := file.WriteString(config.Starter); err != nil {
		_ = file.Close()
		return fmt.Errorf("create config %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("create config %q: %w", path, err)
	}
	return nil
}
