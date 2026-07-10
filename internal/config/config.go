// Package config handles vectl's persistent configuration, stored in the
// OS user config dir (e.g. ~/Library/Application Support/vectl/config.yaml).
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Robot describes the single configured Vector robot.
type Robot struct {
	Serial    string `yaml:"serial"`
	IP        string `yaml:"ip"`
	DevServer bool   `yaml:"dev_server"` // port 8888 reachable (WireOS / dev-unlocked)
}

// Config is the on-disk vectl configuration.
type Config struct {
	WirepodURL  string `yaml:"wirepod_url"`
	Robot       Robot  `yaml:"robot"`
	RoutinesDir string `yaml:"routines_dir"`
	NoopIntent  string `yaml:"noop_intent"`
}

// Defaults returns a config with sane defaults filled in.
func Defaults() Config {
	home, _ := os.UserHomeDir()
	return Config{
		WirepodURL:  "http://localhost:8080",
		RoutinesDir: filepath.Join(home, "vectl", "routines"),
		NoopIntent:  "intent_vectl_noop",
	}
}

// Dir returns the vectl config directory, creating it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine user config dir: %w", err)
	}
	dir := filepath.Join(base, "vectl")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// Path returns the config file path.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads the config file. Returns an error telling the user to run
// `vectl setup` if the file does not exist.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Config{}, fmt.Errorf("no config found — run `vectl setup` first")
		}
		return Config{}, err
	}
	cfg := Defaults()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}
	cfg.RoutinesDir = ExpandHome(cfg.RoutinesDir)
	return cfg, nil
}

// Save writes the config file.
func (c Config) Save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ExpandHome expands a leading ~ in a path.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
		}
	}
	return p
}
