package routine

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed templates/*.yaml
var templates embed.FS

// IntentPrefix marks custom intents owned by vectl in wire-pod;
// sync never touches intents without it.
const IntentPrefix = "vectl:"

// IsVectlIntent reports whether a wire-pod intent name is vectl-owned.
func IsVectlIntent(name string) bool {
	return strings.HasPrefix(name, IntentPrefix)
}

// IntentName returns the wire-pod custom intent name for a routine.
func IntentName(routineName string) string {
	return IntentPrefix + routineName
}

// Parse decodes and validates one routine. name comes from the filename.
func Parse(name string, data []byte) (Routine, error) {
	var r Routine
	if err := yaml.Unmarshal(data, &r); err != nil {
		return r, err
	}
	r.Name = name
	return r, r.Validate()
}

// LoadFile loads one routine YAML file; the basename (sans .yaml) is its name.
func LoadFile(path string) (Routine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Routine{}, err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	r, err := Parse(name, data)
	if err != nil {
		return r, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// LoadDir loads every *.yaml/*.yml in dir, sorted by name. Files that fail
// to parse are returned as errors without failing the whole load.
func LoadDir(dir string) ([]Routine, []error) {
	var routines []Routine
	var errs []error
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, []error{err}
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := filepath.Ext(e.Name())
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		r, err := LoadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		routines = append(routines, r)
	}
	sort.Slice(routines, func(i, j int) bool { return routines[i].Name < routines[j].Name })
	return routines, errs
}

// SeedExamples copies embedded template routines into dir, skipping any that
// already exist. Returns the names it created.
func SeedExamples(dir string) ([]string, error) {
	entries, err := templates.ReadDir("templates")
	if err != nil {
		return nil, err
	}
	var created []string
	for _, e := range entries {
		if e.Name() == "blank.yaml" { // scaffold template, not an example
			continue
		}
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		data, err := templates.ReadFile("templates/" + e.Name())
		if err != nil {
			return created, err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return created, err
		}
		created = append(created, strings.TrimSuffix(e.Name(), ".yaml"))
	}
	return created, nil
}

// Template returns the named embedded template ("blank" is the scaffold).
func Template(name string) ([]byte, error) {
	return templates.ReadFile("templates/" + name + ".yaml")
}
