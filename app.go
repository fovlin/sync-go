package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type App struct {
	Role    string
	Addr    string
	Port    int
	Clients []Config
	Servers ServerConfig
}

func resolveConfigPath(projectRoot, configFile string) (string, error) {
	if configFile == "" {
		configFile = defaultConfigFile
	}
	path := configFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(projectRoot, path)
	}
	return filepath.Abs(path)
}

func LoadApp(projectRoot, configFile string) (*App, error) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	absolute, err := resolveConfigPath(root, configFile)
	if err != nil {
		return nil, fmt.Errorf("config path: %w", err)
	}

	data, err := os.ReadFile(absolute)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no %s: create it to get started", filepath.Base(absolute))
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	var file ConfigFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", absolute, err)
	}
	if file.Role != "client" && file.Role != "server" {
		return nil, fmt.Errorf("%s: role must be client or server", absolute)
	}
	if len(file.Items) == 0 {
		return nil, fmt.Errorf("%s: no items", absolute)
	}

	app := &App{Role: file.Role, Servers: ServerConfig{}}
	if file.Role == "server" {
		app.Addr = firstNonEmpty(file.Addr, defaultAddr)
		app.Port = file.Port
		if app.Port == 0 {
			app.Port = defaultPort
		}
		if app.Port < 1 || app.Port > 65535 {
			return nil, fmt.Errorf("%s: port must be between 1 and 65535", absolute)
		}
	}

	for index, raw := range file.Items {
		if file.Role == "client" {
			config := defaults()
			if err := json.Unmarshal(raw, &config); err != nil {
				return nil, fmt.Errorf("item %d: %w", index, err)
			}
			config.applyDefaults()
			if err := config.validate(); err != nil {
				return nil, fmt.Errorf("item %d: %w", index, err)
			}
			if !filepath.IsAbs(config.Dir) {
				config.Dir = filepath.Join(root, config.Dir)
			}
			app.Clients = append(app.Clients, config)
		} else {
			entry := ServerEntry{}
			if err := json.Unmarshal(raw, &entry); err != nil {
				return nil, fmt.Errorf("item %d: %w", index, err)
			}
			name := strings.TrimSpace(entry.Name)
			if _, ok := app.Servers[name]; ok {
				return nil, fmt.Errorf("item %d: duplicate name: %s", index, name)
			}
			app.Servers[name] = entry
		}
	}
	if file.Role == "server" {
		if err := prepareServerConfig(app.Servers, root); err != nil {
			return nil, fmt.Errorf("%s: %w", absolute, err)
		}
	}
	return app, nil
}
