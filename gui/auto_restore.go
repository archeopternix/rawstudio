package gui

import (
	"context"
	"image"
	"strings"

	filters "github.com/archeopternix/go-photofilters"
	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/filter/restoration"
	"github.com/archeopternix/rawstudio/internal/studio"
)

const autoActivity = "Restoring image… (Esc to cancel)"

func (s *shell) autoRestore() {
	d := s.doc
	if d == nil || s.busy || s.loading || s.confirming || s.exporting {
		return
	}
	if pending, _ := s.pending(); len(pending.Filters)+len(pending.Other) > 0 || !pending.Crop.Empty() {
		s.warning("Apply or discard the current adjustment before Auto")
		return
	}
	start := frameState{d.parts, d.view.neutral, d.aligned, d.size, d.geometry}
	sky := s.skyActive.Get()
	area := d.area
	s.runBusy(autoActivity, func(ctx context.Context) (func(), error) {
		f, steps, msg, err := restoreFrame(ctx, start, area, d.source.Image, d.photo.Projection == nil, sky)
		if err != nil {
			return nil, err
		}
		if len(steps) == 0 {
			return func() { s.message.Set("Auto found no changes. " + msg) }, nil
		}
		return s.commitFrame(ctx, f, func() string {
			for _, step := range steps {
				if s.history.append(step.Name, step.Edit) {
					msg = "History limited to the last 500 edits"
				}
			}
			return msg
		})
	})
}

// Prepare the entire sequence off the UI thread. Only commitFrame publishes it.
func restoreFrame(ctx context.Context, f frameState, area image.Point, native image.Image, detectBorders, sky bool) (frameState, []historyEntry, string, error) {
	var steps []historyEntry
	apply := func(name string, edit studio.Settings) error {
		edit.Sky = sky
		next, err := f.applyCanvas(ctx, edit, area)
		if err != nil {
			return err
		}
		steps = append(steps, historyEntry{Name: name, Edit: edit})
		f = next
		return nil
	}
	if detectBorders {
		frame, err := filters.DetectScanFrame(ctx, f.output)
		if err != nil {
			return f, nil, "", err
		}
		b := f.output.Bounds()
		if !frame.Rect.Empty() && frame.Rect != b && frame.Confidence >= filters.DefaultBlackFrameConfig().MinConfidence {
			crop := geo.Map(filters.ScanCrop(frame.Rect, b).Sub(b.Min), b.Size(), image.Rectangle{Max: f.size})
			if !crop.Empty() && crop != (image.Rectangle{Max: f.size}) {
				if err := apply("AutoCrop", studio.Settings{Crop: crop}); err != nil {
					return f, nil, "", err
				}
			}
		}
	}
	cfg := filters.DefaultRestorationConfig()
	cfg.ExcludeFrame = false // The scan detector already handled borders.
	global, err := filters.NewRestoration(cfg)
	if err != nil {
		return f, nil, "", err
	}
	report, err := global.Estimate(ctx, f.output)
	if err != nil {
		return f, nil, "", err
	}
	p := report.Parameters
	noise := filters.MeasureNoise(ctx, native)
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
		{"Chroma Denoise", true, restoration.Denoise(noise)},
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
			step.a = restoration.Residual(ctx, f.output)
			step.active = step.a.Amount > 0
		case "chroma_denoise":
			step.active = step.a.Amount > 0
		case "clahe":
			step.a.Amount, _ = noise.Contrast(ctx, f.output)
			step.active = step.a.Amount > 0
		case "clarity":
			_, step.a.Amount = noise.Contrast(ctx, f.output)
			step.active = step.a.Amount > 0
		}
		if !step.active {
			continue
		}
		step.a.Enabled = true
		if err := apply(step.name, studio.Settings{Filters: []studio.Adjustment{step.a}}); err != nil {
			return f, nil, "", err
		}
	}
	return f, steps, strings.Join(report.Warnings, ". "), ctx.Err()
}
