package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
)

// TestValidateKey pins the exported key validator used by the guided
// creation prompts: the exact same rule the strict loader applies, so
// prompt-time and load-time validation cannot drift.
func TestValidateKey(t *testing.T) {
	for _, key := range []string{"d", "x", "u", "enter", "esc", "tab", "shift+tab", "backspace",
		"up", "down", "left", "right", "home", "end", "pgup", "pgdown", "delete", "insert",
		"f1", "f12", "é"} {
		if err := config.ValidateKey(key); err != nil {
			t.Errorf("ValidateKey(%q) = %v, want valid", key, err)
		}
	}

	cases := []struct {
		key  string
		want string
	}{
		{"ctrl+c", `key "ctrl+c" is globally reserved`},
		{"", "key must not be empty"},
		{"ab", `key "ab" must be a single printable character or a curated key name`},
		{"pgdn", `key "pgdn" must be a single printable character or a curated key name`},
		{"enter ", `key "enter " must be a single printable character or a curated key name`},
		{" ", `key " " must not be whitespace`},
		{"\t", `key "\t" must not be whitespace`},
	}
	for _, tc := range cases {
		err := config.ValidateKey(tc.key)
		if err == nil || err.Error() != tc.want {
			t.Errorf("ValidateKey(%q) = %v, want exactly %q", tc.key, err, tc.want)
		}
	}
}

func TestValidateKeyIsTheLoadTimeRule(t *testing.T) {
	// A key the validator rejects fails the strict load with the same reason
	// in its Key binding context.
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	contents := "profiles:\n  - name: ls\n    key_bindings:\n      - key: ctrl+c\n        command: rm $0\n"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	validateErr := config.ValidateKey("ctrl+c")
	if validateErr == nil {
		t.Fatal("ValidateKey(ctrl+c) = nil, want the reserved-key error")
	}
	if _, err := config.Load(path); err == nil || !strings.Contains(err.Error(), validateErr.Error()) {
		t.Errorf("Load() error = %v, want it to contain the ValidateKey reason %q", err, validateErr)
	}
}
