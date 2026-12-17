package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"
)

const (
	defaultConfigFile = "config/sync.json"
	defaultAddr       = "127.0.0.1"
	defaultPort       = 7280
	defaultDir        = "data"
	defaultInterval   = "30m"
)

type Config struct {
	Role     string   `json:"role"`
	Name     string   `json:"name"`
	Addr     string   `json:"addr"`
	Port     int      `json:"port"`
	Dir      string   `json:"dir"`
	Token    string   `json:"token"`
	Interval string   `json:"interval"`
	Ignore   []string `json:"ignore"`
	Delete   bool     `json:"delete"`
}

func defaults() Config {
	return Config{
		Role:     "client",
		Addr:     defaultAddr,
		Port:     defaultPort,
		Dir:      defaultDir,
		Interval: defaultInterval,
		Ignore:   []string{},
	}
}

func loadConfig(projectRoot, configFile string) (Config, string, error) {
	if configFile == "" {
		configFile = defaultConfigFile
	}

	path := configFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(projectRoot, path)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Config{}, "", fmt.Errorf("config path: %w", err)
	}

	data, err := os.ReadFile(absolute)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, absolute, fmt.Errorf("no %s: create it to get started", filepath.Base(absolute))
		}
		return Config{}, absolute, fmt.Errorf("read config: %w", err)
	}

	config := defaults()
	if err := json.Unmarshal(data, &config); err != nil {
		return Config{}, absolute, fmt.Errorf("parse %s: %w", absolute, err)
	}

	config.applyDefaults()
	if err := config.validate(); err != nil {
		return Config{}, absolute, fmt.Errorf("%s: %w", absolute, err)
	}

	return config, absolute, nil
}

func (config *Config) applyDefaults() {
	config.Role = firstNonEmpty(config.Role, "client")
	config.Addr = firstNonEmpty(config.Addr, defaultAddr)
	config.Dir = firstNonEmpty(config.Dir, defaultDir)
	config.Interval = firstNonEmpty(config.Interval, defaultInterval)
	config.Token = strings.TrimSpace(config.Token)
	config.Name = strings.TrimSpace(config.Name)
	if config.Port == 0 {
		config.Port = defaultPort
	}
	if config.Ignore == nil {
		config.Ignore = []string{}
	}
}

func (config Config) validate() error {
	if config.Role != "server" && config.Role != "client" {
		return fmt.Errorf("role must be server or client")
	}
	if config.Port < 1 || config.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	if config.Token == "" {
		return fmt.Errorf("token is required")
	}
	if config.Role == "client" && config.Name == "" {
		return fmt.Errorf("name is required for client")
	}
	if config.Name != "" && !safeName(config.Name) {
		return fmt.Errorf("name contains unsupported characters")
	}
	if _, err := config.duration(); err != nil {
		return fmt.Errorf("interval: %w", err)
	}
	return nil
}

func (config Config) duration() (time.Duration, error) {
	value, err := time.ParseDuration(config.Interval)
	if err != nil {
		return 0, err
	}
	if value <= 0 {
		return 0, fmt.Errorf("must be positive")
	}
	return value, nil
}

func safeName(name string) bool {
	if name == "" {
		return false
	}
	for _, char := range name {
		if !unicode.IsLetter(char) && !unicode.IsDigit(char) && char != '-' && char != '_' {
			return false
		}
	}
	return true
}

func dataDir() (string, error) {
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("AppData")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	default:
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "sync-go"), nil
}

func firstNonEmpty(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}
