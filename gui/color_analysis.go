package gui

import (
	"context"
	"image"

	"github.com/archeopternix/rawstudio/filter"
	"github.com/archeopternix/rawstudio/filter/api"
	colorfilter "github.com/archeopternix/rawstudio/filter/color/logic"
	wb "github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

// Resolve Auto to explicit controls once. Replay and export must never
// re-estimate the scene from a differently sized image.
func (s *shell) analyzeColor(kind string) {
	src, revision := s.doc.view.neutral, s.revision
	s.calculate("Analyzing neutral tones…", func(ctx context.Context) func() {
		sample := filter.NeutralSample
		if kind == "color_cast" {
			sample = filter.CastSample
		}
		rgb, ok, err := sample(ctx, src)
		return func() {
			if s.revision != revision {
				return
			}
			if err != nil {
				s.processingError(err)
				return
			}
			if !ok {
				s.warning("No reliable neutral tones found")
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
				s.warning(notice)
			}
		}
	})
}
func (s *shell) pickBalance(p image.Point) {
	if !s.pickingBalance || s.filter.Get() != "White Balance" || s.doc == nil || s.loading || s.busy {
		return
	}
	src := s.doc.view.proxy
	b := s.first.Get().Bounds()
	if !p.In(b) {
		return
	}
	p = p.Sub(b.Min)
	rgb, ok := src.Sample(image.Pt(p.X*src.Size.X/b.Dx(), p.Y*src.Size.Y/b.Dy()))
	if !ok {
		s.warning("Pick an unclipped neutral area")
		return
	}
	balance := wb.Estimate(rgb)
	a := s.editor().Step("white_balance")
	a.Balance = &balance
	a.Enabled = balance.Kelvin != api.NeutralKelvin || balance.Tint != 0
	s.message.Set("")
	s.updateControls()
	s.change(true)
}
