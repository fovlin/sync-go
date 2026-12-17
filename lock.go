package main

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	lockPortBase  = 40000
	lockPortRange = 20000
)

var errLocked = errors.New("already running")

type Lock struct {
	listener net.Listener
	path     string
}

func workspaceLock() (string, int, error) {
	root, err := os.Getwd()
	if err != nil {
		return "", 0, err
	}
	sum := sha256.Sum256([]byte(root))
	port := lockPortBase + int(binary.BigEndian.Uint16(sum[:2]))%lockPortRange
	return filepath.Join(root, "lock.pid"), port, nil
}

func listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func acquire() (*Lock, error) {
	path, port, err := workspaceLock()
	if err != nil {
		return nil, err
	}
	listener, err := listen(port)
	if err != nil {
		return nil, errLocked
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

func removePid() error {
	path, _, err := workspaceLock()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func isRunning() (int, bool, error) {
	path, port, err := workspaceLock()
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
