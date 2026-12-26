package gui

import (
	"context"
	"image"
	"strings"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/go-photofilters/preview"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/studio"
)

const autoActivity = "Restoring image… (Esc to cancel)"

type autoSession struct {
	base, current filters.RestorationValues
	crop          image.Rectangle
	notice        string
	group         int
	before        *image.RGBA
}

func (a *autoSession) selectProfile(profile filters.RestorationProfile) error {
	v, err := profile.Apply(a.base)
	if err != nil {
		return err
	}
	v.LocalContrast = min(.25, v.LocalContrast)
	a.current = v
	return nil
}

func (d *document) committed() frameState {
	return frameState{d.view.neutral, d.aligned, d.size, d.geometry}
}

func (s *shell) autoRestore() {
	d := s.doc
	if d == nil || s.busy || s.loading || s.confirming || s.exporting {
		return
	}
	if pending, _ := previewSettings(s.settings, false); len(pending.Filters) > 0 || !pending.Crop.Empty() {
		s.warning("Apply or discard the current adjustment before Auto")
		return
	}
	start, area := d.committed(), d.area
	profile := s.presets.Profiles[s.presets.Selected]
	s.runBusy(autoActivity, func(ctx context.Context) (func(), error) {
		a := new(autoSession)
		f, _, err := a.render(ctx, start, area, d.source.Image, d.photo.Projection == nil)
		if err != nil {
			return nil, err
		}
		a.base = a.current
		if len(profile) > 0 {
			if err := a.selectProfile(profile); err != nil {
				return nil, err
			}
			f, _, err = a.render(ctx, start, area, nil, false)
			if err != nil {
				return nil, err
			}
		}
		return func() {
			s.auto = a
			s.cropping, s.bypass, s.dragging = false, false, false
			s.filter.Set("Auto")
			s.showSource.Set(false)
			s.showAuto(a.before, f)
			s.message.Set(a.notice)
		}, nil
	})
}

func (s *shell) showAuto(before *image.RGBA, f frameState) {
	s.previewed = true
	s.swapPreviewAtScale(before, f.aligned, f.output, float64(f.size.X)/float64(f.output.Bounds().Dx()))
}

func (s *shell) previewAuto(final bool) {
	s.leaveInspection()
	s.showSource.Set(false)
	s.dragging = !final
	a, start, area := *s.auto, s.doc.committed(), s.doc.area
	run := func(ctx context.Context) func() {
		if !final {
			area = image.Pt(512, 512)
			size := canvasSize(start.output.Bounds().Size(), area)
			if size != start.output.Bounds().Size() && a.crop.Empty() {
				small := image.NewRGBA(image.Rectangle{Max: size})
				if err := preview.Fit(ctx, start.output, small); err != nil {
					return nil
				}
				start.output = small
			}
		}
		f, _, err := a.render(ctx, start, area, nil, false)
		return func() {
			if err != nil {
				s.processingError(err)
				return
			}
			s.showAuto(a.before, f)
			s.publish()
		}
	}
	if final {
		s.calculate("Previewing Auto…", run)
	} else {
		s.submit(run)
	}
}

func (s *shell) applyAuto() {
	if s.auto == nil {
		return
	}
	a, start, area := *s.auto, s.doc.committed(), s.doc.area
	s.runBusy("Applying Auto…", func(ctx context.Context) (func(), error) {
		f, steps, err := a.render(ctx, start, area, nil, false)
		if err != nil {
			return nil, err
		}
		return s.commitFrame(ctx, f, func() string {
			s.auto = nil
			if len(steps) == 0 {
				return "Auto found no changes"
			}
			msg := a.notice
			for _, step := range steps {
				if s.history.append(step.Name, step.Edit) {
					msg = "History limited to the last 500 edits"
				}
			}
			return msg
		})
	})
}

// A non-nil native image requests a fresh estimate. Subsequent previews and
// commits replay the resolved values from the same pre-Auto frame.
func (a *autoSession) render(ctx context.Context, f frameState, area image.Point, native image.Image, detectBorders bool) (frameState, []historyEntry, error) {
	var steps []historyEntry
	apply := func(name string, edit studio.Settings) error {
		next, err := f.applyCanvas(ctx, edit, area)
		if err != nil {
			return err
		}
		steps = append(steps, historyEntry{Name: name, Edit: edit})
		f = next
		return nil
	}

	if native != nil && detectBorders {
		frame, err := geo.Detect(ctx, f.output)
		if err != nil {
			return f, nil, err
		}
		b := f.output.Bounds()
		if !frame.Rect.Empty() && frame.Rect != b && frame.Confidence >= filters.DefaultBlackFrameConfig().MinConfidence {
			crop := geo.Map(geo.ScanCrop(frame.Rect, b).Sub(b.Min), b.Size(), image.Rectangle{Max: f.size})
			if !crop.Empty() && crop != (image.Rectangle{Max: f.size}) {
				a.crop = crop
			}
		}
	}
	if !a.crop.Empty() {
		if err := apply("AutoCrop", studio.Settings{Crop: a.crop}); err != nil {
			return f, nil, err
		}
	}
	a.before = f.output
	var noise filters.Noise
	p := &a.current
	if native != nil {
		cfg := filters.DefaultRestorationConfig()
		cfg.ExcludeFrame = false // The scan detector already handled borders.
		global, err := filters.NewRestoration(cfg)
		if err != nil {
			return f, nil, err
		}
		report, err := global.Estimate(ctx, f.output)
		if err != nil {
			return f, nil, err
		}
		a.notice = strings.Join(report.Warnings, ". ")
		p.RestorationParameters = report.Parameters
		noise = filters.MeasureNoise(ctx, native)
		p.Denoise = noise.Denoise()
	}

	one := [3]float64{1, 1, 1}
	for _, step := range []struct {
		name   string
		active bool
		a      studio.Adjustment
	}{
		{"White Balance", p.WhiteBalance.Blend > 0 && p.WhiteBalance.Gains != one, studio.Adjustment{Type: "white_balance", WhiteBalance: &p.WhiteBalance}},
		{"Film Fade", p.FilmFade.Blend > 0 && (p.FilmFade.Black != [3]float64{} || p.FilmFade.White != one), studio.Adjustment{Type: "film_fade", FilmFade: &p.FilmFade}},
		{"Color Cast", p.ColorCast.Blend > 0 && (p.ColorCast.Offsets != [3]float64{} || p.ColorCast.Gains != one), studio.Adjustment{Type: "color_cast", ColorCast: &p.ColorCast}},
		{"Residual LAB", true, studio.Adjustment{Type: "residual_lab"}},
		{"Chroma Denoise", true, studio.Adjustment{Type: "chroma_denoise", Amount: p.Denoise.Amount, Radius: p.Denoise.Radius, RangeSigma: p.Denoise.RangeSigma}},
		{"Auto Levels", p.Levels.Blend > 0 && (p.Levels.Black != 0 || p.Levels.White != 1), studio.Adjustment{Type: "auto_levels", AutoLevels: &p.Levels}},
		{"Exposure", p.Exposure.EV != 0, studio.Adjustment{Type: "exposure", Amount: p.Exposure.EV}},
		{"Gamma", p.Gamma.Gamma != 1, studio.Adjustment{Type: "gamma", Amount: p.Gamma.Gamma}},
		{"Shadows", p.Shadows.Amount != 0, studio.Adjustment{Type: "shadows", Amount: p.Shadows.Amount}},
		{"Highlights", p.Highlights.Amount != 0, studio.Adjustment{Type: "highlights", Amount: p.Highlights.Amount}},
		{"Local Contrast", true, studio.Adjustment{Type: "clahe"}},
		{"Vibrance", p.Vibrance.Amount != 0, studio.Adjustment{Type: "vibrance", Amount: p.Vibrance.Amount}},
		{"Clarity", true, studio.Adjustment{Type: "clarity"}},
	} {

		switch step.a.Type {
		case "residual_lab":
			if native != nil {
				p.Residual = filters.EstimateResidualLAB(ctx, f.output)
			}
			step.a.Amount = p.Residual.Amount
			step.a.LAB = &p.Residual.Offsets
			step.active = step.a.Amount > 0 && p.Residual.Offsets != [3][2]float64{}
		case "chroma_denoise":
			step.active = step.a.Amount > 0
		case "clahe":
			if native != nil {
				p.LocalContrast, _ = noise.Contrast(ctx, f.output)
			}
			step.a.Amount = p.LocalContrast
			step.active = step.a.Amount > 0
		case "clarity":
			if native != nil {
				_, p.Clarity = noise.Contrast(ctx, f.output)
			}
			step.a.Amount = p.Clarity
			step.active = step.a.Amount != 0
		}
		if !step.active {
			continue
		}
		step.a.Enabled = true
		if err := apply(step.name, studio.Settings{Filters: []studio.Adjustment{step.a}}); err != nil {
			return f, nil, err
		}
	}
	return f, steps, ctx.Err()
}
