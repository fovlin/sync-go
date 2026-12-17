package main

import (
	"path/filepath"
)

type App struct {
	Config

	Root       string
	ConfigPath string
	Dir        string
}

func LoadApp(projectRoot, configFile string) (*App, error) {
	root, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, err
	}

	loaded, path, err := loadConfig(root, configFile)
	if err != nil {
		return nil, err
	}

	app := &App{
		Config:     loaded,
		Root:       root,
		ConfigPath: path,
		Dir:        loaded.Dir,
	}
	if !filepath.IsAbs(app.Dir) {
		app.Dir = filepath.Join(root, app.Dir)
	}

	return app, nil
}
