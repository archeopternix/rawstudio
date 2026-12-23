package main

import (
	"context"
	tone "github.com/archeopternix/rawstudio/filter/tone/logic"
)

func (s *shell) autoTune() {
	s.stopTimers()
	src, revision := s.doc.draft.neutral, s.revision
	s.message.Set("Analyzing tones…")
	s.submit(func(ctx context.Context) func() {
		values, notice := tone.AutoTune(ctx, src)
		return func() {
			if revision != s.revision {
				return
			}
			if notice != "" {
				s.message.Set(notice)
				return
			}
			e := s.editor()
			changed := false
			for id, v := range values {
				step := e.Step(id)
				changed = changed || step.Amount != v
				step.Amount = v
				step.Enabled = v != 0 || id == "contrast" || id == "exposure"
			}
			if !changed {
				s.message.Set("Auto Tune settings already match. No changes made.")
				return
			}
			s.updateControls()
			s.change(true)
		}
	})
}
