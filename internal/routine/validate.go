package routine

import (
	"fmt"
	"regexp"
	"strings"
)

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Validate checks routine-level rules (step-level rules are enforced during
// YAML unmarshal).
func (r Routine) Validate() error {
	if !nameRe.MatchString(r.Name) {
		return fmt.Errorf("routine name %q must be lowercase letters/digits/hyphens (it becomes a file and intent name)", r.Name)
	}
	if len(r.Utterances) == 0 {
		return fmt.Errorf("at least one utterance is required (what you'll say to Vector)")
	}
	for _, u := range r.Utterances {
		if strings.TrimSpace(u) == "" {
			return fmt.Errorf("utterances must not be empty")
		}
	}
	if len(r.Steps) == 0 {
		return fmt.Errorf("at least one step is required")
	}
	return nil
}

// DevSteps returns the names of steps that need the robot's dev webserver.
func (r Routine) DevSteps() []string {
	var out []string
	for i, s := range r.Steps {
		if s.DevOnly() {
			out = append(out, fmt.Sprintf("step %d (%s)", i+1, s.Kind))
		}
	}
	return out
}

// NeedsDev reports whether any step requires the dev webserver.
func (r Routine) NeedsDev() bool { return len(r.DevSteps()) > 0 }
