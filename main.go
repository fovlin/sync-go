package main

import (
	"fmt"
	"os"

	"acovia.net/sync-go/internal/record"
	"github.com/fovlin/opt"
)

const (
	programName = "sync-go"
	version     = "0.1.0"
)

var (
	configFile string
	nowFlag    bool
	foreground bool
	command    string
)

func main() {
	if err := initProgram(); err != nil {
		record.Error(err)
	}
	if command != "stop" && command != "reload" {
		if err := ensureConfig(configFile); err != nil {
			record.Error(err)
		}
	}

	switch command {
	case "stop":
		if err := stop(configFile); err != nil {
			record.Error(err)
		}
		return
	case "reload":
		if err := reload(configFile, nowFlag); err != nil {
			record.Error(err)
		}
		return
	}

	if !foreground {
		if err := daemonize(configFile, nowFlag); err != nil {
			record.Error(err)
		}
		return
	}

	role, err := configRole(configFile)
	if err != nil {
		record.Error(err)
	}
	lock, err := acquire(role)
	if err != nil {
		record.Error(err)
	}
	defer lock.release()

	app, err := LoadApp(".", configFile)
	if err != nil {
		record.Error(err)
	}
	if app.Role == "server" {
		if err := runServer(app.Servers); err != nil {
			record.Error(err)
		}
		return
	}
	for index := range app.Clients {
		client := &app.Clients[index]
		go func() {
			if err := runClient(client, nowFlag); err != nil {
				record.Warn(err)
			}
		}()
	}
	select {}
}

func initProgram() error {
	opt.StringVar(&configFile, "c", "config", defaultConfigFile)
	opt.BoolSwitch(&nowFlag, "", "now")
	opt.BoolFunc("h", "help", func() {
		record.Print(helpText)
		os.Exit(0)
	})
	opt.BoolFunc("v", "version", func() {
		record.Println(programName, version)
		os.Exit(0)
	})

	if err := opt.Parse(); err != nil {
		return err
	}

	args := opt.Args()
	if len(args) == 0 {
		return nil
	}
	if len(args) == 1 {
		switch args[0] {
		case "run":
			foreground = true
			return nil
		case "stop":
			command = "stop"
			return nil
		case "reload":
			command = "reload"
			return nil
		}
	}
	return fmt.Errorf("unexpected argument: %s", args[0])
}
