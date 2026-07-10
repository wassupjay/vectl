package cli

import (
	"fmt"
	"os"

	"github.com/wassupjay/vectl/internal/config"
	"github.com/wassupjay/vectl/internal/devbot"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

func cmdDoctor(args []string) (int, error) {
	cfg, err := config.Load()
	if err != nil {
		fmt.Println("✗ config:", err)
		return ExitConfig, nil
	}
	fmt.Println("✓ config loaded")
	worst := ExitOK

	wp := wirepod.New(cfg.WirepodURL, cfg.Robot.Serial)
	info, err := wp.GetSDKInfo()
	if err != nil {
		fmt.Printf("✗ wire-pod unreachable at %s — is the WirePod app running?\n", cfg.WirepodURL)
		return ExitConnectivity, nil
	}
	fmt.Printf("✓ wire-pod reachable at %s\n", cfg.WirepodURL)

	// DHCP drift: refresh robot IP from wire-pod's current view.
	for _, r := range info.Robots {
		if r.ESN == cfg.Robot.Serial && r.IPAddress != cfg.Robot.IP {
			fmt.Printf("! robot IP changed %s → %s (updating config)\n", cfg.Robot.IP, r.IPAddress)
			cfg.Robot.IP = r.IPAddress
			_ = cfg.Save()
		}
	}

	if err := wp.ConnTest(); err != nil {
		fmt.Printf("✗ robot %s unreachable via wire-pod: %v\n", cfg.Robot.Serial, err)
		worst = ExitConnectivity
	} else {
		fmt.Printf("✓ robot %s connected\n", cfg.Robot.Serial)
		if bat, err := wp.GetBattery(); err == nil {
			level := map[int]string{1: "LOW", 2: "nominal", 3: "full/charging"}[bat.BatteryLevel]
			charger := ""
			if bat.IsOnChargerPlatform {
				charger = ", on charger"
			}
			fmt.Printf("✓ battery: %s (%.2fV%s)\n", level, bat.BatteryVolts, charger)
			if bat.BatteryLevel == 1 && !bat.IsOnChargerPlatform {
				fmt.Println("! battery low — motion steps may cut out; dock the robot")
			}
		}
	}

	dev := devbot.New(cfg.Robot.IP).Probe()
	if dev != cfg.Robot.DevServer {
		fmt.Printf("! dev server (8888) now %v (config said %v — updating)\n", dev, cfg.Robot.DevServer)
		cfg.Robot.DevServer = dev
		_ = cfg.Save()
	}
	if dev {
		fmt.Println("✓ dev features available (port 8888)")
	} else {
		fmt.Println("- dev features unavailable (stock firmware or robot asleep)")
	}

	routines, errs := routine.LoadDir(cfg.RoutinesDir)
	fmt.Printf("✓ %d routine(s) in %s\n", len(routines), cfg.RoutinesDir)
	for _, e := range errs {
		fmt.Printf("✗ %v\n", e)
		worst = max(worst, ExitValidation)
	}

	// Stale exec path: voice commands break silently if the registered
	// binary path no longer matches this one.
	if intents, err := wp.GetCustomIntents(); err == nil {
		exe, _ := os.Executable()
		for _, in := range intents {
			if routine.IsVectlIntent(in.Name) && in.Exec != "" && in.Exec != exe {
				if _, statErr := os.Stat(in.Exec); statErr != nil {
					fmt.Printf("✗ intent %q points at missing binary %s — run `vectl sync`\n", in.Name, in.Exec)
					worst = max(worst, ExitConfig)
				}
			}
		}
	}

	return worst, nil
}
