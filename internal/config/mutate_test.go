package config_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
)

// The mutation goldens below were verified empirically against the exact
// released YAML dependency (yaml.v3 v3.0.1): a yaml.Node round-trip
// re-encoded with 2-space indent preserves comments, mapping order, and flow
// styles, normalizes indentation/blank lines/comment spacing on the first
// mutation only, and is idempotent afterwards. Typed struct re-encode is
// ruled out by the same evidence — these goldens fail if it is ever used,
// because it destroys comments, expands flow style, and injects zero-value
// fields.

const preservedInput = `# top comment
profiles:
  - name: ls
    registered_commands: [ls, ls -a] # flow list comment
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
    # a comment before the next key
    lines_to_skip: 1
  - name: other
    registered_commands:
      - other
`

const preservedAppended = `# top comment
profiles:
  - name: ls
    registered_commands: [ls, ls -a] # flow list comment
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
      - key: o
        label: open
        command: nano $0
        interactive: true
    # a comment before the next key
    lines_to_skip: 1
  - name: other
    registered_commands:
      - other
`

const otherProfileAppended = `# top comment
profiles:
  - name: ls
    registered_commands: [ls, ls -a] # flow list comment
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
    # a comment before the next key
    lines_to_skip: 1
  - name: other
    registered_commands:
      - other
    key_bindings:
      - key: x
        command: echo $0
`

const unnormalizedInput = `# top comment
profiles:
    - name: ls
      registered_commands: [ls, ls -a]   # flow list comment
      key_bindings:
        - key: d
          command: rm -rf $0
          confirm: true

      # a comment before the next key
      lines_to_skip: 1
    - name: other
      registered_commands:
        - other
`

const firstMutationNormalized = `# top comment
profiles:
  - name: ls
    registered_commands: [ls, ls -a] # flow list comment
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
      - key: o
        label: open
        command: nano $0
        interactive: true
    # a comment before the next key
    lines_to_skip: 1
  - name: other
    registered_commands:
      - other
`

const secondMutationMinimal = `# top comment
profiles:
  - name: ls
    registered_commands: [ls, ls -a] # flow list comment
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
      - key: o
        label: open
        command: nano $0
        interactive: true
      - key: u
        command: cd $0
    # a comment before the next key
    lines_to_skip: 1
  - name: other
    registered_commands:
      - other
`

const simpleInput = `profiles:
  - name: ls
    key_bindings:
      - key: d
        command: rm $0
`

const simpleAppended = `profiles:
  - name: ls
    key_bindings:
      - key: d
        command: rm $0
      - key: e
        command: nano $0
`

func readConfigFile(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(contents)
}

// assertNoStagedTemps asserts no staged temp file (install-script pattern
// .<base>.new.<pid>) remains next to path.
func assertNoStagedTemps(t *testing.T, path string) {
	t.Helper()
	pattern := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".new.*")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Errorf("staged temp files left behind next to %s: %v", path, matches)
	}
}

func loadFile(t *testing.T, path string) *config.File {
	t.Helper()
	file, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}
	return file
}

func TestLoadFileMatchesLoadSemantics(t *testing.T) {
	t.Run("missing file keeps the read error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yml")
		_, err := config.LoadFile(path)
		if err == nil {
			t.Fatal("LoadFile() error = nil, want the read error")
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("LoadFile() error = %v, want it to wrap fs.ErrNotExist", err)
		}
		if want := `read config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("LoadFile() error = %q, want prefix %q", err, want)
		}
	})

	t.Run("invalid file keeps the parse error", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: ls\n    bogus: 1\n")
		_, err := config.LoadFile(path)
		if err == nil {
			t.Fatal("LoadFile() error = nil, want the parse error")
		}
		if want := `parse config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("LoadFile() error = %q, want prefix %q", err, want)
		}
	})

	t.Run("valid file loads and retains its path", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: ls\n    registered_commands: [ls]\n")
		file := loadFile(t, path)
		if file.Path() != path {
			t.Errorf("Path() = %q, want %q", file.Path(), path)
		}
		if len(file.Config.Profiles) != 1 || file.Config.Profiles[0].Name != "ls" {
			t.Errorf("Config = %#v, want one profile named ls", file.Config)
		}
	})
}

func TestLoadGlobalFileMissingFailsWithFirstRunError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lazycli", "config.yml")

	_, err := config.LoadGlobalFile(fakeGetenv(nil), fakeUserConfigDir(dir))
	if err == nil {
		t.Fatal("LoadGlobalFile() error = nil, want the missing-config error")
	}
	want := `no config found at ` + path + `; run "lazycli config edit" to create one`
	if err.Error() != want {
		t.Errorf("LoadGlobalFile() error = %q, want %q", err, want)
	}
}

func TestLoadGlobalFileRetainsResolvedPath(t *testing.T) {
	t.Run("default Global config path", func(t *testing.T) {
		dir := t.TempDir()
		path := writeGlobalConfig(t, dir, "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n")
		file, err := config.LoadGlobalFile(fakeGetenv(nil), fakeUserConfigDir(dir))
		if err != nil {
			t.Fatalf("LoadGlobalFile() error = %v", err)
		}
		if file.Path() != path {
			t.Errorf("Path() = %q, want %q", file.Path(), path)
		}
		if len(file.Config.Profiles) != 1 || file.Config.Profiles[0].Name != "ls" {
			t.Errorf("Config = %#v, want one profile named ls", file.Config)
		}
	})

	t.Run("LAZYCLI_CONFIG override names the value", func(t *testing.T) {
		t.Chdir(t.TempDir())
		override := filepath.Join(t.TempDir(), "custom.yml")
		if err := os.WriteFile(override, []byte(simpleInput), 0o600); err != nil {
			t.Fatal(err)
		}
		file, err := config.LoadGlobalFile(
			fakeGetenv(map[string]string{"LAZYCLI_CONFIG": override}),
			fakeUserConfigDir(t.TempDir()),
		)
		if err != nil {
			t.Fatalf("LoadGlobalFile() error = %v", err)
		}
		if file.Path() != override {
			t.Errorf("Path() = %q, want the override %q", file.Path(), override)
		}
	})
}

func TestAppendKeyBindingPreservesCommentsOrderAndFlowStyles(t *testing.T) {
	path := writeConfig(t, preservedInput)
	file := loadFile(t, path)

	binding := config.KeyBinding{Key: "o", Label: strptr("open"), Command: "nano $0", Interactive: true}
	if err := file.AppendKeyBinding(0, binding); err != nil {
		t.Fatalf("AppendKeyBinding() error = %v", err)
	}

	if got := readConfigFile(t, path); got != preservedAppended {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, preservedAppended)
	}

	// The mutated file still strict-loads and now carries both bindings;
	// no Profile was created, reordered, or rewritten (profile "other" is
	// byte-identical in the golden above).
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() after mutation error = %v", err)
	}
	bindings := cfg.Profiles[0].KeyBindings
	if len(bindings) != 2 {
		t.Fatalf("len(KeyBindings) = %d, want 2", len(bindings))
	}
	if bindings[1].Key != "o" || bindings[1].Command != "nano $0" || !bindings[1].Interactive {
		t.Errorf("appended binding = %#v, want key o, command nano $0, interactive", bindings[1])
	}
	if bindings[1].Label == nil || *bindings[1].Label != "open" {
		t.Errorf("appended label = %v, want %q", bindings[1].Label, "open")
	}
	if len(cfg.Profiles) != 2 || cfg.Profiles[1].Name != "other" {
		t.Errorf("profiles = %#v, want the original two profiles", cfg.Profiles)
	}

	// No backup files, no lock files, no staged temps: only config.yml.
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.yml" {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("directory entries = %v, want only [config.yml]", names)
	}
}

func TestAppendKeyBindingTargetsOnlySelectedProfile(t *testing.T) {
	path := writeConfig(t, preservedInput)
	file := loadFile(t, path)

	// Profile 1 has no key_bindings: the list is created at the end of that
	// profile's mapping and profile 0 stays byte-identical.
	if err := file.AppendKeyBinding(1, config.KeyBinding{Key: "x", Command: "echo $0"}); err != nil {
		t.Fatalf("AppendKeyBinding() error = %v", err)
	}
	if got := readConfigFile(t, path); got != otherProfileAppended {
		t.Errorf("mutated config =\n%s\nwant:\n%s", got, otherProfileAppended)
	}
	assertNoStagedTemps(t, path)
}

func TestAppendKeyBindingNormalizesFirstMutationOnly(t *testing.T) {
	path := writeConfig(t, unnormalizedInput)
	file := loadFile(t, path)

	first := config.KeyBinding{Key: "o", Label: strptr("open"), Command: "nano $0", Interactive: true}
	if err := file.AppendKeyBinding(0, first); err != nil {
		t.Fatalf("first AppendKeyBinding() error = %v", err)
	}
	gotFirst := readConfigFile(t, path)
	if gotFirst != firstMutationNormalized {
		t.Errorf("after first mutation =\n%s\nwant normalized:\n%s", gotFirst, firstMutationNormalized)
	}
	if len(file.Config.Profiles[0].KeyBindings) != 2 {
		t.Errorf("handle Config after mutation has %d bindings, want 2 (handle must stay coherent)",
			len(file.Config.Profiles[0].KeyBindings))
	}

	// The second mutation on the same handle produces a minimal diff: only
	// the appended binding lines appear, nothing is reformatted again.
	if err := file.AppendKeyBinding(0, config.KeyBinding{Key: "u", Command: "cd $0"}); err != nil {
		t.Fatalf("second AppendKeyBinding() error = %v", err)
	}
	gotSecond := readConfigFile(t, path)
	if gotSecond != secondMutationMinimal {
		t.Errorf("after second mutation =\n%s\nwant:\n%s", gotSecond, secondMutationMinimal)
	}
	added := "      - key: u\n        command: cd $0\n"
	if strings.Replace(gotSecond, added, "", 1) != gotFirst {
		t.Errorf("second mutation changed more than the appended binding")
	}
	assertNoStagedTemps(t, path)
}

func TestAppendKeyBindingFlowListKeepsStyleAndEntryInherits(t *testing.T) {
	t.Run("existing flow list", func(t *testing.T) {
		path := writeConfig(t, `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings: [{key: d, command: rm $0, confirm: true}]
`)
		file := loadFile(t, path)
		if err := file.AppendKeyBinding(0, config.KeyBinding{Key: "o", Command: "nano $0"}); err != nil {
			t.Fatalf("AppendKeyBinding() error = %v", err)
		}
		want := `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings: [{key: d, command: rm $0, confirm: true}, {key: o, command: nano $0}]
`
		if got := readConfigFile(t, path); got != want {
			t.Errorf("mutated config =\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("empty flow list", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: ls\n    key_bindings: []\n")
		file := loadFile(t, path)
		binding := config.KeyBinding{Key: "d", Command: "rm $0", Confirm: true}
		if err := file.AppendKeyBinding(0, binding); err != nil {
			t.Fatalf("AppendKeyBinding() error = %v", err)
		}
		want := `profiles:
  - name: ls
    key_bindings: [{key: d, command: rm $0, confirm: true}]
`
		if got := readConfigFile(t, path); got != want {
			t.Errorf("mutated config =\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestAppendKeyBindingCreatesListWhenAbsent(t *testing.T) {
	binding := config.KeyBinding{Key: "d", Command: "rm $0", Confirm: true}

	t.Run("absent key_bindings", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: ls\n    registered_commands: [ls]\n")
		file := loadFile(t, path)
		if err := file.AppendKeyBinding(0, binding); err != nil {
			t.Fatalf("AppendKeyBinding() error = %v", err)
		}
		want := `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        command: rm $0
        confirm: true
`
		if got := readConfigFile(t, path); got != want {
			t.Errorf("mutated config =\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("null key_bindings", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: ls\n    key_bindings:\n")
		file := loadFile(t, path)
		if err := file.AppendKeyBinding(0, binding); err != nil {
			t.Fatalf("AppendKeyBinding() error = %v", err)
		}
		want := `profiles:
  - name: ls
    key_bindings:
      - key: d
        command: rm $0
        confirm: true
`
		if got := readConfigFile(t, path); got != want {
			t.Errorf("mutated config =\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("null key_bindings keeps its comment", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: ls\n    key_bindings: # bindings live here\n")
		file := loadFile(t, path)
		if err := file.AppendKeyBinding(0, binding); err != nil {
			t.Fatalf("AppendKeyBinding() error = %v", err)
		}
		want := `profiles:
  - name: ls
    key_bindings: # bindings live here
      - key: d
        command: rm $0
        confirm: true
`
		if got := readConfigFile(t, path); got != want {
			t.Errorf("mutated config =\n%s\nwant:\n%s", got, want)
		}
	})
}

func TestAppendKeyBindingPreservesOriginalMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file-mode semantics; CI runs ubuntu-latest")
	}
	for _, mode := range []os.FileMode{0o600, 0o666, 0o754} {
		t.Run(strconv.FormatUint(uint64(mode), 8), func(t *testing.T) {
			path := writeConfig(t, simpleInput)
			// Chmod after the write: os.WriteFile's mode is umask-masked, and
			// 0666 in particular proves the mutation defeats the umask too.
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
			file := loadFile(t, path)
			if err := file.AppendKeyBinding(0, config.KeyBinding{Key: "e", Command: "nano $0"}); err != nil {
				t.Fatalf("AppendKeyBinding() error = %v", err)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != mode {
				t.Errorf("mode after mutation = %o, want the original %o", info.Mode().Perm(), mode)
			}
			if got := readConfigFile(t, path); got != simpleAppended {
				t.Errorf("mutated config =\n%s\nwant:\n%s", got, simpleAppended)
			}
		})
	}
}

func TestAppendKeyBindingReplacesSymlinkTargetLeavingLinkIntact(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX symlink semantics; CI runs ubuntu-latest")
	}
	dir := t.TempDir()
	targetDir := filepath.Join(dir, "dotfiles")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(targetDir, "lazycli.yml")
	if err := os.WriteFile(target, []byte(simpleInput), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.yml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	file := loadFile(t, link)
	if err := file.AppendKeyBinding(0, config.KeyBinding{Key: "e", Command: "nano $0"}); err != nil {
		t.Fatalf("AppendKeyBinding() error = %v", err)
	}

	// The link itself is never replaced.
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link mode = %v, want it to still be a symlink", info.Mode())
	}
	// Mode stat, byte-compare, and rename applied to the target.
	if got := readConfigFile(t, target); got != simpleAppended {
		t.Errorf("target content =\n%s\nwant:\n%s", got, simpleAppended)
	}
	if got := readConfigFile(t, link); got != simpleAppended {
		t.Errorf("content through link =\n%s\nwant:\n%s", got, simpleAppended)
	}
	// The staged temp lived in the target's directory under the target's
	// name, and was removed on success.
	assertNoStagedTemps(t, target)
	assertNoStagedTemps(t, link)
}

func TestAppendKeyBindingConcurrentChangeAborts(t *testing.T) {
	t.Run("edited on disk while creation runs", func(t *testing.T) {
		path := writeConfig(t, simpleInput)
		file := loadFile(t, path)

		// Another window edits the config after the load (while the guided
		// prompts would be running).
		edited := "profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm -rf $0\n"
		if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
			t.Fatal(err)
		}

		err := file.AppendKeyBinding(0, config.KeyBinding{Key: "e", Command: "nano $0"})
		if err == nil {
			t.Fatal("AppendKeyBinding() error = nil, want the concurrent-change abort")
		}
		want := "config changed on disk during creation; no changes written"
		if err.Error() != want {
			t.Errorf("AppendKeyBinding() error = %q, want %q", err, want)
		}
		// The other window's edit is never clobbered.
		if got := readConfigFile(t, path); got != edited {
			t.Errorf("config after abort =\n%s\nwant the concurrent edit untouched:\n%s", got, edited)
		}
		assertNoStagedTemps(t, path)
	})

	t.Run("target removed after load", func(t *testing.T) {
		path := writeConfig(t, simpleInput)
		file := loadFile(t, path)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}

		err := file.AppendKeyBinding(0, config.KeyBinding{Key: "e", Command: "nano $0"})
		if err == nil {
			t.Fatal("AppendKeyBinding() error = nil, want a write error")
		}
		if want := `write config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("AppendKeyBinding() error = %q, want prefix %q", err, want)
		}
		assertNoStagedTemps(t, path)
	})
}

func TestAppendKeyBindingProspectiveValidationFailure(t *testing.T) {
	cases := []struct {
		name    string
		binding config.KeyBinding
		want    string
	}{
		{
			"duplicate key in profile",
			config.KeyBinding{Key: "d", Command: "rm -rf $0"},
			`new config failed validation: profile 0 "ls" key binding 1 (key "d") field "key": duplicate key "d" in profile`,
		},
		{
			"globally reserved key",
			config.KeyBinding{Key: "ctrl+c", Command: "rm $0"},
			`new config failed validation: profile 0 "ls" key binding 1 (key "ctrl+c") field "key": key "ctrl+c" is globally reserved`,
		},
		{
			"invalid placeholder in command",
			config.KeyBinding{Key: "e", Command: "echo $00"},
			`new config failed validation: profile 0 "ls" key binding 1 (key "e") field "command": invalid placeholder "$00": leading zeros are not allowed`,
		},
		{
			"interactive Move",
			config.KeyBinding{Key: "u", Command: "cd $0", Interactive: true},
			`new config failed validation: profile 0 "ls" key binding 1 (key "u") field "command": move cannot be interactive`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfig(t, simpleInput)
			file := loadFile(t, path)

			err := file.AppendKeyBinding(0, tc.binding)
			if err == nil {
				t.Fatal("AppendKeyBinding() error = nil, want the prospective-validation failure")
			}
			if err.Error() != tc.want {
				t.Errorf("AppendKeyBinding() error = %q, want %q", err, tc.want)
			}
			// The original stays byte-identical and no temp file was left.
			if got := readConfigFile(t, path); got != simpleInput {
				t.Errorf("config after failure =\n%s\nwant the original byte-identical:\n%s", got, simpleInput)
			}
			assertNoStagedTemps(t, path)
		})
	}
}

func TestAppendKeyBindingStagedTempPatternAndOwnership(t *testing.T) {
	stagedPath := func(path string) string {
		return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".new."+strconv.Itoa(os.Getpid()))
	}

	t.Run("pre-existing staged file fails the write and is never removed", func(t *testing.T) {
		path := writeConfig(t, simpleInput)
		file := loadFile(t, path)
		staged := stagedPath(path)
		// A stale staged file from a crashed run (same pid): creation must
		// fail rather than clobber it, and the file is not ours to remove.
		if err := os.WriteFile(staged, []byte("sentinel"), 0o600); err != nil {
			t.Fatal(err)
		}

		err := file.AppendKeyBinding(0, config.KeyBinding{Key: "e", Command: "nano $0"})
		if err == nil {
			t.Fatal("AppendKeyBinding() error = nil, want the staged-file write error")
		}
		if want := `write config "` + path + `": `; !strings.HasPrefix(err.Error(), want) {
			t.Errorf("AppendKeyBinding() error = %q, want prefix %q", err, want)
		}
		if !strings.Contains(err.Error(), staged) {
			t.Errorf("AppendKeyBinding() error = %q, want it to name the staged path %q", err, staged)
		}
		if got := readConfigFile(t, staged); got != "sentinel" {
			t.Errorf("staged file = %q, want the sentinel untouched", got)
		}
		if got := readConfigFile(t, path); got != simpleInput {
			t.Errorf("config after failure =\n%s\nwant the original byte-identical:\n%s", got, simpleInput)
		}
	})

	t.Run("staged temp is created before the byte-compare", func(t *testing.T) {
		path := writeConfig(t, simpleInput)
		file := loadFile(t, path)
		staged := stagedPath(path)
		if err := os.WriteFile(staged, []byte("sentinel"), 0o600); err != nil {
			t.Fatal(err)
		}
		// With the config also changed on disk, the staged-file failure
		// surfaces instead of the concurrent-change abort: creation happens
		// before the compare, so a changed file is never renamed over.
		edited := "profiles:\n  - name: ls\n    key_bindings: []\n"
		if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
			t.Fatal(err)
		}

		err := file.AppendKeyBinding(0, config.KeyBinding{Key: "e", Command: "nano $0"})
		if err == nil {
			t.Fatal("AppendKeyBinding() error = nil, want the staged-file write error")
		}
		if strings.Contains(err.Error(), "config changed on disk") {
			t.Errorf("AppendKeyBinding() error = %q, want the staged-file failure to surface first", err)
		}
		if !strings.Contains(err.Error(), staged) {
			t.Errorf("AppendKeyBinding() error = %q, want it to name the staged path %q", err, staged)
		}
		if got := readConfigFile(t, path); got != edited {
			t.Errorf("config after failure =\n%s\nwant the concurrent edit untouched:\n%s", got, edited)
		}
	})
}

func TestAppendKeyBindingProfileIndexOutOfRange(t *testing.T) {
	binding := config.KeyBinding{Key: "e", Command: "nano $0"}

	t.Run("index beyond the profiles", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: a\n  - name: b\n")
		file := loadFile(t, path)
		err := file.AppendKeyBinding(5, binding)
		if err == nil {
			t.Fatal("AppendKeyBinding() error = nil, want the out-of-range error")
		}
		want := "profile index 5 out of range: config has 2 profiles"
		if err.Error() != want {
			t.Errorf("AppendKeyBinding() error = %q, want %q", err, want)
		}
		if got := readConfigFile(t, path); got != "profiles:\n  - name: a\n  - name: b\n" {
			t.Errorf("config after failure = %q, want it byte-identical", got)
		}
		assertNoStagedTemps(t, path)
	})

	t.Run("negative index", func(t *testing.T) {
		path := writeConfig(t, "profiles:\n  - name: a\n  - name: b\n")
		file := loadFile(t, path)
		err := file.AppendKeyBinding(-1, binding)
		if err == nil {
			t.Fatal("AppendKeyBinding() error = nil, want the out-of-range error")
		}
		want := "profile index -1 out of range: config has 2 profiles"
		if err.Error() != want {
			t.Errorf("AppendKeyBinding() error = %q, want %q", err, want)
		}
	})

	for _, contents := range []string{"", "profiles: []\n", "profiles: null\n", "# only a comment\n"} {
		t.Run(strconv.Quote(contents), func(t *testing.T) {
			path := writeConfig(t, contents)
			file := loadFile(t, path)
			err := file.AppendKeyBinding(0, binding)
			if err == nil {
				t.Fatal("AppendKeyBinding() error = nil, want the out-of-range error")
			}
			want := "profile index 0 out of range: config has 0 profiles"
			if err.Error() != want {
				t.Errorf("AppendKeyBinding() error = %q, want %q", err, want)
			}
			if got := readConfigFile(t, path); got != contents {
				t.Errorf("config after failure = %q, want it byte-identical (%q)", got, contents)
			}
			assertNoStagedTemps(t, path)
		})
	}
}
