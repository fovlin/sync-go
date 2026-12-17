package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"acovia.net/sync-go/internal/record"
)

const (
	stopPoll      = 50 * time.Millisecond
	stopPollTries = 50
)

func daemonArgs(executable, configFile string, now bool) []string {
	args := []string{executable, "run", "-c", configFile}
	if now {
		args = append(args, "--now")
	}
	return args
}

func daemonize(configFile string, now bool) error {
	role, err := configRole(configFile)
	if err != nil {
		return err
	}
	pid, running, err := isRunning(role)
	if err != nil {
		return err
	}
	if running {
		if pid == 0 {
			return errLocked
		}
		return fmt.Errorf("already running: %d", pid)
	}

	dir, err := dataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "sync-go.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer logFile.Close()
	input, err := os.Open(os.DevNull)
	if err != nil {
		return err
	}
	defer input.Close()

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	process, err := os.StartProcess(executable, daemonArgs(executable, configFile, now), &os.ProcAttr{
		Files: []*os.File{input, logFile, logFile},
		Sys:   daemonSys(),
	})
	if err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	pid = process.Pid
	if err := process.Release(); err != nil {
		return err
	}
	record.Println("started", pid)
	return nil
}

func stop(configFile string) error {
	pid, err := stopProcesses(configFile)
	if err != nil {
		return err
	}
	if pid == 0 {
		record.Println("not running")
	} else {
		record.Println("stopped", pid)
	}
	return nil
}

func stopProcesses(configFile string) (int, error) {
	role, err := configRole(configFile)
	if err != nil {
		return 0, err
	}
	pid, running, err := isRunning(role)
	if err != nil {
		return 0, err
	}
	if !running {
		return 0, nil
	}
	if pid <= 0 {
		return 0, fmt.Errorf("cannot determine daemon pid")
	}
	if err := signal(pid); err != nil {
		return 0, err
	}
	if err := removePid(role); err != nil {
		return 0, err
	}
	return pid, nil
}

func reload(configFile string, now bool) error {
	role, err := configRole(configFile)
	if err != nil {
		return err
	}
	if _, err := stopProcesses(configFile); err != nil {
		return err
	}
	for index := 0; index < stopPollTries; index++ {
		_, running, err := isRunning(role)
		if err != nil {
			return err
		}
		if !running {
			break
		}
		time.Sleep(stopPoll)
	}
	return daemonize(configFile, now)
}
