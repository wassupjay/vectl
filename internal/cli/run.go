package cli

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/devbot"
	"github.com/wassupjay/vectl/internal/engine"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

// consoleSink logs engine events to stdout.
type consoleSink struct{}

func (consoleSink) Event(kind, msg string) {
	fmt.Printf("[%s] %s\n", kind, msg)
}

// fileSink appends engine events to run.log (used by detached voice runs).
type fileSink struct{ f *os.File }

func (s fileSink) Event(kind, msg string) {
	fmt.Fprintf(s.f, "%s [%s] %s\n", time.Now().Format(time.RFC3339), kind, msg)
}

func cmdRun(args []string) (int, error) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	detach := fs.Bool("detach", false, "spawn a detached child and return immediately (used by wire-pod voice hook)")
	skip := fs.Bool("skip-unsupported", false, "skip dev-only steps instead of failing")
	detached := fs.Bool("detached-child", false, "internal: marks the spawned child")
	if err := parseFlags(fs, args); err != nil {
		return ExitConfig, err
	}
	if fs.NArg() != 1 {
		return ExitConfig, fmt.Errorf("usage: vectl run NAME [--detach] [--skip-unsupported]")
	}
	name := fs.Arg(0)

	if *detach {
		// Re-exec ourselves detached so wire-pod's exec hook returns instantly
		// and never blocks intent processing.
		exe, err := os.Executable()
		if err != nil {
			return ExitConfig, err
		}
		childArgs := []string{"run", "--detached-child", name}
		if *skip {
			childArgs = append(childArgs, "--skip-unsupported")
		}
		cmd := exec.Command(exe, childArgs...)
		cmd.Stdout = nil
		cmd.Stderr = nil
		if err := cmd.Start(); err != nil {
			return ExitConfig, err
		}
		_ = cmd.Process.Release()
		return ExitOK, nil
	}

	var sink engine.EventSink = consoleSink{}
	if *detached {
		dir, err := config.Dir()
		if err == nil {
			if f, err := os.OpenFile(filepath.Join(dir, "run.log"),
				os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				defer f.Close()
				sink = fileSink{f}
			}
		}
	}

	return runRoutine(name, engine.Options{SkipUnsupported: *skip}, sink)
}

func cmdTest(args []string) (int, error) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "validate and print steps without touching the robot")
	skip := fs.Bool("skip-unsupported", false, "skip dev-only steps instead of failing")
	if err := parseFlags(fs, args); err != nil {
		return ExitConfig, err
	}
	if fs.NArg() != 1 {
		return ExitConfig, fmt.Errorf("usage: vectl test NAME [--dry-run]")
	}
	return runRoutine(fs.Arg(0), engine.Options{DryRun: *dryRun, SkipUnsupported: *skip}, consoleSink{})
}

func runRoutine(name string, opts engine.Options, sink engine.EventSink) (int, error) {
	cfg, err := config.Load()
	if err != nil {
		return ExitConfig, err
	}
	r, err := routine.LoadFile(filepath.Join(cfg.RoutinesDir, name+".yaml"))
	if err != nil {
		if os.IsNotExist(err) {
			return ExitValidation, fmt.Errorf("no routine %q in %s (see `vectl list`)", name, cfg.RoutinesDir)
		}
		return ExitValidation, err
	}

	eng := &engine.Engine{
		WP:   wirepod.New(cfg.WirepodURL, cfg.Robot.Serial),
		Sink: sink,
		Opts: opts,
	}
	if cfg.Robot.DevServer {
		eng.Dev = devbot.New(cfg.Robot.IP)
	}
	if err := eng.Run(r); err != nil {
		return ExitStepFailure, err
	}
	return ExitOK, nil
}
