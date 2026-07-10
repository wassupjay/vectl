package cli

import (
	"fmt"
	"strings"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

func cmdList(args []string) (int, error) {
	cfg, err := config.Load()
	if err != nil {
		return ExitConfig, err
	}
	routines, errs := routine.LoadDir(cfg.RoutinesDir)

	// Best effort: mark which routines are voice-registered.
	synced := map[string]bool{}
	wp := wirepod.New(cfg.WirepodURL, cfg.Robot.Serial)
	if intents, err := wp.GetCustomIntents(); err == nil {
		for _, in := range intents {
			if routine.IsVectlIntent(in.Name) {
				synced[strings.TrimPrefix(in.Name, routine.IntentPrefix)] = true
			}
		}
	}

	if len(routines) == 0 && len(errs) == 0 {
		fmt.Printf("No routines in %s — try `vectl new my-routine`.\n", cfg.RoutinesDir)
		return ExitOK, nil
	}
	fmt.Printf("%-16s %-7s %-7s %s\n", "NAME", "SYNCED", "DEV", "UTTERANCES")
	for _, r := range routines {
		dev := "-"
		if r.NeedsDev() {
			dev = "yes"
		}
		sync := "no"
		if synced[r.Name] {
			sync = "yes"
		}
		fmt.Printf("%-16s %-7s %-7s %s\n", r.Name, sync, dev, strings.Join(r.Utterances, " | "))
	}
	for _, e := range errs {
		fmt.Printf("INVALID: %v\n", e)
	}
	if len(errs) > 0 {
		return ExitValidation, nil
	}
	return ExitOK, nil
}
