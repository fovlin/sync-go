package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"acovia.net/sync-go/internal/record"
)

func ensureConfig(configFile string) error {
	path, err := resolveConfigPath(".", configFile)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return runWizard(path)
}

func ask(reader *bufio.Reader, prompt, fallback string) string {
	fmt.Print(prompt)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return fallback
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return fallback
	}
	return line
}

type wizardFile struct {
	Role  string `json:"role"`
	Items []any  `json:"items"`
}

func runWizard(path string) error {
	record.Println("no config found, creating", path)
	reader := bufio.NewReader(os.Stdin)
	role := ask(reader, "role (client/server) [client]: ", "client")
	if role != "client" && role != "server" {
		return fmt.Errorf("role must be client or server")
	}

	root, err := os.Getwd()
	if err != nil {
		return err
	}
	file := wizardFile{Role: role, Items: []any{}}
	for {
		name := ask(reader, "name (blank to finish): ", "")
		if name == "" {
			if len(file.Items) == 0 {
				continue
			}
			break
		}

		if role == "client" {
			config := defaults()
			config.Name = name
			config.Addr = ask(reader, "server address ["+defaultAddr+"]: ", defaultAddr)
			port, err := strconv.Atoi(ask(reader, "server port [7280]: ", "7280"))
			if err != nil {
				return fmt.Errorf("invalid port: %w", err)
			}
			config.Port = port
			config.Dir = ask(reader, "local dir [data]: ", defaultDir)
			config.Token = ask(reader, "token: ", "")
			config.Interval = ask(reader, "interval [30m]: ", defaultInterval)
			config.Ignore = splitList(ask(reader, "ignore patterns (comma separated): ", ""))
			config.Delete = strings.EqualFold(ask(reader, "delete extra files (y/N): ", "N"), "y")
			if err := config.validate(); err != nil {
				return err
			}
			config.Dir = resolveDir(root, config.Dir)
			file.Items = append(file.Items, config)
		} else {
			entry := ServerEntry{
				Name:   name,
				Dir:    ask(reader, "source dir [data]: ", defaultDir),
				Token:  ask(reader, "token: ", ""),
				Ignore: splitList(ask(reader, "ignore patterns (comma separated): ", "")),
			}
			servers := ServerConfig{entry}
			if err := prepareServerConfig(&servers, root); err != nil {
				return err
			}
			file.Items = append(file.Items, servers[0])
		}
	}

	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return err
	}
	record.Println("wrote", path)
	return nil
}

func splitList(value string) []string {
	parts := []string{}
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func resolveDir(root, dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(root, dir)
}
