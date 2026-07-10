// Package cli implements vectl's subcommand dispatch using only the stdlib.
package cli

import (
	"fmt"
)

// Exit codes, per docs: 0 ok, 1 config, 2 connectivity, 3 validation, 4 step failure.
const (
	ExitOK           = 0
	ExitConfig       = 1
	ExitConnectivity = 2
	ExitValidation   = 3
	ExitStepFailure  = 4
)

type command struct {
	name  string
	usage string
	run   func(args []string) (int, error)
}

var commands []command

// Main dispatches os.Args[1:] to the matching subcommand.
func Main(args []string, version string) (int, error) {
	commands = []command{
		{"setup", "setup [--wirepod URL]        auto-discover wire-pod + robot, write config", cmdSetup},
		{"new", "new NAME [--template NAME]   scaffold a new routine YAML", cmdNew},
		{"list", "list                          list routines with sync/dev status", cmdList},
		{"test", "test NAME [--dry-run]         validate (and run) a routine with step logging", cmdTest},
		{"run", "run NAME [--detach]           execute a routine", cmdRun},
		{"sync", "sync [--prune] [--dry-run]    register routine utterances as wire-pod voice commands", cmdSync},
		{"ui", "ui [--port 8990]              start the embedded web editor", cmdUI},
		{"doctor", "doctor                        check wire-pod/robot connectivity and config health", cmdDoctor},
	}

	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printUsage(version)
		return ExitOK, nil
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Println("vectl", version)
		return ExitOK, nil
	}
	for _, c := range commands {
		if c.name == args[0] {
			return c.run(args[1:])
		}
	}
	printUsage(version)
	return ExitConfig, fmt.Errorf("unknown command %q", args[0])
}

func printUsage(version string) {
	fmt.Printf(`vectl %s — voice-triggered routines for Vector robots (wire-pod required)

Usage: vectl <command> [flags]

Commands:
`, version)
	for _, c := range commands {
		fmt.Println("  " + c.usage)
	}
	fmt.Println("  version                       print version")
	fmt.Println("\nQuickstart: vectl setup && vectl sync — then say \"Hey Vector, give me a hi five\"")
}
