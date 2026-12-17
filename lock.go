package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	clientLockPort = 40000
	serverLockPort = 40001
)

var errLocked = errors.New("already running")

type Lock struct {
	listener net.Listener
	path     string
}

func listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func lockFor(role string) (string, int, error) {
	dir, err := dataDir()
	if err != nil {
		return "", 0, err
	}
	key, port := "c", clientLockPort
	if role == "server" {
		key, port = "s", serverLockPort
	}
	return filepath.Join(dir, "sync-go-"+key+".pid"), port, nil
}

func acquire(role string) (*Lock, error) {
	path, port, err := lockFor(role)
	if err != nil {
		return nil, err
	}
	listener, err := listen(port)
	if err != nil {
		return nil, errLocked
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		listener.Close()
		return nil, err
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0644); err != nil {
		listener.Close()
		return nil, err
	}
	return &Lock{listener: listener, path: path}, nil
}

func (lock *Lock) release() error {
	err := os.Remove(lock.path)
	closeErr := lock.listener.Close()
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return closeErr
}

func removePid(role string) error {
	path, _, err := lockFor(role)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func isRunning(role string) (int, bool, error) {
	path, port, err := lockFor(role)
	if err != nil {
		return 0, false, err
	}
	probe, err := listen(port)
	if err == nil {
		probe.Close()
		return 0, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, true, nil
		}
		return 0, false, err
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return pid, pid > 0, nil
}
