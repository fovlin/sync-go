package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type App struct {
	Root       string
	ConfigPath string
	IsServer   bool

	Config  Config
	Servers ServerConfig
	Dir     string
}

func LoadApp(projectRoot, configFile string) (*App, error) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}
	if configFile == "" {
		configFile = defaultConfigFile
	}

	path := configFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	absolute, err := filepath.Abs(path)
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

	app := &App{Root: root, ConfigPath: absolute}

	var servers ServerConfig
	if err := json.Unmarshal(data, &servers); err == nil {
		if err := prepareServerConfig(&servers, root); err != nil {
			return nil, fmt.Errorf("%s: %w", absolute, err)
		}
		app.IsServer = true
		app.Servers = servers
		return app, nil
	}

	config := defaults()
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parse %s: %w", absolute, err)
	}
	config.applyDefaults()
	if err := config.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", absolute, err)
	}

	app.Config = config
	app.Dir = config.Dir
	if !filepath.IsAbs(app.Dir) {
		app.Dir = filepath.Join(root, app.Dir)
	}
	return app, nil
}

func (app *App) serverEntry(name string) (ServerEntry, error) {
	for _, entry := range app.Servers {
		if entry.Name == name {
			return entry, nil
		}
	}
	return ServerEntry{}, fmt.Errorf("unknown client: %s", name)
}
