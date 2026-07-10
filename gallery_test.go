package main_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wassupjay/vectl/internal/routine"
)

// TestGalleryRoutinesValid keeps the community routines/ gallery green:
// every YAML file in it must parse and validate.
func TestGalleryRoutinesValid(t *testing.T) {
	entries, err := os.ReadDir("routines")
	if err != nil {
		t.Fatalf("reading routines/: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("routines/ gallery is empty")
	}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if e.IsDir() || (ext != ".yaml" && ext != ".yml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join("routines", e.Name()))
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		name := strings.TrimSuffix(e.Name(), ext)
		if _, err := routine.Parse(name, data); err != nil {
			t.Errorf("gallery routine %s is invalid: %v", e.Name(), err)
		}
	}
}
