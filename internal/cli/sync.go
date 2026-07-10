package cli

import (
	"flag"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

func cmdSync(args []string) (int, error) {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	prune := fs.Bool("prune", false, "remove voice commands whose routine file was deleted")
	dryRun := fs.Bool("dry-run", false, "show what would change without changing it")
	if err := parseFlags(fs, args); err != nil {
		return ExitConfig, err
	}

	cfg, err := config.Load()
	if err != nil {
		return ExitConfig, err
	}
	routines, errs := routine.LoadDir(cfg.RoutinesDir)
	for _, e := range errs {
		fmt.Printf("skipping invalid routine: %v\n", e)
	}

	exe, err := os.Executable()
	if err != nil {
		return ExitConfig, err
	}

	wp := wirepod.New(cfg.WirepodURL, cfg.Robot.Serial)
	existing, err := wp.GetCustomIntents()
	if err != nil {
		return ExitConnectivity, fmt.Errorf("cannot read wire-pod custom intents: %w", err)
	}

	// Index vectl-owned intents by routine name; numbers are 1-based positions.
	type slot struct {
		number int
		intent wirepod.CustomIntent
	}
	owned := map[string]slot{}
	for i, in := range existing {
		if routine.IsVectlIntent(in.Name) {
			owned[strings.TrimPrefix(in.Name, routine.IntentPrefix)] = slot{i + 1, in}
		}
	}

	var added, updated, unchanged int
	seen := map[string]bool{}
	for _, r := range routines {
		seen[r.Name] = true
		desired := wirepod.CustomIntent{
			Name:        routine.IntentName(r.Name),
			Description: r.Description,
			Utterances:  r.Utterances,
			Intent:      cfg.NoopIntent,
			Params:      wirepod.IntentParams{},
			Exec:        exe,
			ExecArgs:    []string{"run", "--detach", r.Name},
		}
		cur, exists := owned[r.Name]
		switch {
		case !exists:
			added++
			fmt.Printf("+ %s (%s)\n", r.Name, strings.Join(r.Utterances, " | "))
			if !*dryRun {
				if err := wp.AddCustomIntent(desired); err != nil {
					return ExitConnectivity, err
				}
			}
		case !sameIntent(cur.intent, desired):
			updated++
			fmt.Printf("~ %s (updated)\n", r.Name)
			if !*dryRun {
				if err := wp.EditCustomIntent(cur.number, desired); err != nil {
					return ExitConnectivity, err
				}
			}
		default:
			unchanged++
		}
	}

	var removed int
	if *prune {
		// Collect orphaned vectl intents; delete highest number first —
		// wire-pod reindexes the array after each removal.
		var orphans []slot
		for name, s := range owned {
			if !seen[name] {
				orphans = append(orphans, s)
			}
		}
		sort.Slice(orphans, func(i, j int) bool { return orphans[i].number > orphans[j].number })
		for _, o := range orphans {
			removed++
			fmt.Printf("- %s (routine file deleted)\n", o.intent.Name)
			if !*dryRun {
				if err := wp.RemoveCustomIntent(o.number); err != nil {
					return ExitConnectivity, err
				}
			}
		}
	}

	suffix := ""
	if *dryRun {
		suffix = " (dry run — nothing changed)"
	}
	fmt.Printf("sync: %d added, %d updated, %d removed, %d unchanged%s\n",
		added, updated, removed, unchanged, suffix)
	if added+updated+removed > 0 && !*dryRun {
		fmt.Println("Say a trigger phrase to Vector to try it (no wire-pod restart needed).")
	}
	return ExitOK, nil
}

// sameIntent compares the fields sync manages.
func sameIntent(a, b wirepod.CustomIntent) bool {
	return a.Name == b.Name &&
		a.Description == b.Description &&
		reflect.DeepEqual(a.Utterances, b.Utterances) &&
		a.Intent == b.Intent &&
		a.Exec == b.Exec &&
		reflect.DeepEqual(a.ExecArgs, b.ExecArgs)
}
