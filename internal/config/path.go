package config

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// EnvOverride is the environment variable naming an explicit Config file
// path. It wins over the default Global config location for every command
// that reads or resolves the Config.
const EnvOverride = "LAZYCLI_CONFIG"

// ResolvePath returns the Global config path: the LAZYCLI_CONFIG value when
// set, otherwise <OS user config dir>/lazycli/config.yml (XDG on Linux,
// Application Support on macOS, %AppData% on Windows; the filename stays
// config.yml).
//
// A relative override is returned verbatim: file access resolves it against
// the invocation directory (the process working directory, which lazycli
// never changes), and user-facing messages name the value as given. An empty
// or whitespace-only override is treated as unset.
//
// getenv and userConfigDir are the injectable doubles behind the run(args)
// seam; production passes os.Getenv and os.UserConfigDir.
func ResolvePath(getenv func(string) string, userConfigDir func() (string, error)) (string, error) {
	if value := getenv(EnvOverride); strings.TrimSpace(value) != "" {
		return value, nil
	}

	dir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve config path: %w", err)
	}
	return filepath.Join(dir, "lazycli", "config.yml"), nil
}

// noConfigError is the pinned first-run error for a missing Global config.
// LoadGlobal and LoadGlobalFile share it so the text has exactly one source.
func noConfigError(path string) error {
	return fmt.Errorf("no config found at %s; run %q to create one", path, "lazycli config edit")
}

// LoadGlobal resolves the Global config path and loads it with the strict
// loader. A missing file fails with the pinned first-run error pointing at
// "lazycli config edit"; every other failure keeps the Load error text, so
// empty and invalid semantics are unchanged apart from the path named.
func LoadGlobal(getenv func(string) string, userConfigDir func() (string, error)) (Config, error) {
	path, err := ResolvePath(getenv, userConfigDir)
	if err != nil {
		return Config{}, err
	}

	cfg, err := Load(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, noConfigError(path)
	}
	if err != nil {
		return Config{}, err
	}
	return cfg, nil
}
