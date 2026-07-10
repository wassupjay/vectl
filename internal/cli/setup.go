package cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/devbot"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

func cmdSetup(args []string) (int, error) {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	wirepodURL := fs.String("wirepod", "http://localhost:8080", "wire-pod base URL")
	if err := parseFlags(fs, args); err != nil {
		return ExitConfig, err
	}

	cfg := config.Defaults()
	cfg.WirepodURL = *wirepodURL

	fmt.Printf("Looking for wire-pod at %s ... ", cfg.WirepodURL)
	wp := wirepod.New(cfg.WirepodURL, "")
	info, err := wp.GetSDKInfo()
	if err != nil {
		fmt.Println("not found")
		return ExitConnectivity, fmt.Errorf("cannot reach wire-pod at %s — is the WirePod app running? (%v)", cfg.WirepodURL, err)
	}
	fmt.Println("found")

	if len(info.Robots) == 0 {
		return ExitConnectivity, fmt.Errorf("wire-pod knows no robots — pair your Vector with wire-pod first")
	}
	// v1: single robot. Pick the first activated one.
	robot := info.Robots[0]
	for _, r := range info.Robots {
		if r.Activated {
			robot = r
			break
		}
	}
	cfg.Robot.Serial = robot.ESN
	cfg.Robot.IP = robot.IPAddress
	fmt.Printf("Robot: ESN %s @ %s\n", robot.ESN, robot.IPAddress)

	fmt.Print("Testing robot connection ... ")
	wp.Serial = robot.ESN
	if err := wp.ConnTest(); err != nil {
		fmt.Println("FAILED")
		return ExitConnectivity, fmt.Errorf("wire-pod cannot reach the robot: %v", err)
	}
	fmt.Println("ok")

	fmt.Print("Probing dev features (port 8888) ... ")
	cfg.Robot.DevServer = devbot.New(robot.IPAddress).Probe()
	if cfg.Robot.DevServer {
		fmt.Println("available (animations, rainbow eyes, tts unlocked)")
	} else {
		fmt.Println("not available (stock firmware — core steps only)")
	}

	if err := os.MkdirAll(cfg.RoutinesDir, 0o755); err != nil {
		return ExitConfig, err
	}
	seeded, err := routine.SeedExamples(cfg.RoutinesDir)
	if err != nil {
		return ExitConfig, err
	}
	if len(seeded) > 0 {
		fmt.Printf("Seeded example routines in %s: %v\n", cfg.RoutinesDir, seeded)
	}

	if err := cfg.Save(); err != nil {
		return ExitConfig, err
	}
	path, _ := config.Path()
	fmt.Printf("Config written to %s\n\nNext: `vectl sync` to register voice commands, or `vectl test hi-five`.\n", path)

	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if base := filepath.Base(dir); base == "Downloads" || base == "tmp" {
			fmt.Printf("\nNote: vectl is running from %s — move it somewhere permanent before `vectl sync`,\nsince wire-pod will call this exact path for voice commands.\n", dir)
		}
	}
	return ExitOK, nil
}
