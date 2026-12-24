package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/Spacelocust/lazycli/internal/action"
)

type KeyBinding struct {
	Key         string  `yaml:"key"`
	Label       *string `yaml:"label"`
	Command     string  `yaml:"command"`
	Confirm     bool    `yaml:"confirm"`
	Interactive bool    `yaml:"interactive"`
}

// LabelOrCommand is the single source of the pinned rule "a blank label
// falls back to the command text". It returns the effective label — the
// label text verbatim when label is present and non-blank, otherwise the
// command text — and present reports whether the label itself was present
// and non-blank. Every site that stores or displays a Key binding label
// derives from this one rule so the sites cannot drift: the strict loader's
// fallback, the mutation's node builder, and the guided-creation label
// handling, summary snippet, and taken-keys display.
func LabelOrCommand(label *string, command string) (effective string, present bool) {
	if label != nil && strings.TrimSpace(*label) != "" {
		return *label, true
	}
	return command, false
}

type Profile struct {
	Name               string       `yaml:"name"`
	RegisteredCommands []string     `yaml:"registered_commands"`
	KeyBindings        []KeyBinding `yaml:"key_bindings"`
	LinesToSkip        int          `yaml:"lines_to_skip"`
	ShowHeader         bool         `yaml:"show_header"`
}

type Config struct {
	Profiles []Profile `yaml:"profiles"`
}

// rawConfig mirrors Config for strict decoding. Optional booleans keep their
// raw YAML nodes so that only the exact lowercase true/false spellings are
// accepted and every rejection can report its Profile and Key binding context.
type rawConfig struct {
	Profiles []rawProfile `yaml:"profiles"`
}

type rawProfile struct {
	Name               string          `yaml:"name"`
	RegisteredCommands []string        `yaml:"registered_commands"`
	KeyBindings        []rawKeyBinding `yaml:"key_bindings"`
	LinesToSkip        int             `yaml:"lines_to_skip"`
	ShowHeader         bool            `yaml:"show_header"`
}

type rawKeyBinding struct {
	Key         string    `yaml:"key"`
	Label       *string   `yaml:"label"`
	Command     string    `yaml:"command"`
	Confirm     yaml.Node `yaml:"confirm"`
	Interactive yaml.Node `yaml:"interactive"`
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

// readError wraps err with the pinned read-failure context. It is the single
// source of the "read config" text for every loader in the package.
func readError(path string, err error) error {
	return fmt.Errorf("read config %q: %w", path, err)
}

// parseError wraps err with the pinned parse-failure context. It is the
// single source of the "parse config" text for every loader in the package.
func parseError(path string, err error) error {
	return fmt.Errorf("parse config %q: %w", path, err)
}

// readAndParse is the strict-load body shared by Load and LoadFile: read the
// file and strict-parse it, wrapping failures with the pinned error texts so
// each text has exactly one source. The exact bytes read are returned
// alongside the Config so LoadFile can retain them as the mutation's
// byte-compare baseline.
func readAndParse(path string) ([]byte, Config, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, Config{}, readError(path, err)
	}

	cfg, err := parse(contents)
	if err != nil {
		return nil, Config{}, parseError(path, err)
	}

	return contents, cfg, nil
}

func Load(path string) (Config, error) {
	_, cfg, err := readAndParse(path)
	return cfg, err
}

// parse strictly decodes the first YAML document: unknown fields, duplicate
// mapping keys, and any second or trailing document are rejected. Empty input
// keeps the zero-Config behavior.
func parse(contents []byte) (Config, error) {
	var raw rawConfig
	decoder := yaml.NewDecoder(bytes.NewReader(contents))
	decoder.KnownFields(true)
	if err := decoder.Decode(&raw); err != nil {
		if errors.Is(err, io.EOF) {
			return Config{}, nil
		}
		return Config{}, err
	}

	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return Config{}, errors.New("multiple YAML documents are not allowed")
		}
		return Config{}, fmt.Errorf("trailing content after first document: %w", err)
	}

	return convert(raw)
}

func convert(raw rawConfig) (Config, error) {
	var cfg Config
	if raw.Profiles != nil {
		cfg.Profiles = make([]Profile, 0, len(raw.Profiles))
	}
	seenCommands := make(map[string]bool)
	for i, rp := range raw.Profiles {
		profile := Profile{
			Name:               rp.Name,
			RegisteredCommands: rp.RegisteredCommands,
			LinesToSkip:        rp.LinesToSkip,
			ShowHeader:         rp.ShowHeader,
		}
		if profile.LinesToSkip < 0 {
			return Config{}, profileError(i, rp.Name, "lines_to_skip",
				errors.New("must not be negative"))
		}
		for _, registered := range rp.RegisteredCommands {
			normalized := normalize(registered)
			if seenCommands[normalized] {
				return Config{}, profileError(i, rp.Name, "registered_commands",
					fmt.Errorf("duplicate registered command %q", normalized))
			}
			seenCommands[normalized] = true
		}
		if rp.KeyBindings != nil {
			profile.KeyBindings = make([]KeyBinding, 0, len(rp.KeyBindings))
		}
		seenKeys := make(map[string]bool)
		for j, rb := range rp.KeyBindings {
			binding := KeyBinding{Key: rb.Key, Label: rb.Label, Command: rb.Command}

			if err := validateKey(rb.Key); err != nil {
				return Config{}, bindingError(i, rp.Name, j, rb.Key, "key", err)
			}
			if seenKeys[rb.Key] {
				return Config{}, bindingError(i, rp.Name, j, rb.Key, "key",
					fmt.Errorf("duplicate key %q in profile", rb.Key))
			}
			seenKeys[rb.Key] = true

			confirm, err := optionalBool(rb.Confirm)
			if err != nil {
				return Config{}, bindingError(i, rp.Name, j, rb.Key, "confirm", err)
			}
			binding.Confirm = confirm

			interactive, err := optionalBool(rb.Interactive)
			if err != nil {
				return Config{}, bindingError(i, rp.Name, j, rb.Key, "interactive", err)
			}
			binding.Interactive = interactive

			if err := action.ValidateBinding(action.Binding{Command: rb.Command, Interactive: interactive}); err != nil {
				return Config{}, bindingError(i, rp.Name, j, rb.Key, "command", err)
			}

			// The pinned fallback: a nil or blank label becomes the command
			// text. LabelOrCommand is the single source of that rule.
			if label, present := LabelOrCommand(binding.Label, binding.Command); !present {
				binding.Label = &label
			}

			profile.KeyBindings = append(profile.KeyBindings, binding)
		}
		cfg.Profiles = append(cfg.Profiles, profile)
	}
	return cfg, nil
}

// curatedKeys are the exact named keys a Key binding may use, matching their
// Bubble Tea names. Matching is case-sensitive; pgdown is the key name, pgdn
// is help text only.
var curatedKeys = map[string]bool{
	"enter": true, "esc": true, "tab": true, "shift+tab": true, "backspace": true,
	"up": true, "down": true, "left": true, "right": true,
	"home": true, "end": true, "pgup": true, "pgdown": true,
	"delete": true, "insert": true,
	"f1": true, "f2": true, "f3": true, "f4": true, "f5": true, "f6": true,
	"f7": true, "f8": true, "f9": true, "f10": true, "f11": true, "f12": true,
}

// ValidateKey reports whether key is a valid Key binding key under exactly
// the load-time rule: one Unicode-printable, non-whitespace UTF-8 rune or an
// exact curated key name, with ctrl+c globally reserved. The guided creation
// flow reuses it so prompt-time and load-time validation cannot drift.
func ValidateKey(key string) error {
	return validateKey(key)
}

// validateKey accepts exactly one Unicode-printable, non-whitespace UTF-8 rune
// or an exact curated key name. Only ctrl+c is globally reserved.
func validateKey(key string) error {
	if key == "ctrl+c" {
		return fmt.Errorf("key %q is globally reserved", key)
	}
	if curatedKeys[key] {
		return nil
	}
	if key == "" {
		return errors.New("key must not be empty")
	}
	if !utf8.ValidString(key) {
		return fmt.Errorf("key %q is not valid UTF-8", key)
	}
	if utf8.RuneCountInString(key) != 1 {
		return fmt.Errorf("key %q must be a single printable character or a curated key name", key)
	}
	r, _ := utf8.DecodeRuneInString(key)
	if unicode.IsSpace(r) {
		return fmt.Errorf("key %q must not be whitespace", key)
	}
	if !unicode.IsPrint(r) {
		return fmt.Errorf("key %q must be a printable character", key)
	}
	return nil
}

// optionalBool interprets an optional YAML boolean node: omitted or null
// defaults to false, and only the exact lowercase spellings true and false
// are accepted explicitly.
func optionalBool(node yaml.Node) (bool, error) {
	if node.IsZero() || node.Tag == "!!null" {
		return false, nil
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!bool" && (node.Value == "true" || node.Value == "false") {
		return node.Value == "true", nil
	}
	return false, errors.New("must be exactly true or false")
}

func profileError(index int, name, field string, reason error) error {
	return fmt.Errorf("profile %d %q field %q: %s", index, name, field, reason)
}

func bindingError(profileIndex int, profileName string, bindingIndex int, key, field string, reason error) error {
	return fmt.Errorf("profile %d %q key binding %d (key %q) field %q: %s",
		profileIndex, profileName, bindingIndex, key, field, reason)
}
