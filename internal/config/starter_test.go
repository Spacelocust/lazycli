package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
)

// starterV010 is the exact v0.1.0 installer starter, quoted here as an
// independent golden: the Starter config must stay byte-identical to it (one
// ls Profile, one confirmed rm -rf $0 delete Key binding).
const starterV010 = `profiles:
  - name: ls
    registered_commands: [ls]
    key_bindings:
      - key: d
        command: rm -rf $0
        confirm: true
`

func TestStarterByteIdenticalToV010Installer(t *testing.T) {
	if config.Starter != starterV010 {
		t.Errorf("config.Starter = %q, want the byte-identical v0.1.0 installer starter %q", config.Starter, starterV010)
	}
}

func TestStarterLoadsAsMinimalWorkingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(path, []byte(config.Starter), 0o600); err != nil {
		t.Fatalf("writing Starter config: %v", err)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load(Starter) error = %v, want the Starter config to pass strict loading", err)
	}
	if len(cfg.Profiles) != 1 {
		t.Fatalf("Load(Starter) profiles = %d, want exactly one ls Profile", len(cfg.Profiles))
	}
	profile := cfg.Profiles[0]
	if profile.Name != "ls" {
		t.Errorf("profile name = %q, want %q", profile.Name, "ls")
	}
	if len(profile.RegisteredCommands) != 1 || profile.RegisteredCommands[0] != "ls" {
		t.Errorf("registered commands = %v, want [ls]", profile.RegisteredCommands)
	}
	if len(profile.KeyBindings) != 1 {
		t.Fatalf("key bindings = %d, want exactly one delete Key binding", len(profile.KeyBindings))
	}
	binding := profile.KeyBindings[0]
	if binding.Key != "d" {
		t.Errorf("binding key = %q, want %q", binding.Key, "d")
	}
	if binding.Command != "rm -rf $0" {
		t.Errorf("binding command = %q, want %q", binding.Command, "rm -rf $0")
	}
	if !binding.Confirm {
		t.Error("binding confirm = false, want the delete Key binding confirmed")
	}
	if binding.Interactive {
		t.Error("binding interactive = true, want false")
	}
	if binding.Label == nil || *binding.Label != "rm -rf $0" {
		t.Errorf("binding label = %v, want the load-time fallback to the command text", binding.Label)
	}
}
