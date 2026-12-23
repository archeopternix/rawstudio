package main

import (
	"context"

	"github.com/archeopternix/rawstudio/filter"
	"github.com/archeopternix/rawstudio/filter/api"
	colorfilter "github.com/archeopternix/rawstudio/filter/color/logic"
	wb "github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

// Resolve Auto to explicit controls once. Replay and export must never
// re-estimate the scene from a differently sized image.
func (s *shell) analyzeColor(kind string) {
	s.stopTimers()
	src, revision := s.doc.draft.neutral, s.revision
	s.message.Set("Analyzing neutral tones…")
	s.submit(func(ctx context.Context) func() {
		rgb, ok, err := filter.NeutralSample(ctx, src)
		return func() {
			if s.revision != revision {
				return
			}
			if err != nil {
				s.message.Set(err.Error())
				return
			}
			if !ok {
				s.message.Set("No reliable neutral tones found")
				return
			}
			edit := api.Adjustment{Type: kind, Enabled: true}
			var notice string
			switch kind {
			case "white_balance":
				b := wb.Estimate(rgb)
				if b.Kelvin == api.NeutralKelvin && b.Tint == 0 {
					edit.Enabled = false
					notice = "White balance already neutral"
				}
				edit.Balance = &b
			case "color_cast":
				c := colorfilter.Estimate(rgb)
				if c == [3]int{} {
					edit.Enabled = false
					notice = "No significant color cast detected"
				}
				edit.Cast = &c
			default:
				return
			}
			*s.editor().Step(kind) = edit
			s.updateControls()
			s.change(true)
			if notice != "" {
				s.message.Set(notice)
			}
		}
	})
}
