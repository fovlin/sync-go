package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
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

func ask(reader *bufio.Reader, prompt, fallback string) (string, error) {
	fmt.Print(prompt)
	line, err := reader.ReadString('\n')
	if err != nil && !(err == io.EOF && line != "") {
		return "", err
	}
	if line = strings.TrimSpace(line); line != "" {
		return line, nil
	}
	return fallback, nil
}

func askPort(reader *bufio.Reader, prompt, fallback string) (int, error) {
	text, err := ask(reader, prompt, fallback)
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(text)
	if err != nil || port < 1 || port > 65535 {
		return 0, fmt.Errorf("invalid port")
	}
	return port, nil
}

func required(reader *bufio.Reader, prompt string) (string, error) {
	for {
		value, err := ask(reader, prompt, "")
		if err != nil {
			return "", err
		}
		if value != "" {
			return value, nil
		}
	}
}

type wizardFile struct {
	Role  string `json:"role"`
	Addr  string `json:"addr,omitempty"`
	Port  int    `json:"port,omitempty"`
	Items []any  `json:"items"`
}

func runWizard(path string) error {
	record.Println("no config found, creating", path)
	reader := bufio.NewReader(os.Stdin)
	role, err := ask(reader, "role (client/server) [client]: ", "client")
	if err != nil {
		return err
	}
	if role != "client" && role != "server" {
		return fmt.Errorf("role must be client or server")
	}

	countText, err := ask(reader, "items [1]: ", "1")
	if err != nil {
		return err
	}
	count, err := strconv.Atoi(countText)
	if err != nil || count < 1 {
		return fmt.Errorf("invalid item count")
	}

	file := wizardFile{Role: role, Items: []any{}}
	if role == "server" {
		file.Addr, err = ask(reader, "listen address [0.0.0.0]: ", "0.0.0.0")
		if err != nil {
			return err
		}
		file.Port, err = askPort(reader, "listen port [7280]: ", "7280")
		if err != nil {
			return err
		}
	}

	root, err := os.Getwd()
	if err != nil {
		return err
	}
	for index := 0; index < count; index++ {
		fmt.Printf("item %d/%d\n", index+1, count)
		name, err := required(reader, "name: ")
		if err != nil {
			return err
		}

		if role == "client" {
			config := defaults()
			config.Name = name
			config.Addr, err = ask(reader, "server address ["+defaultAddr+"]: ", defaultAddr)
			if err != nil {
				return err
			}
			config.Port, err = askPort(reader, "server port [7280]: ", "7280")
			if err != nil {
				return err
			}
			config.Dir, err = ask(reader, "local dir [data]: ", defaultDir)
			if err != nil {
				return err
			}
			config.Token, err = required(reader, "token: ")
			if err != nil {
				return err
			}
			config.Interval, err = ask(reader, "interval [30m]: ", defaultInterval)
			if err != nil {
				return err
			}
			config.Ignore, err = askList(reader, "ignore patterns (comma separated): ")
			if err != nil {
				return err
			}
			config.Delete, err = askBool(reader, "delete extra files (y/N): ")
			if err != nil {
				return err
			}
			if err := config.validate(); err != nil {
				return err
			}
			config.Dir = resolveDir(root, config.Dir)
			file.Items = append(file.Items, config)
		} else {
			dir, err := ask(reader, "source dir [data]: ", defaultDir)
			if err != nil {
				return err
			}
			token, err := required(reader, "token: ")
			if err != nil {
				return err
			}
			ignore, err := askList(reader, "ignore patterns (comma separated): ")
			if err != nil {
				return err
			}
			entry := ServerEntry{Name: name, Dir: dir, Token: token, Ignore: ignore}
			servers := ServerConfig{entry.Name: entry}
			if err := prepareServerConfig(servers, root); err != nil {
				return err
			}
			file.Items = append(file.Items, servers[name])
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

func askList(reader *bufio.Reader, prompt string) ([]string, error) {
	value, err := ask(reader, prompt, "")
	if err != nil {
		return nil, err
	}
	return splitList(value), nil
}

func askBool(reader *bufio.Reader, prompt string) (bool, error) {
	value, err := ask(reader, prompt, "N")
	if err != nil {
		return false, err
	}
	return strings.EqualFold(value, "y"), nil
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
