package config_test

import (
	"os"
	"path/filepath"
	"reflect"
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
