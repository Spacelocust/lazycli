package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	AppName    string
	ConfigDir  string
	DataDir    string
	LogLevel   string
	APIBaseURL string
}

func Load() *Config {
	homeDir, _ := os.UserHomeDir()

	return &Config{
		AppName:    "myapp",
		ConfigDir:  filepath.Join(homeDir, ".config", "myapp"),
		DataDir:    filepath.Join(homeDir, ".local", "share", "myapp"),
		LogLevel:   getEnv("LOG_LEVEL", "info"),
		APIBaseURL: getEnv("API_BASE_URL", "https://api.example.com"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func (c *Config) EnsureDirs() error {
	dirs := []string{c.ConfigDir, c.DataDir}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return err
		}
	}
	return nil
}
