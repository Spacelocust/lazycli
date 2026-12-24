package config_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
)

// fakeGetenv returns an environment-lookup double backed by env.
func fakeGetenv(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

// fakeUserConfigDir returns a config-dir double reporting dir as the per-OS
// user config directory.
func fakeUserConfigDir(dir string) func() (string, error) {
	return func() (string, error) { return dir, nil }
}

func TestResolvePathDefaultsToOSUserConfigDir(t *testing.T) {
	if filepath.Separator != '/' {
		t.Skip("literal path expectations assume a POSIX test runner; CI runs ubuntu-latest")
	}

	cases := []struct {
		name string
		dir  string
		want string
	}{
		{"linux default", "/home/user/.config", "/home/user/.config/lazycli/config.yml"},
		{"linux XDG_CONFIG_HOME", "/tmp/xdg-config", "/tmp/xdg-config/lazycli/config.yml"},
		{"macOS Application Support", "/Users/user/Library/Application Support", "/Users/user/Library/Application Support/lazycli/config.yml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.ResolvePath(fakeGetenv(nil), fakeUserConfigDir(tc.dir))
			if err != nil {
				t.Fatalf("ResolvePath() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("ResolvePath() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolvePathAppendsConfigPathToWindowsDir(t *testing.T) {
	// The config-dir double simulates os.UserConfigDir on Windows. Separator
	// choice belongs to filepath.Join, so the expectation builds the same
	// way; the pinned behavior is the appended lazycli/config.yml elements.
	dir := `C:\Users\user\AppData\Roaming`
	got, err := config.ResolvePath(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err != nil {
		t.Fatalf("ResolvePath() error = %v", err)
	}
	if want := filepath.Join(dir, "lazycli", "config.yml"); got != want {
		t.Errorf("ResolvePath() = %q, want %q", got, want)
	}
}

func TestResolvePathEnvOverrideWins(t *testing.T) {
	// The config-dir double records any call: a set override must
	// short-circuit before per-OS directory resolution.
	dirCalled := false
	userConfigDir := func() (string, error) {
		dirCalled = true
		return "", errors.New("must not be called")
	}

	got, err := config.ResolvePath(fakeGetenv(map[string]string{"LAZYCLI_CONFIG": "/tmp/custom/config.yml"}), userConfigDir)
	if err != nil {
		t.Fatalf("ResolvePath() error = %v", err)
	}
	if got != "/tmp/custom/config.yml" {
		t.Errorf("ResolvePath() = %q, want %q", got, "/tmp/custom/config.yml")
	}
	if dirCalled {
		t.Error("ResolvePath() called the config-dir double despite the LAZYCLI_CONFIG override")
	}
}

func TestResolvePathEnvOverrideRelativeKeepsValueVerbatim(t *testing.T) {
	// A relative override is returned as given: file access resolves it
	// against the invocation directory (the process working directory, which
	// lazycli never changes), and user-facing messages name the
	// LAZYCLI_CONFIG value per the spec.
	got, err := config.ResolvePath(
		fakeGetenv(map[string]string{"LAZYCLI_CONFIG": "configs/lazycli.yml"}),
		fakeUserConfigDir("/home/user/.config"),
	)
	if err != nil {
		t.Fatalf("ResolvePath() error = %v", err)
	}
	if got != "configs/lazycli.yml" {
		t.Errorf("ResolvePath() = %q, want the verbatim value %q", got, "configs/lazycli.yml")
	}
}

func TestResolvePathEnvEmptyOrWhitespaceIsUnset(t *testing.T) {
	for _, value := range []string{"", " ", "   ", "\t\n"} {
		t.Run(fmt.Sprintf("%q", value), func(t *testing.T) {
			got, err := config.ResolvePath(
				fakeGetenv(map[string]string{"LAZYCLI_CONFIG": value}),
				fakeUserConfigDir("/home/user/.config"),
			)
			if err != nil {
				t.Fatalf("ResolvePath() error = %v", err)
			}
			// The pinned behavior here is the fallback to the default; the
			// joined default path itself is pinned by the literal tests above.
			if want := filepath.Join("/home/user/.config", "lazycli", "config.yml"); got != want {
				t.Errorf("ResolvePath() = %q, want the default %q", got, want)
			}
		})
	}
}

func TestResolvePathUserConfigDirError(t *testing.T) {
	reason := errors.New("neither $XDG_CONFIG_HOME nor $HOME are defined")
	_, err := config.ResolvePath(fakeGetenv(nil), func() (string, error) { return "", reason })
	if err == nil {
		t.Fatal("ResolvePath() error = nil, want the config-dir failure")
	}
	if !errors.Is(err, reason) {
		t.Errorf("ResolvePath() error = %v, want it to wrap the config-dir error", err)
	}
	if !strings.Contains(err.Error(), reason.Error()) {
		t.Errorf("ResolvePath() error = %q, want it to contain %q", err, reason)
	}
}

// writeGlobalConfig writes contents to <dir>/lazycli/config.yml and returns
// the path.
func writeGlobalConfig(t *testing.T, dir, contents string) string {
	t.Helper()

	path := filepath.Join(dir, "lazycli", "config.yml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating Global config directory: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("writing Global config: %v", err)
	}
	return path
}

func TestLoadGlobalMissingFailsWithFirstRunError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lazycli", "config.yml")

	_, err := config.LoadGlobal(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err == nil {
		t.Fatal("LoadGlobal() error = nil, want the missing-config error")
	}
	want := `no config found at ` + path + `; run "lazycli config edit" to create one`
	if err.Error() != want {
		t.Errorf("LoadGlobal() error = %q, want %q", err, want)
	}
}

func TestLoadGlobalMissingEnvOverrideNamesValue(t *testing.T) {
	// The invocation directory holds no matching file, so a relative
	// override cannot resolve to an existing config by accident.
	t.Chdir(t.TempDir())

	cases := []struct {
		name  string
		value string
	}{
		{"absolute", filepath.Join(t.TempDir(), "custom.yml")},
		{"relative", "configs/custom.yml"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.LoadGlobal(
				fakeGetenv(map[string]string{"LAZYCLI_CONFIG": tc.value}),
				fakeUserConfigDir(t.TempDir()),
			)
			if err == nil {
				t.Fatal("LoadGlobal() error = nil, want the missing-config error")
			}
			// The message names the LAZYCLI_CONFIG value verbatim.
			want := `no config found at ` + tc.value + `; run "lazycli config edit" to create one`
			if err.Error() != want {
				t.Errorf("LoadGlobal() error = %q, want %q", err, want)
			}
		})
	}
}

func TestLoadGlobalReadsConfigFromResolvedPath(t *testing.T) {
	dir := t.TempDir()
	writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n")

	cfg, err := config.LoadGlobal(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err != nil {
		t.Fatalf("LoadGlobal() error = %v", err)
	}
	profile, err := cfg.ProfileFor("ls")
	if err != nil {
		t.Fatalf("ProfileFor() error = %v", err)
	}
	if profile.Name != "ls" {
		t.Errorf("ProfileFor() profile = %q, want %q", profile.Name, "ls")
	}
}

func TestLoadGlobalEmptyFileIsZeroConfig(t *testing.T) {
	dir := t.TempDir()
	writeGlobalConfig(t, dir, "")

	cfg, err := config.LoadGlobal(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err != nil {
		t.Fatalf("LoadGlobal() error = %v, want success for an empty file", err)
	}
	if !reflect.DeepEqual(cfg, config.Config{}) {
		t.Errorf("LoadGlobal() = %#v, want zero Config", cfg)
	}
}

func TestLoadGlobalInvalidKeepsParseError(t *testing.T) {
	dir := t.TempDir()
	path := writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    bogus: 1\n")

	_, err := config.LoadGlobal(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err == nil {
		t.Fatal("LoadGlobal() error = nil, want a parse error")
	}
	if want := `parse config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("LoadGlobal() error = %q, want prefix %q", err, want)
	}
}

func TestLoadGlobalOtherReadErrorsKeepLoadText(t *testing.T) {
	// The config path itself is a directory: reading fails with something
	// other than not-exist, which must keep the Load read-error text rather
	// than the missing-config message.
	dir := t.TempDir()
	path := filepath.Join(dir, "lazycli", "config.yml")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := config.LoadGlobal(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err == nil {
		t.Fatal("LoadGlobal() error = nil, want a read error")
	}
	if strings.Contains(err.Error(), "no config found") {
		t.Errorf("LoadGlobal() error = %q, want the read-error text, not the missing-config message", err)
	}
	if want := `read config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("LoadGlobal() error = %q, want prefix %q", err, want)
	}
}

func TestLoadGlobalResolutionErrorPropagates(t *testing.T) {
	reason := errors.New("no home directory")
	_, err := config.LoadGlobal(fakeGetenv(nil), func() (string, error) { return "", reason })
	if !errors.Is(err, reason) {
		t.Errorf("LoadGlobal() error = %v, want it to wrap the resolution error", err)
	}
}
