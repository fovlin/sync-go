package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"acovia.net/sync-go/internal/record"
)

const (
	logDir        = "logs"
	stopPoll      = 50 * time.Millisecond
	stopPollTries = 50
)

func openLog() (*os.File, error) {
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, err
	}
	name := time.Now().Format("2006-01-02")
	for index := 0; ; index++ {
		suffix := ""
		if index > 0 {
			suffix = fmt.Sprintf("-%d", index)
		}
		file, err := os.OpenFile(filepath.Join(logDir, name+suffix+".log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err == nil {
			return file, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
	}
}

func daemonArgs(executable, configFile string, now bool) []string {
	args := []string{executable, "run", "-c", configFile}
	if now {
		args = append(args, "--now")
	}
	return args
}

func daemonize(configFile string, now bool) error {
	pid, running, err := isRunning()
	if err != nil {
		return err
	}
	if running {
		if pid == 0 {
			return errLocked
		}
		return fmt.Errorf("already running: %d", pid)
	}

	output, err := openLog()
	if err != nil {
		return err
	}
	defer output.Close()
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
		Files: []*os.File{input, output, output},
		Sys:   daemonSys(),
	})
	if err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}
	pid = process.Pid
	if err := process.Release(); err != nil {
		return err
	}
	record.Println("started", pid, "log", output.Name())
	return nil
}

func stop() error {
	pid, err := stopProcesses()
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

func stopProcesses() (int, error) {
	pid, running, err := isRunning()
	if err != nil || !running {
		return 0, err
	}
	if pid <= 0 {
		return 0, fmt.Errorf("cannot determine daemon pid")
	}
	if err := signal(pid); err != nil {
		return 0, err
	}
	if err := removePid(); err != nil {
		return 0, err
	}
	return pid, nil
}

func reload(configFile string, now bool) error {
	if _, err := stopProcesses(); err != nil {
		return err
	}
	for index := 0; index < stopPollTries; index++ {
		_, running, err := isRunning()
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
