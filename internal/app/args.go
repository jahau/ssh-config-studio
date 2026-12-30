package app

import (
	"errors"
	"flag"
	"io"
)

// Usage is the text of --help.
const Usage = `Usage:
  ssh-config-studio [--home FOLDER] [CONFIG]
  ssh-config-studio --compare BEFORE AFTER

CONFIG is an OpenSSH client configuration. BEFORE and AFTER are configurations or saved snapshots.
Without arguments the application starts empty.

  --home FOLDER   what "~" stands for (default: the folder above .ssh, or your home folder)
  --smoke-test    open the window, wait until the interface works, and quit
  --version       print the version
`

// Arguments are the parsed command line.
type Arguments struct {
	Config, Home, Before, After string
	SmokeTest, Version          bool
}

// ParseArguments reads the command line without the name of the program.
func ParseArguments(args []string) (Arguments, error) {
	var a Arguments
	var compare bool
	f := flag.NewFlagSet("ssh-config-studio", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&a.Home, "home", "", "")
	f.BoolVar(&compare, "compare", false, "")
	f.BoolVar(&a.SmokeTest, "smoke-test", false, "")
	f.BoolVar(&a.Version, "version", false, "")
	if err := f.Parse(args); err != nil {
		return a, err
	}
	rest := f.Args()
	switch {
	case compare && len(rest) == 2:
		a.Before, a.After = rest[0], rest[1]
	case compare:
		return a, errors.New("--compare needs two files")
	case len(rest) > 1:
		return a, errors.New("only one configuration can be opened")
	case len(rest) == 1:
		a.Config = rest[0]
	}
	return a, nil
}
