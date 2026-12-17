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
)

func main() {
	if err := initProgram(); err != nil {
		record.Error(err)
	}

	app, err := LoadApp(".", configFile)
	if err != nil {
		record.Error(err)
	}

	switch app.Role {
	case "server":
		err = runServer(app)
	case "client":
		err = runClient(app, nowFlag)
	}

	if err != nil {
		record.Error(err)
	}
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

	if err := validateFlagValues(os.Args[1:]); err != nil {
		return err
	}
	return opt.Parse()
}

func validateFlagValues(args []string) error {
	for index, arg := range args {
		if (arg == "-c" || arg == "--config") && index+1 == len(args) {
			return fmt.Errorf("missing value for %s", arg)
		}
	}
	return nil
}
