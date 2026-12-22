package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type KeyBinding struct {
	Key     string  `yaml:"key"`
	Label   *string `yaml:"label"`
	Command string  `yaml:"command"`
	Confirm *bool   `yaml:"confirm"`
}

type Profile struct {
	Name               string       `yaml:"name"`
	RegisteredCommands []string     `yaml:"registered_commands"`
	KeyBindings        []KeyBinding `yaml:"key_bindings"`
	LinesToSkip        int          `yaml:"lines_to_skip"`
}

type Config struct {
	Profiles []Profile `yaml:"profiles"`
}

func (c Config) ProfileFor(invocation string) (Profile, error) {
	normalized := normalize(invocation)
	if normalized == "" {
		return Profile{}, errors.New("no command provided")
	}

	for i := range c.Profiles {
		for _, registered := range c.Profiles[i].RegisteredCommands {
			if normalize(registered) == normalized {
				return c.Profiles[i], nil
			}
		}
	}

	return Profile{}, fmt.Errorf("command not registered: %s", normalized)
}

// shortcut: shell quoting is not preserved, upgrade when registered commands need quoted arguments.
func normalize(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func Load(path string) (Config, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(contents, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}

	for _, profile := range cfg.Profiles {
		if profile.LinesToSkip < 0 {
			return Config{}, fmt.Errorf("parse config %q: profile %q has negative lines_to_skip", path, profile.Name)
		}
	}

	return cfg, nil
}
