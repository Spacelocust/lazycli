package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
)

func TestProfileForMatchesCompleteRegisteredCommand(t *testing.T) {
	cfg := config.Config{Profiles: []config.Profile{
		{Name: "ls", RegisteredCommands: []string{"ls"}},
		{Name: "long", RegisteredCommands: []string{"  ls   -l  "}},
	}}

	got, err := cfg.ProfileFor("ls -l")
	if err != nil {
		t.Fatalf("ProfileFor() error = %v", err)
	}
	if got.Name != "long" {
		t.Errorf("ProfileFor() profile = %q, want %q", got.Name, "long")
	}
}

func TestProfileForRejectsUnknownOrMissingCommand(t *testing.T) {
	cfg := config.Config{Profiles: []config.Profile{{
		Name:               "long",
		RegisteredCommands: []string{"ls -l"},
	}}}

	for _, invocation := range []string{"ls", "ls -l -a", "  \t "} {
		t.Run(invocation, func(t *testing.T) {
			if _, err := cfg.ProfileFor(invocation); err == nil {
				t.Errorf("ProfileFor(%q) error = nil, want an error", invocation)
			}
		})
	}
}

func TestLoadRejectsNegativeLinesToSkip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	contents := []byte("profiles:\n  - name: invalid\n    registered_commands:\n      - invalid\n    lines_to_skip: -1\n")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Load(path); err == nil {
		t.Error("Load() error = nil, want negative lines_to_skip error")
	}
}

func TestLoadReadsYAMLFromGivenPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	contents := []byte("profiles:\n  - name: ls -l\n    registered_commands:\n      - ls -l\n    lines_to_skip: 1\n")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := config.Config{Profiles: []config.Profile{{
		Name:               "ls -l",
		RegisteredCommands: []string{"ls -l"},
		LinesToSkip:        1,
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %#v, want %#v", got, want)
	}
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadRejectsUnknownFields(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{"top level", "profiles: []\nbogus: 1\n"},
		{"profile", "profiles:\n  - name: ls\n    bogus: 1\n"},
		{"key binding", "profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm $0\n        bogus: 1\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := config.Load(writeConfig(t, tc.contents)); err == nil {
				t.Error("Load() error = nil, want unknown field error")
			}
		})
	}
}

func TestLoadRejectsDuplicateMappingKeys(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{"profile field", "profiles:\n  - name: ls\n    name: dup\n"},
		{"key binding field", "profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        key: e\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := config.Load(writeConfig(t, tc.contents)); err == nil {
				t.Error("Load() error = nil, want duplicate mapping key error")
			}
		})
	}
}

func TestLoadRejectsSecondYAMLDocument(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{"second document", "profiles: []\n---\nprofiles: []\n"},
		{"trailing document separator", "profiles: []\n---\n"},
		{"trailing separator with comment", "profiles: []\n---\n# comment\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := config.Load(writeConfig(t, tc.contents)); err == nil {
				t.Error("Load() error = nil, want second document error")
			}
		})
	}
}

func TestLoadAllowsTrailingCommentsAndWhitespace(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{"trailing comment", "profiles: []\n# trailing comment\n"},
		{"trailing whitespace", "profiles: []\n\n  \n"},
		{"document end marker", "profiles: []\n...\n# comment\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := config.Load(writeConfig(t, tc.contents)); err != nil {
				t.Errorf("Load() error = %v, want success", err)
			}
		})
	}
}

func TestLoadEmptyInputPreservesZeroConfig(t *testing.T) {
	for _, contents := range []string{"", "  \n\n", "# only a comment\n"} {
		t.Run(fmt.Sprintf("%q", contents), func(t *testing.T) {
			got, err := config.Load(writeConfig(t, contents))
			if err != nil {
				t.Fatalf("Load() error = %v, want success", err)
			}
			if !reflect.DeepEqual(got, config.Config{}) {
				t.Errorf("Load() = %#v, want zero Config", got)
			}
		})
	}
}

func loadSingleBinding(t *testing.T, extraBindingLines string) config.KeyBinding {
	t.Helper()
	contents := "profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm $0\n" + extraBindingLines
	got, err := config.Load(writeConfig(t, contents))
	if err != nil {
		t.Fatalf("Load() error = %v, want success", err)
	}
	return got.Profiles[0].KeyBindings[0]
}

func TestLoadOptionalBooleanDefaults(t *testing.T) {
	cases := []struct {
		name            string
		extraLines      string
		wantConfirm     bool
		wantInteractive bool
	}{
		{"omitted", "", false, false},
		{"null", "        confirm: null\n        interactive: null\n", false, false},
		{"empty values", "        confirm:\n        interactive:\n", false, false},
		{"tilde", "        confirm: ~\n        interactive: ~\n", false, false},
		{"explicit true", "        confirm: true\n        interactive: true\n", true, true},
		{"explicit false", "        confirm: false\n        interactive: false\n", false, false},
		{"mixed", "        confirm: true\n", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			binding := loadSingleBinding(t, tc.extraLines)
			if binding.Confirm != tc.wantConfirm {
				t.Errorf("Confirm = %v, want %v", binding.Confirm, tc.wantConfirm)
			}
			if binding.Interactive != tc.wantInteractive {
				t.Errorf("Interactive = %v, want %v", binding.Interactive, tc.wantInteractive)
			}
		})
	}
}

func TestLoadRejectsInvalidOptionalBooleans(t *testing.T) {
	spellings := []string{
		"True", "FALSE", "yes", "no", "on", "off", "y", "n",
		`"true"`, "'false'", "1", "0", "1.5", "[true]",
	}
	for _, field := range []string{"confirm", "interactive"} {
		for _, spelling := range spellings {
			t.Run(field+"="+spelling, func(t *testing.T) {
				extraLines := "        " + field + ": " + spelling + "\n"
				contents := "profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm $0\n" + extraLines
				if _, err := config.Load(writeConfig(t, contents)); err == nil {
					t.Errorf("Load() error = nil, want rejection of %s: %s", field, spelling)
				}
			})
		}
	}
}

func TestLoadLabelFallback(t *testing.T) {
	cases := []struct {
		name       string
		extraLines string
		wantLabel  string
	}{
		{"omitted", "", "rm $0"},
		{"null", "        label: null\n", "rm $0"},
		{"empty value", "        label:\n", "rm $0"},
		{"empty string", "        label: \"\"\n", "rm $0"},
		{"whitespace only", "        label: \"   \"\n", "rm $0"},
		{"verbatim", "        label: delete\n", "delete"},
		{"verbatim keeps spaces", "        label: \"  delete  \"\n", "  delete  "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			binding := loadSingleBinding(t, tc.extraLines)
			if binding.Label == nil {
				t.Fatalf("Label = nil, want %q", tc.wantLabel)
			}
			if *binding.Label != tc.wantLabel {
				t.Errorf("Label = %q, want %q", *binding.Label, tc.wantLabel)
			}
		})
	}
}

func TestLoadRejectsDuplicateRegisteredCommands(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{"across profiles", "profiles:\n  - name: a\n    registered_commands:\n      - ls -l\n  - name: b\n    registered_commands:\n      - ls -l\n"},
		{"across profiles normalized", "profiles:\n  - name: a\n    registered_commands:\n      - ls -l\n  - name: b\n    registered_commands:\n      - '  ls   -l  '\n"},
		{"within one profile", "profiles:\n  - name: a\n    registered_commands:\n      - ls\n      - ls\n"},
		{"within one profile normalized", "profiles:\n  - name: a\n    registered_commands:\n      - ls -l\n      - ls  -l\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := config.Load(writeConfig(t, tc.contents)); err == nil {
				t.Error("Load() error = nil, want duplicate registered command error")
			}
		})
	}
}

func TestLoadAllowsDuplicateProfileNames(t *testing.T) {
	contents := "profiles:\n  - name: dup\n    registered_commands:\n      - ls\n  - name: dup\n    registered_commands:\n      - ls -l\n"
	got, err := config.Load(writeConfig(t, contents))
	if err != nil {
		t.Fatalf("Load() error = %v, want success", err)
	}
	if len(got.Profiles) != 2 || got.Profiles[0].Name != "dup" || got.Profiles[1].Name != "dup" {
		t.Errorf("Load() profiles = %#v, want two profiles named dup", got.Profiles)
	}
}

func TestLoadAllowsEmptyKeyBindings(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{"omitted", "profiles:\n  - name: a\n    registered_commands:\n      - ls\n"},
		{"empty list", "profiles:\n  - name: a\n    key_bindings: []\n"},
		{"null", "profiles:\n  - name: a\n    key_bindings: null\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.Load(writeConfig(t, tc.contents))
			if err != nil {
				t.Fatalf("Load() error = %v, want success", err)
			}
			if len(got.Profiles) != 1 || len(got.Profiles[0].KeyBindings) != 0 {
				t.Errorf("Load() = %#v, want one profile with no key bindings", got)
			}
		})
	}
}

func loadWithKey(t *testing.T, key string) (config.Config, error) {
	t.Helper()
	contents := "profiles:\n  - name: ls\n    key_bindings:\n      - key: " + strconv.Quote(key) + "\n        command: rm $0\n"
	return config.Load(writeConfig(t, contents))
}

func TestLoadAcceptsValidKeys(t *testing.T) {
	validKeys := []string{
		"d", "D", "r", "q", "?", "!", "1", "~", "{", "é", "ÿ", "日", "🎉",
		"enter", "esc", "tab", "shift+tab", "backspace",
		"up", "down", "left", "right", "home", "end",
		"pgup", "pgdown", "delete", "insert",
		"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
	}
	for _, key := range validKeys {
		t.Run(key, func(t *testing.T) {
			got, err := loadWithKey(t, key)
			if err != nil {
				t.Fatalf("Load() error = %v, want success for key %q", err, key)
			}
			if got.Profiles[0].KeyBindings[0].Key != key {
				t.Errorf("Key = %q, want %q", got.Profiles[0].KeyBindings[0].Key, key)
			}
		})
	}
}

func TestLoadRejectsInvalidKeys(t *testing.T) {
	invalidKeys := []string{
		"", " ", "\t", "\n", "\r", "\x00", "\b", "\u007f", "\u00a0", "\u2003",
		"ab", "dd", "rm", "enterz",
		"pgdn", "Enter", "ESC", "F1", "f13", "f0", "space",
		"ctrl+c", "ctrl+x", "alt+x", "ctrl+shift+tab",
		"shift+tab ", " delete",
	}
	for _, key := range invalidKeys {
		t.Run(strconv.Quote(key), func(t *testing.T) {
			if _, err := loadWithKey(t, key); err == nil {
				t.Errorf("Load() error = nil, want rejection of key %q", key)
			}
		})
	}
}

func TestLoadRejectsInvalidUTF8Key(t *testing.T) {
	contents := []byte("profiles:\n  - name: ls\n    key_bindings:\n      - key: \"")
	contents = append(contents, 0xff)
	contents = append(contents, []byte("\"\n        command: rm $0\n")...)
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Load(path); err == nil {
		t.Error("Load() error = nil, want invalid UTF-8 rejection")
	}
}

func TestLoadRejectsDuplicateKeysWithinProfile(t *testing.T) {
	contents := "profiles:\n  - name: a\n    key_bindings:\n      - key: d\n        command: rm $0\n      - key: d\n        command: rm -rf $0\n"
	if _, err := config.Load(writeConfig(t, contents)); err == nil {
		t.Error("Load() error = nil, want duplicate key error")
	}
}

func TestLoadAllowsDuplicateKeysAcrossProfiles(t *testing.T) {
	contents := "profiles:\n" +
		"  - name: a\n    key_bindings:\n      - key: d\n        command: rm $0\n" +
		"  - name: b\n    key_bindings:\n      - key: d\n        command: rm $0\n"
	if _, err := config.Load(writeConfig(t, contents)); err != nil {
		t.Errorf("Load() error = %v, want success for the same key in different profiles", err)
	}
}

func TestLoadAllowsDefaultConflictKeys(t *testing.T) {
	// q, r, ?, esc, and the Bubbles-default navigation keys remain bindable;
	// only ctrl+c is globally reserved.
	contents := "profiles:\n  - name: a\n    key_bindings:\n" +
		"      - key: q\n        command: rm $0\n" +
		"      - key: r\n        command: rm $0\n" +
		"      - key: \"?\"\n        command: rm $0\n" +
		"      - key: esc\n        command: rm $0\n" +
		"      - key: enter\n        command: rm $0\n" +
		"      - key: up\n        command: rm $0\n" +
		"      - key: down\n        command: rm $0\n" +
		"      - key: pgup\n        command: rm $0\n" +
		"      - key: pgdown\n        command: rm $0\n"
	if _, err := config.Load(writeConfig(t, contents)); err != nil {
		t.Errorf("Load() error = %v, want success for default-conflict keys", err)
	}
}

func TestLoadErrorContext(t *testing.T) {
	cases := []struct {
		name     string
		contents string
		want     []string
	}{
		{
			"invalid key",
			"profiles:\n  - name: ls\n  - name: ls -l\n    key_bindings:\n      - key: pgdn\n        command: rm $0\n",
			[]string{`profile 1 "ls -l"`, `key binding 0 (key "pgdn")`, `field "key"`, "curated key name"},
		},
		{
			"duplicate key within profile",
			"profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm $0\n      - key: d\n        command: rm -rf $0\n",
			[]string{`profile 0 "ls"`, `key binding 1 (key "d")`, `field "key"`, "duplicate key"},
		},
		{
			"invalid confirm spelling",
			"profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm $0\n        confirm: yes\n",
			[]string{`profile 0 "ls"`, `key binding 0 (key "d")`, `field "confirm"`, "true or false"},
		},
		{
			"invalid interactive spelling",
			"profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: rm $0\n        interactive: 1\n",
			[]string{`profile 0 "ls"`, `key binding 0 (key "d")`, `field "interactive"`, "true or false"},
		},
		{
			"duplicate registered command",
			"profiles:\n  - name: a\n    registered_commands:\n      - ls -l\n  - name: b\n    registered_commands:\n      - '  ls   -l '\n",
			[]string{`profile 1 "b"`, `field "registered_commands"`, "duplicate registered command"},
		},
		{
			"negative lines_to_skip",
			"profiles:\n  - name: a\n  - name: b\n    lines_to_skip: -1\n",
			[]string{`profile 1 "b"`, `field "lines_to_skip"`, "negative"},
		},
		{
			"shell metacharacter in binding command",
			"profiles:\n  - name: ls\n  - name: ls -l\n    key_bindings:\n      - key: d\n        command: rm $0 | sh\n",
			[]string{`profile 1 "ls -l"`, `key binding 0 (key "d")`, `field "command"`, "shell metacharacter"},
		},
		{
			"invalid placeholder in binding command",
			"profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: echo $00\n",
			[]string{`profile 0 "ls"`, `key binding 0 (key "d")`, `field "command"`, "leading zeros"},
		},
		{
			"unsupported cd form",
			"profiles:\n  - name: ls\n    key_bindings:\n      - key: u\n        command: cd foo\n",
			[]string{`profile 0 "ls"`, `key binding 0 (key "u")`, `field "command"`, "cd $N"},
		},
		{
			"interactive move",
			"profiles:\n  - name: ls\n    key_bindings:\n      - key: u\n        command: cd $0\n        interactive: true\n",
			[]string{`profile 0 "ls"`, `key binding 0 (key "u")`, `field "command"`, "interactive"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeConfig(t, tc.contents)
			_, err := config.Load(path)
			if err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
			for _, want := range append([]string{path}, tc.want...) {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Load() error = %q, want it to contain %q", err.Error(), want)
				}
			}
		})
	}
}

func TestLoadReturnsNoPartialConfig(t *testing.T) {
	cases := []struct {
		name     string
		contents string
	}{
		{
			"error in second profile",
			"profiles:\n  - name: a\n    key_bindings:\n      - key: d\n        command: rm $0\n  - name: b\n    key_bindings:\n      - key: pgdn\n        command: rm $0\n",
		},
		{
			"error in second binding",
			"profiles:\n  - name: a\n    key_bindings:\n      - key: d\n        command: rm $0\n      - key: e\n        command: rm $0\n        confirm: maybe\n",
		},
		{
			"duplicate registered command in second profile",
			"profiles:\n  - name: a\n    registered_commands:\n      - ls\n  - name: b\n    registered_commands:\n      - ls\n",
		},
		{
			"yaml error after valid content",
			"profiles:\n  - name: a\n    name: b\n",
		},
		{
			"invalid command in second profile",
			"profiles:\n  - name: a\n    key_bindings:\n      - key: d\n        command: rm $0\n  - name: b\n    key_bindings:\n      - key: e\n        command: echo $00\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := config.Load(writeConfig(t, tc.contents))
			if err == nil {
				t.Fatal("Load() error = nil, want an error")
			}
			if !reflect.DeepEqual(got, config.Config{}) {
				t.Errorf("Load() = %#v, want zero Config on error", got)
			}
		})
	}
}

func TestLoadFailsFastOnFirstError(t *testing.T) {
	contents := "profiles:\n  - name: a\n    key_bindings:\n" +
		"      - key: pgdn\n        command: rm $0\n" +
		"      - key: d\n        command: rm $0\n        confirm: yes\n" +
		"  - name: b\n    lines_to_skip: -1\n"
	_, err := config.Load(writeConfig(t, contents))
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	if !strings.Contains(err.Error(), `key binding 0 (key "pgdn")`) {
		t.Errorf("Load() error = %q, want the first error (binding 0 key)", err.Error())
	}
	if strings.Contains(err.Error(), "confirm") || strings.Contains(err.Error(), "lines_to_skip") {
		t.Errorf("Load() error = %q, want only the first error reported", err.Error())
	}
}

func strptr(s string) *string { return &s }

func loadWithCommand(t *testing.T, command, extraBindingLines string) (config.Config, error) {
	t.Helper()
	contents := "profiles:\n  - name: ls\n    key_bindings:\n      - key: d\n        command: " +
		strconv.Quote(command) + "\n" + extraBindingLines
	return config.Load(writeConfig(t, contents))
}

func TestLoadAcceptsValidBindingCommands(t *testing.T) {
	cases := []struct {
		name       string
		command    string
		extraLines string
	}{
		{"plain", "ls", ""},
		{"direct argv", "ls -1 -a", ""},
		{"placeholder", "rm $0", ""},
		{"exact field placeholder", "podman rm ${0}", ""},
		{"exact field placeholder non-final", "echo ${0} tail", ""},
		{"multiple placeholders", "cp $0 $1", ""},
		{"repeated placeholder", "echo $0 $0", ""},
		{"max index", "echo $2147483647", ""},
		{"glob literal", "rm *", ""},
		{"glob inside argument", "echo foo*bar", ""},
		{"question mark literal", "echo ?", ""},
		{"move", "cd $0", ""},
		{"confirmed move", "cd $8", "        confirm: true\n"},
		{"interactive external", "vim $0", "        interactive: true\n"},
		{"cd-prefixed external", "cdx $0", ""},
		{"uppercase CD external", "CD $0", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := loadWithCommand(t, tc.command, tc.extraLines)
			if err != nil {
				t.Fatalf("Load() error = %v, want success for command %q", err, tc.command)
			}
			if got.Profiles[0].KeyBindings[0].Command != tc.command {
				t.Errorf("Command = %q, want %q", got.Profiles[0].KeyBindings[0].Command, tc.command)
			}
		})
	}
}

func TestLoadRejectsInvalidBindingCommands(t *testing.T) {
	commands := []string{
		"", "   ",
		"a | b", "a & b", "a ; b", "a < b", "a > b",
		"rm `x`", "it's", `say "hi"`, `a \ b`,
		"echo $", "echo $$", "echo $x", "echo $-1",
		"echo $0a", "echo a$0", "echo $0$1",
		"echo $00", "echo $01", "echo $2147483648", "echo $99999999999999999999",
		"cd", "cd foo", "cd $0 extra", "cd $0 $1",
	}
	for _, command := range commands {
		t.Run(strconv.Quote(command), func(t *testing.T) {
			if _, err := loadWithCommand(t, command, ""); err == nil {
				t.Errorf("Load() error = nil, want rejection of command %q", command)
			}
		})
	}
}

func TestLoadRejectsInteractiveMove(t *testing.T) {
	_, err := loadWithCommand(t, "cd $0", "        interactive: true\n")
	if err == nil {
		t.Fatal("Load() error = nil, want interactive Move rejection")
	}
	for _, want := range []string{`field "command"`, "interactive"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Load() error = %q, want it to contain %q", err.Error(), want)
		}
	}
}

func TestLoadDoesNotApplyActionGrammarToRegisteredCommands(t *testing.T) {
	contents := "profiles:\n  - name: quoted\n    registered_commands:\n" +
		"      - 'echo \"hi\"'\n      - 'ls | wc'\n"
	got, err := config.Load(writeConfig(t, contents))
	if err != nil {
		t.Fatalf("Load() error = %v, want registered commands to keep their existing matching rules", err)
	}
	for _, invocation := range []string{`echo "hi"`, "ls | wc"} {
		profile, err := got.ProfileFor(invocation)
		if err != nil {
			t.Errorf("ProfileFor(%q) error = %v, want match", invocation, err)
			continue
		}
		if profile.Name != "quoted" {
			t.Errorf("ProfileFor(%q) profile = %q, want %q", invocation, profile.Name, "quoted")
		}
	}
}

func TestLoadFailsFastOnFirstInvalidCommand(t *testing.T) {
	contents := "profiles:\n  - name: a\n    key_bindings:\n" +
		"      - key: d\n        command: echo $00\n" +
		"      - key: pgdn\n        command: rm $0\n"
	_, err := config.Load(writeConfig(t, contents))
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	if !strings.Contains(err.Error(), `key binding 0 (key "d")`) {
		t.Errorf("Load() error = %q, want the first error (binding 0 command)", err.Error())
	}
	if strings.Contains(err.Error(), "pgdn") {
		t.Errorf("Load() error = %q, want only the first error reported", err.Error())
	}
}

func TestLoadPreservesCurrentConfig(t *testing.T) {
	got, err := config.Load(filepath.Join("..", "..", "config.yml"))
	if err != nil {
		t.Fatalf("Load() error = %v, want the current config.yml to keep loading", err)
	}

	want := config.Config{Profiles: []config.Profile{
		{
			Name:               "ls",
			RegisteredCommands: []string{"ls -1", "ls -a", "ls"},
			KeyBindings: []config.KeyBinding{
				{Key: "d", Label: strptr("delete"), Command: "rm -rf $0", Confirm: true},
				{Key: "o", Label: strptr("open"), Command: "open $0"},
				{Key: "u", Label: strptr("move"), Command: "cd $0"},
			},
		},
		{
			Name:               "ls -l",
			RegisteredCommands: []string{"ls -al", "ls -l"},
			KeyBindings: []config.KeyBinding{
				{Key: "d", Label: strptr("rm -rf $8"), Command: "rm -rf $8", Confirm: true},
				{Key: "o", Label: strptr("nano $8"), Command: "nano $8", Interactive: true},
				{Key: "u", Label: strptr("cd $8"), Command: "cd $8"},
			},
			LinesToSkip: 1,
		},
		{
			Name:               "podman ps",
			RegisteredCommands: []string{"podman ps", "podman ps -a"},
			KeyBindings: []config.KeyBinding{
				{Key: "d", Label: strptr("podman rm ${0}"), Command: "podman rm ${0}", Confirm: true},
			},
			LinesToSkip: 1,
			ShowHeader:  true,
		},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %#v, want %#v", got, want)
	}

	profile, err := got.ProfileFor("ls -l")
	if err != nil {
		t.Fatalf("ProfileFor() error = %v", err)
	}
	if profile.Name != "ls -l" {
		t.Errorf("ProfileFor() profile = %q, want %q", profile.Name, "ls -l")
	}
}

func TestLoadShowHeader(t *testing.T) {
	path := writeConfig(t, "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n    lines_to_skip: 1\n    show_header: true\n")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !cfg.Profiles[0].ShowHeader {
		t.Error("ShowHeader = false, want true for show_header: true")
	}

	plain := writeConfig(t, "profiles:\n  - name: ls\n    registered_commands:\n      - ls\n    lines_to_skip: 1\n")
	cfg, err = config.Load(plain)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Profiles[0].ShowHeader {
		t.Error("ShowHeader = true, want false when show_header is omitted")
	}
}
