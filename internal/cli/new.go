package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/routine"
)

func cmdNew(args []string) (int, error) {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	template := fs.String("template", "blank", "template to start from (blank, hi-five, spin, greet)")
	if err := parseFlags(fs, args); err != nil {
		return ExitConfig, err
	}
	if fs.NArg() != 1 {
		return ExitConfig, fmt.Errorf("usage: vectl new NAME [--template NAME]")
	}
	name := fs.Arg(0)

	cfg, err := config.Load()
	if err != nil {
		return ExitConfig, err
	}
	data, err := routine.Template(*template)
	if err != nil {
		return ExitConfig, fmt.Errorf("unknown template %q", *template)
	}
	path := filepath.Join(cfg.RoutinesDir, name+".yaml")
	if _, err := os.Stat(path); err == nil {
		return ExitConfig, fmt.Errorf("%s already exists", path)
	}
	if _, err := routine.Parse(name, data); err != nil {
		return ExitValidation, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return ExitConfig, err
	}
	fmt.Printf("Created %s — edit it, then `vectl test %s` and `vectl sync`.\n", path, name)
	return ExitOK, nil
}
