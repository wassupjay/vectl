package routine

import (
	"strings"
	"testing"
	"time"
)

func parseSteps(t *testing.T, stepsYAML string) Routine {
	t.Helper()
	doc := "description: t\nutterances: [test phrase]\nsteps:\n" + stepsYAML
	r, err := Parse("test-routine", []byte(doc))
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	return r
}

func parseErr(t *testing.T, stepsYAML, wantSub string) {
	t.Helper()
	doc := "description: t\nutterances: [test phrase]\nsteps:\n" + stepsYAML
	_, err := Parse("test-routine", []byte(doc))
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", wantSub)
	}
	if !strings.Contains(err.Error(), wantSub) {
		t.Fatalf("expected error containing %q, got: %v", wantSub, err)
	}
}

func TestSayForms(t *testing.T) {
	r := parseSteps(t, "  - say: hello there\n  - say: {text: full form}\n")
	if r.Steps[0].Text != "hello there" || r.Steps[1].Text != "full form" {
		t.Fatalf("say sugar/full mismatch: %+v", r.Steps)
	}
	parseErr(t, "  - say: \"\"\n", "text is required")
}

func TestWaitForms(t *testing.T) {
	r := parseSteps(t, "  - wait: 800ms\n  - wait: {for: 2s}\n")
	if r.Steps[0].For != 800*time.Millisecond || r.Steps[1].For != 2*time.Second {
		t.Fatalf("wait durations wrong: %+v", r.Steps)
	}
	parseErr(t, "  - wait: soon\n", "bad duration")
}

func TestSpinForms(t *testing.T) {
	r := parseSteps(t, "  - spin: left\n  - spin: {dir: right, speed: 200, for: 2s}\n")
	if r.Steps[0].Dir != "left" || r.Steps[0].Speed != 150 || r.Steps[0].For != 1500*time.Millisecond {
		t.Fatalf("spin scalar defaults wrong: %+v", r.Steps[0])
	}
	if r.Steps[1].Dir != "right" || r.Steps[1].Speed != 200 || r.Steps[1].For != 2*time.Second {
		t.Fatalf("spin full form wrong: %+v", r.Steps[1])
	}
	parseErr(t, "  - spin: upward\n", "dir must be left or right")
}

func TestLiftHeadForms(t *testing.T) {
	r := parseSteps(t, "  - lift: up\n  - head: down\n  - lift: {speed: 1.5, for: 300ms}\n")
	if r.Steps[0].Speed != 2.0 || r.Steps[0].For != 700*time.Millisecond {
		t.Fatalf("lift up sugar wrong: %+v", r.Steps[0])
	}
	if r.Steps[1].Speed != -2.0 || r.Steps[1].For != 500*time.Millisecond {
		t.Fatalf("head down sugar wrong: %+v", r.Steps[1])
	}
	if r.Steps[2].Speed != 1.5 || r.Steps[2].For != 300*time.Millisecond {
		t.Fatalf("lift full form wrong: %+v", r.Steps[2])
	}
	parseErr(t, "  - lift: sideways\n", "up or down")
}

func TestEyesForms(t *testing.T) {
	r := parseSteps(t, "  - eyes: lime\n  - eyes: rainbow\n  - eyes: {hue: 0.5, sat: 0.9}\n")
	if r.Steps[0].ColorName != "lime" {
		t.Fatalf("named color wrong: %+v", r.Steps[0])
	}
	if !r.Steps[1].DevOnly() {
		t.Fatal("rainbow must be dev-only")
	}
	if r.Steps[2].Hue != 0.5 || r.Steps[2].Sat != 0.9 || r.Steps[2].DevOnly() {
		t.Fatalf("hue/sat form wrong: %+v", r.Steps[2])
	}
	parseErr(t, "  - eyes: chartreuse\n", "unknown color")
	parseErr(t, "  - eyes: {hue: 1.5, sat: 0.5}\n", "0..1")
}

func TestBehaviorForms(t *testing.T) {
	r := parseSteps(t, "  - behavior: dance\n  - behavior: {intent: intent_play_fistbump, wait: 5s}\n")
	if r.Steps[0].Intent != "intent_imperative_dance" || r.Steps[0].WaitTime != defaultBehaviorWait {
		t.Fatalf("behavior alias wrong: %+v", r.Steps[0])
	}
	if r.Steps[1].Intent != "intent_play_fistbump" || r.Steps[1].WaitTime != 5*time.Second {
		t.Fatalf("behavior full form wrong: %+v", r.Steps[1])
	}
	parseErr(t, "  - behavior: moonwalk\n", "not a known alias")
}

func TestAnimationAndTTSAreDevOnly(t *testing.T) {
	r := parseSteps(t, "  - animation: anim_greeting_hello_01\n  - tts: {speed: 2, pitch: 0.5}\n")
	for i, s := range r.Steps {
		if !s.DevOnly() {
			t.Fatalf("step %d should be dev-only", i)
		}
	}
	parseErr(t, "  - tts: {speed: 9}\n", "0.25..4")
}

func TestParallel(t *testing.T) {
	r := parseSteps(t, "  - parallel:\n      - say: hi\n      - head: up\n")
	if len(r.Steps[0].Sub) != 2 {
		t.Fatalf("parallel sub count: %+v", r.Steps[0])
	}
	if r.Steps[0].DevOnly() {
		t.Fatal("parallel without dev subs must not be dev-only")
	}
	r2 := parseSteps(t, "  - parallel:\n      - say: hi\n      - eyes: rainbow\n")
	if !r2.Steps[0].DevOnly() {
		t.Fatal("parallel containing rainbow must be dev-only")
	}
	parseErr(t, "  - parallel:\n      - parallel:\n          - say: hi\n", "nesting")
}

func TestRoutineValidation(t *testing.T) {
	if _, err := Parse("Bad Name", []byte("utterances: [x]\nsteps:\n  - say: hi\n")); err == nil {
		t.Fatal("uppercase/space name must fail")
	}
	if _, err := Parse("ok", []byte("utterances: []\nsteps:\n  - say: hi\n")); err == nil {
		t.Fatal("empty utterances must fail")
	}
	if _, err := Parse("ok", []byte("utterances: [x]\nsteps: []\n")); err == nil {
		t.Fatal("empty steps must fail")
	}
	parseErr(t, "  - jump: high\n", "unknown step type")
}

func TestEmbeddedTemplatesAllValid(t *testing.T) {
	for _, name := range []string{"hi-five", "spin", "greet"} {
		data, err := Template(name)
		if err != nil {
			t.Fatalf("template %s missing: %v", name, err)
		}
		if _, err := Parse(name, data); err != nil {
			t.Fatalf("template %s invalid: %v", name, err)
		}
	}
}
