package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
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
	Name     string   `json:"name"`
	Addr     string   `json:"addr"`
	Port     int      `json:"port"`
	Dir      string   `json:"dir"`
	Token    string   `json:"token"`
	Interval string   `json:"interval"`
	Ignore   []string `json:"ignore"`
	Delete   bool     `json:"delete"`
}

type ServerEntry struct {
	Name   string   `json:"name"`
	Dir    string   `json:"dir"`
	Token  string   `json:"token"`
	Ignore []string `json:"ignore"`
}

type ServerConfig map[string]ServerEntry

type ConfigFile struct {
	Role  string            `json:"role"`
	Addr  string            `json:"addr,omitempty"`
	Port  int               `json:"port,omitempty"`
	Items []json.RawMessage `json:"items"`
}

func defaults() Config {
	return Config{
		Addr:     defaultAddr,
		Port:     defaultPort,
		Dir:      defaultDir,
		Interval: defaultInterval,
		Ignore:   []string{},
	}
}

func (config *Config) applyDefaults() {
	config.Addr = firstNonEmpty(config.Addr, defaultAddr)
	config.Dir = firstNonEmpty(config.Dir, defaultDir)
	config.Interval = firstNonEmpty(config.Interval, defaultInterval)
	config.Name = strings.TrimSpace(config.Name)
	config.Token = strings.TrimSpace(config.Token)
	if config.Port == 0 {
		config.Port = defaultPort
	}
	if config.Ignore == nil {
		config.Ignore = []string{}
	}
}

func (config Config) validate() error {
	if config.Name == "" {
		return fmt.Errorf("name is required")
	}
	if !safeName(config.Name) {
		return fmt.Errorf("name contains unsupported characters")
	}
	if config.Token == "" {
		return fmt.Errorf("token is required")
	}
	if config.Port < 1 || config.Port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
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

func prepareServerConfig(servers ServerConfig, root string) error {
	for name, entry := range servers {
		entry.Name = strings.TrimSpace(name)
		entry.Dir = strings.TrimSpace(entry.Dir)
		entry.Token = strings.TrimSpace(entry.Token)
		if !safeName(name) {
			return fmt.Errorf("invalid name: %s", name)
		}
		if entry.Dir == "" {
			return fmt.Errorf("%s: dir is required", name)
		}
		if entry.Token == "" {
			return fmt.Errorf("%s: token is required", name)
		}
		if !filepath.IsAbs(entry.Dir) {
			entry.Dir = filepath.Join(root, entry.Dir)
		}
		if entry.Ignore == nil {
			entry.Ignore = []string{}
		}
		servers[name] = entry
	}
	return nil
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

func firstNonEmpty(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}
