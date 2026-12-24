package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// starterGolden is the exact v0.1.0 installer starter, quoted here as an
// independent golden for the bytes first-run creation must write.
const starterGolden = `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
`

// validGoldConfig is a minimal valid Global config used by the editor tests.
const validGoldConfig = "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n"

// platformDefaultEditor is the platform default editor name as an independent
// literal per platform: vi on Linux/macOS, notepad on Windows.
func platformDefaultEditor() string {
	if runtime.GOOS == "windows" {
		return "notepad"
	}
	return "vi"
}

// stubTerminal replaces the TTY double for the duration of the test, reporting
// stdin and stdout as terminals per the arguments.
func stubTerminal(t *testing.T, stdin, stdout bool) {
	t.Helper()

	original := isTerminal
	t.Cleanup(func() { isTerminal = original })
	isTerminal = func(f *os.File) bool {
		switch f {
		case os.Stdin:
			return stdin
		case os.Stdout:
			return stdout
		}
		return false
	}
}

// forbidTerminal points the TTY double at a spy that fails the test when
// called, pinning that a code path never checks for a terminal.
func forbidTerminal(t *testing.T) {
	t.Helper()

	original := isTerminal
	t.Cleanup(func() { isTerminal = original })
	isTerminal = func(f *os.File) bool {
		t.Error("isTerminal called, want no TTY check")
		return false
	}
}

// editorRecorder records every editorExec call's exact argv.
type editorRecorder struct {
	calls [][]string
}

// stubEditor replaces the editor-exec double for the duration of the test.
// The fake receives the exact argv — the editor fields plus the Config path
// as the final argument — and its return value becomes the editor's result;
// a nil fake means the editor exits 0 without touching the file.
func stubEditor(t *testing.T, fake func(argv []string) error) *editorRecorder {
	t.Helper()

	rec := &editorRecorder{}
	original := editorExec
	t.Cleanup(func() { editorExec = original })
	editorExec = func(argv []string) error {
		rec.calls = append(rec.calls, append([]string(nil), argv...))
		if fake != nil {
			return fake(argv)
		}
		return nil
	}
	return rec
}

// forbidEditor points the editor-exec double at a spy that fails the test
// when called, pinning that a code path never launches an editor.
func forbidEditor(t *testing.T) {
	t.Helper()

	original := editorExec
	t.Cleanup(func() { editorExec = original })
	editorExec = func(argv []string) error {
		t.Errorf("editorExec called with %q, want no editor launch", argv)
		return errors.New("forbidden")
	}
}

// stubPath installs executable stub files named names into a fresh directory
// and points PATH at it, so pre-flight lookups succeed for exactly those
// editor names and fail for everything else.
func stubPath(t *testing.T, names ...string) {
	t.Helper()

	dir := t.TempDir()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatalf("writing editor stub %q: %v", name, err)
		}
	}
	t.Setenv("PATH", dir)
}

// setupEdit points Config discovery at a temp directory holding a valid
// Global config and stubs both standard streams as terminals; it returns the
// directory.
func setupEdit(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	writeGlobalConfig(t, dir, validGoldConfig)
	stubTerminal(t, true, true)
	return dir
}

func TestRunConfigEditFirstRunCreatesStarterAndOpensEditor(t *testing.T) {
	dir := t.TempDir()
	stubDiscovery(t, dir, nil)
	stubTerminal(t, true, true)
	stubPath(t, platformDefaultEditor())
	rec := stubEditor(t, nil)

	output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
	if err != nil {
		t.Fatalf("run() error = %v, want silent success", err)
	}
	if output != "" {
		t.Errorf("run() printed %q, want zero stdout on success", output)
	}

	// Parent directories are created and the Starter config is written
	// byte-identical to the v0.1.0 installer starter.
	path := filepath.Join(dir, "lazycli", "config.yml")
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading created config: %v", err)
	}
	if string(contents) != starterGolden {
		t.Errorf("created config = %q, want the byte-identical starter %q", contents, starterGolden)
	}

	// The editor received the platform default with the Config path appended
	// as the final argument, exactly once.
	if len(rec.calls) != 1 {
		t.Fatalf("editor calls = %d, want exactly 1", len(rec.calls))
	}
	wantArgv := []string{platformDefaultEditor(), path}
	if strings.Join(rec.calls[0], " ") != strings.Join(wantArgv, " ") {
		t.Errorf("editor argv = %q, want %q", rec.calls[0], wantArgv)
	}
}

func TestRunConfigEditExistingConfigIsNeverOverwritten(t *testing.T) {
	dir := setupEdit(t)
	stubPath(t, platformDefaultEditor())
	custom := "# my hand-written config\n" + validGoldConfig
	path := writeGlobalConfig(t, dir, custom)
	rec := stubEditor(t, nil)

	output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
	if err != nil {
		t.Fatalf("run() error = %v, want silent success", err)
	}
	if output != "" {
		t.Errorf("run() printed %q, want zero stdout", output)
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading config: %v", err)
	}
	if string(contents) != custom {
		t.Errorf("config = %q, want the existing file left byte-identical %q", contents, custom)
	}
	if len(rec.calls) != 1 || rec.calls[0][len(rec.calls[0])-1] != path {
		t.Errorf("editor calls = %q, want one call with the Config path last", rec.calls)
	}
}

func TestRunConfigEditEditorSelectionOrder(t *testing.T) {
	cases := []struct {
		name      string
		env       map[string]string
		stubNames []string
		wantName  string
	}{
		{"VISUAL wins over EDITOR", map[string]string{"VISUAL": "vised", "EDITOR": "eded"}, []string{"vised", "eded"}, "vised"},
		{"empty VISUAL falls through to EDITOR", map[string]string{"VISUAL": "", "EDITOR": "eded"}, []string{"eded"}, "eded"},
		{"whitespace VISUAL falls through to EDITOR", map[string]string{"VISUAL": "   ", "EDITOR": "eded"}, []string{"eded"}, "eded"},
		{"unset env falls through to platform default", nil, []string{platformDefaultEditor()}, platformDefaultEditor()},
		{"whitespace EDITOR falls through to platform default", map[string]string{"EDITOR": "\t\n"}, []string{platformDefaultEditor()}, platformDefaultEditor()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, tc.env)
			writeGlobalConfig(t, dir, validGoldConfig)
			stubTerminal(t, true, true)
			stubPath(t, tc.stubNames...)
			rec := stubEditor(t, nil)

			if _, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) }); err != nil {
				t.Fatalf("run() error = %v, want silent success", err)
			}
			if len(rec.calls) != 1 {
				t.Fatalf("editor calls = %d, want exactly 1", len(rec.calls))
			}
			if got := rec.calls[0][0]; got != tc.wantName {
				t.Errorf("editor argv[0] = %q, want %q", got, tc.wantName)
			}
		})
	}
}

func TestRunConfigEditEditorValueSplitsOnWhitespace(t *testing.T) {
	cases := []struct {
		name     string
		value    string
		wantArgv []string
	}{
		{"arguments become direct argv", "code --wait", []string{"code", "--wait"}},
		{"no quote handling", `code --wait "foo bar"`, []string{"code", "--wait", `"foo`, `bar"`}},
		{"tabs and repeated spaces split", "code\t--wait  -n", []string{"code", "--wait", "-n"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, map[string]string{"EDITOR": tc.value})
			path := writeGlobalConfig(t, dir, validGoldConfig)
			stubTerminal(t, true, true)
			stubPath(t, "code")
			rec := stubEditor(t, nil)

			if _, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) }); err != nil {
				t.Fatalf("run() error = %v, want silent success", err)
			}
			want := append(append([]string(nil), tc.wantArgv...), path)
			if len(rec.calls) != 1 || strings.Join(rec.calls[0], " ") != strings.Join(want, " ") {
				t.Errorf("editor argv = %q, want %q (Config path appended last)", rec.calls, want)
			}
		})
	}
}

func TestRunConfigEditPreflightMissingEnvEditor(t *testing.T) {
	dir := t.TempDir()
	stubDiscovery(t, dir, map[string]string{"VISUAL": "no-such-editor-xyz"})
	stubTerminal(t, true, true)
	stubPath(t) // empty PATH: nothing resolves
	forbidEditor(t)

	expectRunError(t, []string{"config", "edit"}, `editor "no-such-editor-xyz" not found on PATH`)

	// Order of operations: first-run creation happens before the pre-flight,
	// so the Starter config exists even though the editor never launched.
	path := filepath.Join(dir, "lazycli", "config.yml")
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading created config: %v", err)
	}
	if string(contents) != starterGolden {
		t.Errorf("created config = %q, want the starter bytes", contents)
	}
}

func TestRunConfigEditPreflightNamesExecutableNotArguments(t *testing.T) {
	// With EDITOR="code --wait", the missing name reported is the executable.
	dir := t.TempDir()
	stubDiscovery(t, dir, map[string]string{"EDITOR": "code --wait"})
	writeGlobalConfig(t, dir, validGoldConfig)
	stubTerminal(t, true, true)
	stubPath(t) // empty PATH: code does not resolve
	forbidEditor(t)

	expectRunError(t, []string{"config", "edit"}, `editor "code" not found on PATH`)
}

func TestRunConfigEditPreflightMissingPlatformDefault(t *testing.T) {
	setupEdit(t)
	stubPath(t) // empty PATH: the platform default does not resolve
	forbidEditor(t)

	expectRunError(t, []string{"config", "edit"}, "no editor found: set $VISUAL or $EDITOR")
}

func TestRunConfigEditPathResolutionErrorPropagates(t *testing.T) {
	// Path resolution happens after the TTY check and before creation,
	// pre-flight, and launch.
	stubTerminal(t, true, true)
	forbidEditor(t)

	originalDir, originalGetenv := userConfigDir, getenv
	t.Cleanup(func() { userConfigDir, getenv = originalDir, originalGetenv })
	userConfigDir = func() (string, error) { return "", errors.New("no home directory") }
	getenv = func(string) string { return "" }

	output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
	if err == nil || !strings.Contains(err.Error(), "no home directory") {
		t.Errorf("run() error = %v, want the path resolution failure", err)
	}
	if output != "" {
		t.Errorf("run() printed %q, want zero stdout", output)
	}
}

func TestRunConfigEditCreationFailureSkipsEditor(t *testing.T) {
	// LAZYCLI_CONFIG names a path whose parent element is a regular file, so
	// parent directory creation fails.
	invocationDir := t.TempDir()
	t.Chdir(invocationDir)
	if err := os.WriteFile(filepath.Join(invocationDir, "blocker"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	stubDiscovery(t, t.TempDir(), map[string]string{"LAZYCLI_CONFIG": "blocker/config.yml"})
	stubTerminal(t, true, true)
	stubPath(t, platformDefaultEditor())
	forbidEditor(t)

	output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
	if err == nil {
		t.Fatal("run() error = nil, want the creation failure")
	}
	if want := `create config "blocker/config.yml": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("run() error = %q, want prefix %q", err, want)
	}
	if output != "" {
		t.Errorf("run() printed %q, want zero stdout", output)
	}
}

func TestRunConfigEditEditorExitStatuses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("substitute processes use POSIX sh")
	}

	// realEditorExec runs real substitute processes through the production
	// exec path, so the errors are genuine os/exec results.
	realEditorExec := editorExec

	// The substitute uses the absolute /bin/sh so it resolves even though
	// stubPath restricts PATH to the editor stubs.
	cases := []struct {
		name       string
		substitute []string
		want       string
	}{
		{"non-zero exit", []string{"/bin/sh", "-c", "exit 3"}, `editor "stubed": exit status 3`},
		{"signal death", []string{"/bin/sh", "-c", "kill -TERM $$"}, `editor "stubed": signal: terminated`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stubDiscovery(t, dir, map[string]string{"VISUAL": "stubed"})
			// An invalid existing Config pins that a non-zero editor exit
			// skips post-edit validation entirely.
			path := writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    bogus: 1\n")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			stubTerminal(t, true, true)
			stubPath(t, "stubed")
			stubEditor(t, func(argv []string) error { return realEditorExec(tc.substitute) })

			expectRunError(t, []string{"config", "edit"}, tc.want)

			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Errorf("config changed to %q, want it left byte-identical", after)
			}
		})
	}
}

func TestRunConfigEditLaunchFailureAfterPreflight(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("substitute processes use POSIX paths")
	}

	realEditorExec := editorExec

	dir := t.TempDir()
	stubDiscovery(t, dir, map[string]string{"VISUAL": "stubed"})
	writeGlobalConfig(t, dir, validGoldConfig)
	stubTerminal(t, true, true)
	stubPath(t, "stubed") // pre-flight resolves; the launch itself fails
	stubEditor(t, func(argv []string) error {
		return realEditorExec([]string{"/nonexistent/editor-xyz"})
	})

	output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
	if err == nil {
		t.Fatal("run() error = nil, want the launch failure")
	}
	if want := `editor "stubed": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("run() error = %q, want prefix %q", err, want)
	}
	if !strings.Contains(err.Error(), "no such file or directory") {
		t.Errorf("run() error = %q, want the launch reason", err)
	}
	if output != "" {
		t.Errorf("run() printed %q, want zero stdout", output)
	}
}

func TestRunConfigEditPostEditValidation(t *testing.T) {
	t.Run("valid edit succeeds silently", func(t *testing.T) {
		setupEdit(t)
		stubPath(t, platformDefaultEditor())
		edited := "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n      - ls -a\n"
		rec := stubEditor(t, func(argv []string) error {
			return os.WriteFile(argv[len(argv)-1], []byte(edited), 0o600)
		})

		output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
		if err != nil {
			t.Fatalf("run() error = %v, want silent success", err)
		}
		if output != "" {
			t.Errorf("run() printed %q, want zero stdout", output)
		}
		if len(rec.calls) != 1 {
			t.Errorf("editor calls = %d, want exactly 1", len(rec.calls))
		}
	})

	t.Run("empty edit is a valid zero Config", func(t *testing.T) {
		setupEdit(t)
		stubPath(t, platformDefaultEditor())
		stubEditor(t, func(argv []string) error {
			return os.WriteFile(argv[len(argv)-1], nil, 0o600)
		})

		output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
		if err != nil {
			t.Fatalf("run() error = %v, want silent success for an empty Config", err)
		}
		if output != "" {
			t.Errorf("run() printed %q, want zero stdout", output)
		}
	})

	t.Run("invalid edit fails and leaves the file as edited", func(t *testing.T) {
		dir := setupEdit(t)
		path := filepath.Join(dir, "lazycli", "config.yml")
		stubPath(t, platformDefaultEditor())
		edited := "profiles:\n  - name: ls\n    bogus: 1\n"
		rec := stubEditor(t, func(argv []string) error {
			return os.WriteFile(argv[len(argv)-1], []byte(edited), 0o600)
		})

		output, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) })
		if err == nil {
			t.Fatal("run() error = nil, want the post-edit parse error")
		}
		if want := `parse config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("run() error = %q, want prefix %q", err, want)
		}
		if output != "" {
			t.Errorf("run() printed %q, want zero stdout", output)
		}
		// The file stays exactly as edited and the editor is not reopened.
		contents, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(contents) != edited {
			t.Errorf("config = %q, want the file left exactly as edited %q", contents, edited)
		}
		if len(rec.calls) != 1 {
			t.Errorf("editor calls = %d, want exactly 1 (no automatic reopen)", len(rec.calls))
		}
	})
}

func TestRunConfigEditEnvOverrideTarget(t *testing.T) {
	t.Run("absolute override is created there", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "custom.yml")
		stubDiscovery(t, t.TempDir(), map[string]string{"LAZYCLI_CONFIG": target})
		stubTerminal(t, true, true)
		stubPath(t, platformDefaultEditor())
		rec := stubEditor(t, nil)

		if _, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) }); err != nil {
			t.Fatalf("run() error = %v, want silent success", err)
		}
		contents, err := os.ReadFile(target)
		if err != nil {
			t.Fatalf("reading override config: %v", err)
		}
		if string(contents) != starterGolden {
			t.Errorf("created config = %q, want the starter bytes", contents)
		}
		if len(rec.calls) != 1 || rec.calls[0][len(rec.calls[0])-1] != target {
			t.Errorf("editor calls = %q, want one call with %q last", rec.calls, target)
		}
	})

	t.Run("relative override resolves against the invocation directory", func(t *testing.T) {
		invocationDir := t.TempDir()
		t.Chdir(invocationDir)
		stubDiscovery(t, t.TempDir(), map[string]string{"LAZYCLI_CONFIG": "configs/custom.yml"})
		stubTerminal(t, true, true)
		stubPath(t, platformDefaultEditor())
		rec := stubEditor(t, nil)

		if _, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) }); err != nil {
			t.Fatalf("run() error = %v, want silent success", err)
		}
		// The file is created under the invocation directory...
		contents, err := os.ReadFile(filepath.Join(invocationDir, "configs", "custom.yml"))
		if err != nil {
			t.Fatalf("reading override config: %v", err)
		}
		if string(contents) != starterGolden {
			t.Errorf("created config = %q, want the starter bytes", contents)
		}
		// ...while the editor receives the value verbatim, as ticket 09
		// resolution keeps it.
		if len(rec.calls) != 1 || rec.calls[0][len(rec.calls[0])-1] != "configs/custom.yml" {
			t.Errorf("editor calls = %q, want one call with the verbatim value last", rec.calls)
		}
	})

	t.Run("empty override is unset and the default path is used", func(t *testing.T) {
		dir := t.TempDir()
		stubDiscovery(t, dir, map[string]string{"LAZYCLI_CONFIG": "   "})
		stubTerminal(t, true, true)
		stubPath(t, platformDefaultEditor())
		rec := stubEditor(t, nil)

		if _, err := captureStdout(t, func() error { return run([]string{"config", "edit"}) }); err != nil {
			t.Fatalf("run() error = %v, want silent success", err)
		}
		wantPath := filepath.Join(dir, "lazycli", "config.yml")
		if len(rec.calls) != 1 || rec.calls[0][len(rec.calls[0])-1] != wantPath {
			t.Errorf("editor calls = %q, want one call with the default path %q last", rec.calls, wantPath)
		}
	})
}
