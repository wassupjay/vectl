// Package routine defines the YAML routine format: one file = one
// voice-triggered routine = one shareable unit.
package routine

import (
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Routine is one voice-triggered action sequence.
type Routine struct {
	Name        string   `yaml:"-"` // from filename
	Description string   `yaml:"description"`
	Utterances  []string `yaml:"utterances"`
	Steps       []Step   `yaml:"steps"`
}

// StepKind enumerates the supported step types.
type StepKind string

const (
	KindSay       StepKind = "say"
	KindWait      StepKind = "wait"
	KindDrive     StepKind = "drive"
	KindSpin      StepKind = "spin"
	KindLift      StepKind = "lift"
	KindHead      StepKind = "head"
	KindEyes      StepKind = "eyes"
	KindBehavior  StepKind = "behavior"
	KindAnimation StepKind = "animation" // DEV only
	KindTTS       StepKind = "tts"       // DEV only
	KindParallel  StepKind = "parallel"
)

// Step is one action. Exactly the fields for its Kind are set.
type Step struct {
	Kind StepKind

	Text string // say

	For time.Duration // wait / drive / spin / lift / head duration

	Left, Right float64 // drive, mm/s

	Dir   string  // spin: left|right
	Speed float64 // spin mm/s; lift/head rad/s

	Hue, Sat  float64 // eyes custom color, 0..1
	ColorName string  // eyes named color ("" if hue/sat given); "rainbow" = DEV

	Intent   string        // behavior: full intent_* name
	WaitTime time.Duration // behavior: how long to let it play

	Anim  string // animation name
	Loops int    // animation loops

	TTSSpeed float64 // tts: DurationScalar 0.25..4 (1 = normal)
	TTSPitch float64 // tts: PitchScalar -1..1 (0 = normal)

	Sub []Step // parallel
}

// DevOnly reports whether this step needs the robot's dev webserver.
func (s Step) DevOnly() bool {
	switch s.Kind {
	case KindAnimation, KindTTS:
		return true
	case KindEyes:
		return s.ColorName == "rainbow"
	case KindParallel:
		for _, sub := range s.Sub {
			if sub.DevOnly() {
				return true
			}
		}
	}
	return false
}

// NamedEyeColors maps friendly color names to hue/sat for custom_eye_color.
// "rainbow" is special-cased (dev-only console var).
var NamedEyeColors = map[string][2]float64{
	"teal":     {0.42, 1.0},
	"orange":   {0.05, 0.95},
	"yellow":   {0.14, 1.0},
	"lime":     {0.28, 1.0},
	"blue":     {0.58, 1.0},
	"sapphire": {0.58, 1.0},
	"purple":   {0.78, 1.0},
	"green":    {0.33, 1.0},
	"red":      {0.0, 1.0},
	"pink":     {0.92, 0.8},
	"white":    {0.0, 0.0},
}

// BehaviorAliases maps friendly behavior names to Vector's built-in cloud intents.
var BehaviorAliases = map[string]string{
	"dance":    "intent_imperative_dance",
	"fistbump": "intent_play_fistbump",
	"hello":    "intent_greeting_hello",
	"come":     "intent_imperative_come",
	"trick":    "intent_play_anytrick",
	"wheelie":  "intent_play_popawheelie",
	"charger":  "intent_system_charger",
	"sleep":    "intent_system_sleep",
}

const defaultBehaviorWait = 10 * time.Second

// UnmarshalYAML decodes one step: a single-key map whose value is either a
// scalar (sugar form) or a mapping (full form).
func (s *Step) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 {
		return fmt.Errorf("line %d: each step must be a single-key map like `- say: hello`", node.Line)
	}
	key := node.Content[0].Value
	val := node.Content[1]
	s.Kind = StepKind(key)

	switch s.Kind {
	case KindSay:
		if val.Kind == yaml.ScalarNode {
			s.Text = val.Value
		} else {
			var raw struct {
				Text string `yaml:"text"`
			}
			if err := val.Decode(&raw); err != nil {
				return fmt.Errorf("say: %w", err)
			}
			s.Text = raw.Text
		}
		if s.Text == "" {
			return fmt.Errorf("say: text is required")
		}
		return nil

	case KindWait:
		var raw struct {
			For string `yaml:"for"`
		}
		var scalar string
		if val.Kind == yaml.ScalarNode {
			scalar = val.Value
		} else if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("wait: %w", err)
		} else {
			scalar = raw.For
		}
		d, err := time.ParseDuration(scalar)
		if err != nil {
			return fmt.Errorf("wait: bad duration %q (use 800ms, 2s, ...)", scalar)
		}
		s.For = d
		return nil

	case KindDrive:
		var raw struct {
			Left  float64 `yaml:"left"`
			Right float64 `yaml:"right"`
			For   string  `yaml:"for"`
		}
		if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("drive: %w", err)
		}
		s.Left, s.Right = raw.Left, raw.Right
		return s.parseFor("drive", raw.For, 1*time.Second)

	case KindSpin:
		var raw struct {
			Dir   string  `yaml:"dir"`
			Speed float64 `yaml:"speed"`
			For   string  `yaml:"for"`
		}
		if val.Kind == yaml.ScalarNode {
			raw.Dir = val.Value
		} else if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("spin: %w", err)
		}
		if raw.Dir != "left" && raw.Dir != "right" {
			return fmt.Errorf("spin: dir must be left or right, got %q", raw.Dir)
		}
		s.Dir = raw.Dir
		s.Speed = raw.Speed
		if s.Speed == 0 {
			s.Speed = 150
		}
		return s.parseFor("spin", raw.For, 1500*time.Millisecond)

	case KindLift, KindHead:
		var raw struct {
			Speed float64 `yaml:"speed"`
			For   string  `yaml:"for"`
		}
		if val.Kind == yaml.ScalarNode {
			switch val.Value {
			case "up":
				raw.Speed = 2.0
			case "down":
				raw.Speed = -2.0
			default:
				return fmt.Errorf("%s: scalar form must be up or down, got %q", key, val.Value)
			}
		} else if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		if raw.Speed == 0 {
			return fmt.Errorf("%s: speed is required (or use up/down)", key)
		}
		s.Speed = raw.Speed
		def := 700 * time.Millisecond
		if s.Kind == KindHead {
			def = 500 * time.Millisecond
		}
		return s.parseFor(key, raw.For, def)

	case KindEyes:
		var raw struct {
			Hue *float64 `yaml:"hue"`
			Sat *float64 `yaml:"sat"`
		}
		if val.Kind == yaml.ScalarNode {
			name := strings.ToLower(val.Value)
			if name != "rainbow" {
				if _, ok := NamedEyeColors[name]; !ok {
					return fmt.Errorf("eyes: unknown color %q (named: %s, rainbow, or {hue, sat})",
						val.Value, strings.Join(colorNames(), ", "))
				}
			}
			s.ColorName = name
			return nil
		}
		if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("eyes: %w", err)
		}
		if raw.Hue == nil || raw.Sat == nil {
			return fmt.Errorf("eyes: full form needs both hue and sat (0..1)")
		}
		if *raw.Hue < 0 || *raw.Hue > 1 || *raw.Sat < 0 || *raw.Sat > 1 {
			return fmt.Errorf("eyes: hue and sat must be 0..1")
		}
		s.Hue, s.Sat = *raw.Hue, *raw.Sat
		return nil

	case KindBehavior:
		var raw struct {
			Intent string `yaml:"intent"`
			Wait   string `yaml:"wait"`
		}
		if val.Kind == yaml.ScalarNode {
			raw.Intent = val.Value
		} else if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("behavior: %w", err)
		}
		if alias, ok := BehaviorAliases[strings.ToLower(raw.Intent)]; ok {
			s.Intent = alias
		} else if strings.HasPrefix(raw.Intent, "intent_") {
			s.Intent = raw.Intent
		} else {
			return fmt.Errorf("behavior: %q is not a known alias (%s) or an intent_* name",
				raw.Intent, strings.Join(behaviorNames(), ", "))
		}
		s.WaitTime = defaultBehaviorWait
		if raw.Wait != "" {
			d, err := time.ParseDuration(raw.Wait)
			if err != nil {
				return fmt.Errorf("behavior: bad wait %q", raw.Wait)
			}
			s.WaitTime = d
		}
		return nil

	case KindAnimation:
		var raw struct {
			Name  string `yaml:"name"`
			Loops int    `yaml:"loops"`
		}
		if val.Kind == yaml.ScalarNode {
			raw.Name = val.Value
		} else if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("animation: %w", err)
		}
		if raw.Name == "" {
			return fmt.Errorf("animation: name is required")
		}
		s.Anim = raw.Name
		s.Loops = raw.Loops
		return nil

	case KindTTS:
		var raw struct {
			Speed float64 `yaml:"speed"`
			Pitch float64 `yaml:"pitch"`
		}
		if err := val.Decode(&raw); err != nil {
			return fmt.Errorf("tts: %w", err)
		}
		if raw.Speed != 0 && (raw.Speed < 0.25 || raw.Speed > 4) {
			return fmt.Errorf("tts: speed must be 0.25..4")
		}
		if raw.Pitch < -1 || raw.Pitch > 1 {
			return fmt.Errorf("tts: pitch must be -1..1")
		}
		s.TTSSpeed = raw.Speed
		s.TTSPitch = raw.Pitch
		return nil

	case KindParallel:
		if val.Kind != yaml.SequenceNode {
			return fmt.Errorf("parallel: value must be a list of steps")
		}
		if err := val.Decode(&s.Sub); err != nil {
			return fmt.Errorf("parallel: %w", err)
		}
		for _, sub := range s.Sub {
			if sub.Kind == KindParallel {
				return fmt.Errorf("parallel: nesting parallel inside parallel is not supported")
			}
		}
		return nil

	default:
		return fmt.Errorf("line %d: unknown step type %q", node.Line, key)
	}
}

// parseFor fills s.For from a duration string, applying a default when empty.
func (s *Step) parseFor(kind, raw string, def time.Duration) error {
	if raw == "" {
		s.For = def
		return nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return fmt.Errorf("%s: bad duration %q (use 800ms, 2s, ...)", kind, raw)
	}
	s.For = d
	return nil
}

func colorNames() []string {
	names := make([]string, 0, len(NamedEyeColors))
	for n := range NamedEyeColors {
		names = append(names, n)
	}
	return names
}

func behaviorNames() []string {
	names := make([]string, 0, len(BehaviorAliases))
	for n := range BehaviorAliases {
		names = append(names, n)
	}
	return names
}
