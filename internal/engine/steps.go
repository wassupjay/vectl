package engine

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wassupjay/vectl/internal/routine"
)

func (e *Engine) execStep(s routine.Step) error {
	if s.DevOnly() && e.Dev == nil {
		if e.Opts.SkipUnsupported {
			e.event("skip", fmt.Sprintf("%s needs dev features — skipped", s.Kind))
			return nil
		}
		return fmt.Errorf("needs dev features (port 8888) not available on this robot")
	}

	switch s.Kind {
	case routine.KindSay:
		return e.WP.SayText(s.Text)

	case routine.KindWait:
		time.Sleep(s.For)
		return nil

	case routine.KindDrive:
		return e.timedMotion(s.For, func() error { return e.WP.MoveWheels(s.Left, s.Right) },
			func() error { return e.WP.MoveWheels(0, 0) })

	case routine.KindSpin:
		// Turning left = left wheel backward, right wheel forward.
		lw, rw := -s.Speed, s.Speed
		if s.Dir == "right" {
			lw, rw = s.Speed, -s.Speed
		}
		return e.timedMotion(s.For, func() error { return e.WP.MoveWheels(lw, rw) },
			func() error { return e.WP.MoveWheels(0, 0) })

	case routine.KindLift:
		return e.timedMotion(s.For, func() error { return e.WP.MoveLift(s.Speed) },
			func() error { return e.WP.MoveLift(0) })

	case routine.KindHead:
		return e.timedMotion(s.For, func() error { return e.WP.MoveHead(s.Speed) },
			func() error { return e.WP.MoveHead(0) })

	case routine.KindEyes:
		if s.ColorName == "rainbow" {
			return e.Dev.RainbowEyes()
		}
		if s.ColorName != "" {
			hs := routine.NamedEyeColors[s.ColorName]
			return e.WP.CustomEyeColor(hs[0], hs[1])
		}
		return e.WP.CustomEyeColor(s.Hue, s.Sat)

	case routine.KindBehavior:
		// Built-in behaviors only trigger when the robot is free.
		wasHeld := e.controlHeld
		e.releaseControl()
		if err := e.WP.CloudIntent(s.Intent); err != nil {
			return err
		}
		time.Sleep(s.WaitTime)
		if wasHeld {
			return e.assumeControl()
		}
		return nil

	case routine.KindAnimation:
		if err := e.Dev.PlayAnimation(s.Anim, s.Loops); err != nil {
			return err
		}
		// PlayAnimationByName returns immediately; give the animation time
		// to play. Without duration metadata, use a heuristic pause.
		time.Sleep(3 * time.Second)
		return nil

	case routine.KindTTS:
		e.ttsDirty = true
		return e.Dev.SetTTS(s.TTSSpeed, s.TTSPitch)

	case routine.KindParallel:
		var wg sync.WaitGroup
		errCh := make(chan error, len(s.Sub))
		for _, sub := range s.Sub {
			wg.Add(1)
			go func(st routine.Step) {
				defer wg.Done()
				if err := e.execStep(st); err != nil {
					errCh <- fmt.Errorf("%s: %w", st.Kind, err)
				}
			}(sub)
		}
		wg.Wait()
		close(errCh)
		var errs []string
		for err := range errCh {
			errs = append(errs, err.Error())
		}
		if len(errs) > 0 {
			return fmt.Errorf("parallel: %s", strings.Join(errs, "; "))
		}
		return nil

	default:
		return fmt.Errorf("unknown step kind %q", s.Kind)
	}
}

// timedMotion starts a motion, waits d, then always issues the stop command.
func (e *Engine) timedMotion(d time.Duration, start, stop func() error) error {
	if err := start(); err != nil {
		return err
	}
	time.Sleep(d)
	if err := stop(); err != nil {
		return fmt.Errorf("stopping motion: %w", err)
	}
	return nil
}

func (e *Engine) event(kind, msg string) {
	if e.Sink != nil {
		e.Sink.Event(kind, msg)
	}
}

// describe renders a step for logs.
func describe(s routine.Step) string {
	switch s.Kind {
	case routine.KindSay:
		return fmt.Sprintf("say %q", s.Text)
	case routine.KindWait:
		return fmt.Sprintf("wait %s", s.For)
	case routine.KindDrive:
		return fmt.Sprintf("drive l=%.0f r=%.0f for %s", s.Left, s.Right, s.For)
	case routine.KindSpin:
		return fmt.Sprintf("spin %s at %.0f for %s", s.Dir, s.Speed, s.For)
	case routine.KindLift, routine.KindHead:
		return fmt.Sprintf("%s speed %.1f for %s", s.Kind, s.Speed, s.For)
	case routine.KindEyes:
		if s.ColorName != "" {
			return "eyes " + s.ColorName
		}
		return fmt.Sprintf("eyes hue=%.2f sat=%.2f", s.Hue, s.Sat)
	case routine.KindBehavior:
		return fmt.Sprintf("behavior %s (wait %s)", s.Intent, s.WaitTime)
	case routine.KindAnimation:
		return "animation " + s.Anim
	case routine.KindTTS:
		return fmt.Sprintf("tts speed=%.2f pitch=%.2f", s.TTSSpeed, s.TTSPitch)
	case routine.KindParallel:
		kinds := make([]string, len(s.Sub))
		for i, sub := range s.Sub {
			kinds[i] = string(sub.Kind)
		}
		return "parallel [" + strings.Join(kinds, ", ") + "]"
	}
	return string(s.Kind)
}
