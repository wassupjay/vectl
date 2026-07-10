// Package engine executes a routine's steps against a live robot through
// wire-pod (and, for dev-only steps, the robot's 8888 webserver).
package engine

import (
	"fmt"
	"time"

	"github.com/wassupjay/vectl/internal/devbot"
	"github.com/wassupjay/vectl/internal/routine"
	"github.com/wassupjay/vectl/internal/wirepod"
)

// EventSink receives step-by-step progress. Implementations: CLI logger,
// run.log file logger, web UI SSE broadcaster.
type EventSink interface {
	Event(kind, message string) // kind: start|step|done|error|skip
}

// Options tune a run.
type Options struct {
	SkipUnsupported bool // skip dev-only steps instead of failing
	DryRun          bool // validate + log without touching the robot
}

// Engine runs routines.
type Engine struct {
	WP   *wirepod.Client
	Dev  *devbot.Client // nil when the robot has no dev server
	Sink EventSink
	Opts Options

	controlHeld bool
	ttsDirty    bool
}

// settleDelay gives the robot time to hand over behavior control before the
// first motion command (assume_behavior_control returns before the robot is
// fully ready).
const settleDelay = 300 * time.Millisecond

// Run executes the routine. Behavior control is taken once at the start and
// always released; TTS scalars are restored if a tts step changed them.
func (e *Engine) Run(r routine.Routine) error {
	e.event("start", fmt.Sprintf("routine %s (%d steps)", r.Name, len(r.Steps)))

	if devSteps := r.DevSteps(); len(devSteps) > 0 && e.Dev == nil && !e.Opts.SkipUnsupported {
		return fmt.Errorf("routine needs dev features not available on this robot: %v (use --skip-unsupported to run anyway)", devSteps)
	}
	if e.Opts.DryRun {
		for i, s := range r.Steps {
			e.event("step", fmt.Sprintf("[dry-run] %d/%d %s", i+1, len(r.Steps), describe(s)))
		}
		e.event("done", "dry run complete")
		return nil
	}

	if err := e.WP.ConnTest(); err != nil {
		return fmt.Errorf("robot not reachable via wire-pod: %w", err)
	}

	// Behavior-only routines skip control entirely: cloud intents need the
	// robot in its normal state.
	if needsControl(r.Steps) {
		if err := e.assumeControl(); err != nil {
			return err
		}
	}
	defer e.cleanup()

	for i, s := range r.Steps {
		e.event("step", fmt.Sprintf("%d/%d %s", i+1, len(r.Steps), describe(s)))
		if err := e.execStep(s); err != nil {
			e.event("error", fmt.Sprintf("step %d (%s): %v", i+1, s.Kind, err))
			return fmt.Errorf("step %d (%s): %w", i+1, s.Kind, err)
		}
	}
	e.event("done", "routine complete")
	return nil
}

func (e *Engine) assumeControl() error {
	if e.controlHeld {
		return nil
	}
	if err := e.WP.AssumeBehaviorControl("high"); err != nil {
		return fmt.Errorf("assume_behavior_control: %w", err)
	}
	e.controlHeld = true
	time.Sleep(settleDelay)
	return nil
}

func (e *Engine) releaseControl() {
	if !e.controlHeld {
		return
	}
	_ = e.WP.ReleaseBehaviorControl()
	e.controlHeld = false
}

func (e *Engine) cleanup() {
	e.releaseControl()
	if e.ttsDirty && e.Dev != nil {
		if err := e.Dev.ResetTTS(); err == nil {
			e.ttsDirty = false
		}
	}
}

// needsControl reports whether any step requires SDK behavior control.
// say/eyes/behavior work without it; motion steps need it.
func needsControl(steps []routine.Step) bool {
	for _, s := range steps {
		switch s.Kind {
		case routine.KindDrive, routine.KindSpin, routine.KindLift, routine.KindHead:
			return true
		case routine.KindParallel:
			if needsControl(s.Sub) {
				return true
			}
		}
	}
	return false
}
