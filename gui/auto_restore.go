package gui

import (
	"context"
	"image"
	"image/color"
	"strings"
	"time"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter"
	"github.com/archeopternix/rawstudio/filter/restoration"
	"github.com/archeopternix/rawstudio/internal/studio"
)

const autoActivity = "Restoring image… (Esc to cancel)"

func (s *shell) autoRestore() {
	d := s.doc
	if d == nil || s.busy || s.loading || s.confirming || s.exporting {
		return
	}
	if pending, _ := s.pending(); len(pending.Filters)+len(pending.Other) > 0 || !s.settings.Crop.Empty() {
		s.warning("Apply or discard the current adjustment before Auto")
		return
	}
	start := frameState{d.parts, d.view.neutral, d.aligned, d.size, d.geometry}
	prefs := s.preferences
	edits := s.history.geometry()
	area := d.area
	s.runBusy(autoActivity, func(ctx context.Context) (func(), error) {
		native := d.source.Image
		if start.parts.Active() {
			var err error
			native, err = d.source.RenderGeometry(ctx, edits)
			if err != nil {
				return nil, err
			}
		}
		noise := filters.MeasureNoise(ctx, withoutSky(native, start.parts.Mask))
		f, steps, msg, err := restoreFrame(ctx, start, area, noise, prefs, nil)
		if err != nil {
			return nil, err
		}
		if len(steps) == 0 {
			return func() { s.message.Set("Auto found no changes. " + msg) }, nil
		}
		return s.commitFrame(ctx, f, func() string {
			for _, step := range steps {
				step.Time = time.Now()
				if s.history.appendEntry(step) {
					msg = "History limited to the last 500 edits"
				}
			}
			return msg
		})
	})
}

// Prepare the entire sequence off the UI thread. Only commitFrame publishes it.
func restoreFrame(ctx context.Context, f frameState, area image.Point, noise filters.Noise, prefs autoProfile, recipe *[]studio.Adjustment) (frameState, []historyEntry, string, error) {
	var steps []historyEntry
	apply := func(name string, edit studio.Settings) error {
		next, err := f.applyCanvas(ctx, edit, area)
		if err != nil {
			return err
		}
		steps = append(steps, historyEntry{Name: name, Edit: edit, Auto: true})
		f = next
		return nil
	}
	analysis := func() image.Image {
		if f.parts.Active() {
			return withoutSky(f.parts.Image, f.parts.Mask)
		}
		return f.output
	}
	cfg := filters.DefaultRestorationConfig()
	cfg.ExcludeFrame = false
	cfg.MaxExposureEV = 1
	global, err := filters.NewRestoration(cfg)
	if err != nil {
		return f, nil, "", err
	}
	report, err := global.Estimate(ctx, analysis())
	if err != nil {
		return f, nil, "", err
	}
	p := report.Parameters

	one := [3]float64{1, 1, 1}
	for _, step := range []struct {
		name   string
		active bool
		a      studio.Adjustment
	}{
		{"White Balance", p.WhiteBalance.Blend > 0 && p.WhiteBalance.Gains != one, studio.Adjustment{Type: "white_balance", WhiteBalance: &p.WhiteBalance}},
		{"Fade correction", p.FilmFade.Blend > 0 && (p.FilmFade.Black != [3]float64{} || p.FilmFade.White != one), studio.Adjustment{Type: "film_fade", FilmFade: &p.FilmFade}},
		{"Color Cast", p.ColorCast.Blend > 0 && (p.ColorCast.Offsets != [3]float64{} || p.ColorCast.Gains != one), studio.Adjustment{Type: "color_cast", ColorCast: &p.ColorCast}},
		{"Residual LAB", true, studio.Adjustment{Type: "residual_lab"}},
		{"Chroma Denoise", true, restoration.Denoise(noise)},
		{"Auto Levels", p.Levels.Blend > 0 && (p.Levels.Black != 0 || p.Levels.White != 1), studio.Adjustment{Type: "auto_levels", AutoLevels: &p.Levels}},
		{"Exposure", p.Exposure.EV != 0, studio.Adjustment{Type: "exposure", Amount: p.Exposure.EV}},
		{"Gamma", p.Gamma.Gamma != 1, studio.Adjustment{Type: "gamma", Amount: p.Gamma.Gamma}},
		{"Contrast", false, studio.Adjustment{Type: "contrast"}},
		{"Shadows", p.Shadows.Amount != 0, studio.Adjustment{Type: "shadows", Amount: p.Shadows.Amount}},
		{"Highlights", p.Highlights.Amount != 0, studio.Adjustment{Type: "highlights", Amount: p.Highlights.Amount}},
		{"Local Contrast", true, studio.Adjustment{Type: "clahe"}},
		{"Saturation", false, studio.Adjustment{Type: "saturation"}},
		{"Vibrance", p.Vibrance.Amount != 0, studio.Adjustment{Type: "vibrance", Amount: p.Vibrance.Amount}},
		{"Clarity", true, studio.Adjustment{Type: "clarity"}},
	} {
		switch step.a.Type {
		case "residual_lab":
			step.a = restoration.Residual(ctx, analysis())
			step.active = step.a.Amount > 0
		case "chroma_denoise":
			step.active = step.a.Amount > 0
		case "clahe":
			step.a.Amount, _ = noise.Contrast(ctx, analysis())
			step.active = step.a.Amount > 0
		case "clarity":
			_, step.a.Amount = noise.Contrast(ctx, analysis())
			step.active = step.a.Amount > 0
		}
		if recipe != nil && step.a.Type != "" {
			step.a.Enabled = step.active
			*recipe = append(*recipe, step.a)
		}
		if adjusted, changed := prefs.adjust(step.a); changed {
			step.a = adjusted
			op, _ := filter.Lookup(step.a.Type)
			step.active = op.Min == op.Max || step.a.Amount != op.Default.Amount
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

// The estimators skip transparent samples. Read the unblended Image branch
// and exclude the transition band as well as fully classified Sky pixels.
type imageSamples struct {
	image.Image
	mask *image.Gray16
}

func withoutSky(src image.Image, m studio.SkyMask) image.Image {
	if m.Raster == nil {
		return src
	}
	return imageSamples{src, m.Scale(src.Bounds())}
}

func (s imageSamples) At(x, y int) color.Color {
	if s.mask.Gray16At(x, y).Y != 0 {
		return color.Transparent
	}
	return s.Image.At(x, y)
}
