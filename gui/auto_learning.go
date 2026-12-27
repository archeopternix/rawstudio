package gui

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"image"
	"log"

	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter"
	"github.com/archeopternix/rawstudio/internal/studio"
	"golang.org/x/image/draw"
)

// Probe sizes are in native filter units. Fit broad tonal effects before
// attributing the remaining difference to individual channels and detail.
var autoControls = [...]struct {
	kind    string
	channel int
	probe   float64
}{
	{"exposure", 0, .1}, {"contrast", 0, .1}, {"gamma", 0, .08},
	{"shadows", 0, .15}, {"highlights", 0, .15},
	{"white_balance", 0, .08}, {"white_balance", 1, .08}, {"white_balance", 2, .08},
	{"color_cast", 0, .015}, {"color_cast", 1, .015}, {"color_cast", 2, .015},
	{"saturation", 0, .1}, {"vibrance", 0, .15}, {"clarity", 0, .2}, {"chroma_denoise", 0, .25},
}

// Offsets from standard Auto. Only resolved filter values enter history.
type autoProfile [len(autoControls)]float64

func (p autoProfile) adjust(a studio.Adjustment) (studio.Adjustment, bool) {
	changed := false
	for i, c := range autoControls {
		if a.Type != c.kind || p[i] == 0 {
			continue
		}
		switch c.kind {
		case "white_balance":
			wb := *a.WhiteBalance
			wb.Gains[c.channel] = min(4, max(.25, wb.Gains[c.channel]+p[i]))
			a.WhiteBalance = &wb
		case "color_cast":
			cast := *a.ColorCast
			cast.Offsets[c.channel] = min(.25, max(-.25, cast.Offsets[c.channel]+p[i]))
			a.ColorCast = &cast
		default:
			op, _ := filter.Lookup(c.kind)
			a.Amount = min(op.Max, max(op.Min, a.Amount+p[i]))
		}
		changed = true
	}
	return a, changed
}

type learningSample struct {
	key             [32]byte
	original, saved *image.RGBA
	noise           filters.Noise
}

// Snapshot the applied Image state while it still belongs to this job.
// Exclude Sky changes, geometry, timestamps and export options from the key.
func (s *shell) learningSample() *learningSample {
	d, h := s.doc, &s.history
	if h.cursor < 0 {
		return nil
	}
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	enc.Encode(d.photo.Path)
	manual := false
	for _, entries := range [][]historyEntry{h.baseline, h.entries[:h.cursor]} {
		for _, e := range entries {
			steps := e.Edit.Filters
			if e.Edit.Sky {
				steps = e.Edit.Other
			}
			for _, a := range steps {
				op, _ := filter.Lookup(a.Type)
				if !a.Enabled || op.Spatial {
					continue
				}
				if err := enc.Encode(a); err != nil {
					return nil
				}
				manual = manual || !e.Auto
			}
		}
	}
	if !manual {
		return nil
	}
	sample := &learningSample{}
	copy(sample.key[:], hash.Sum(nil))
	if s.learned[sample.key] {
		return nil
	}
	var saved image.Image = d.view.neutral
	if d.parts.Active() {
		saved = d.parts.Image
	}
	bounds := image.Rectangle{Max: canvasSize(saved.Bounds().Size(), image.Pt(160, 160))}
	reduce := func(src image.Image) *image.RGBA {
		dst := image.NewRGBA(bounds)
		draw.ApproxBiLinear.Scale(dst, bounds, withoutSky(src, d.parts.Mask), src.Bounds(), draw.Src, nil)
		return dst
	}
	sample.original, sample.saved = reduce(d.aligned), reduce(saved)
	// Noise measurements require native neighboring pixels.
	if !d.parts.Active() || len(h.geometry()) == 0 {
		sample.noise = filters.MeasureNoise(s.ctx, withoutSky(d.source.Image, d.parts.Mask))
	}
	return sample
}

func (s *shell) learn(sample *learningSample) {
	if sample == nil || s.learned[sample.key] {
		return
	}
	if s.learned == nil {
		s.learned = make(map[[32]byte]bool)
	}
	s.learned[sample.key] = true
	s.exports.workers.Go(func() {
		target, measured, err := sample.fit(s.ctx)
		s.post(s.ctx, func() {
			if err != nil {
				delete(s.learned, sample.key)
				log.Printf("Auto learning skipped: %v", err)
				return
			}
			s.preferences.update(target, measured)
		})
	})
}

func (p *autoProfile) update(target autoProfile, measured [len(autoControls)]bool) {
	for i, ok := range measured {
		if ok {
			p[i] += .05 * (target[i] - p[i])
		}
	}
}

// Estimate the effect of each Auto parameter using the same renderer as
// the editor. Project the remaining RGB error onto each measured change.
func (s *learningSample) fit(ctx context.Context) (target autoProfile, measured [len(autoControls)]bool, err error) {
	size := s.original.Bounds().Size()
	frame := frameState{output: s.original, aligned: s.original, size: size}
	var recipe []studio.Adjustment
	_, _, _, err = restoreFrame(ctx, frame, size, s.noise, autoProfile{}, &recipe)
	if err != nil {
		return
	}
	render := func() (*image.RGBA, error) {
		return process(ctx, studio.Base{Image: s.original, Size: size}, studio.Settings{Filters: recipe})
	}
	auto, err := render()
	if err != nil {
		return
	}
	residual := make([]float64, len(auto.Pix))
	valid := 0
	for i := 0; i < len(residual); i += 4 {
		if s.original.Pix[i+3] != 255 || s.saved.Pix[i+3] != 255 {
			continue
		}
		valid++
		for j := i; j < i+3; j++ {
			original := float64(s.original.Pix[j])
			residual[j] = (float64(s.saved.Pix[j]) - original) - (float64(auto.Pix[j]) - original)
		}
	}
	if valid < 64 {
		return
	}
	for i, c := range autoControls {
		for k, a := range recipe {
			if a.Type != c.kind {
				continue
			}
			step := c.probe
			op, _ := filter.Lookup(c.kind)
			if op.Max > op.Min && a.Amount+step > op.Max {
				step = -step
			}
			var probe autoProfile
			probe[i] = step
			recipe[k], _ = probe.adjust(a)
			recipe[k].Enabled = true
			var trial *image.RGBA
			trial, err = render()
			recipe[k] = a
			if err != nil {
				return
			}
			var dot, norm float64
			for j := range residual {
				if j%4 == 3 || s.original.Pix[j|3] != 255 || s.saved.Pix[j|3] != 255 {
					continue
				}
				diff := float64(trial.Pix[j]) - float64(auto.Pix[j])
				dot += diff * residual[j]
				norm += diff * diff
			}
			if norm < float64(valid)*.01 {
				break
			}
			delta := step * dot / norm
			switch c.kind {
			case "white_balance":
				delta = min(.5, max(-.5, delta))
			case "color_cast":
				delta = min(.1, max(-.1, delta))
			default:
				delta = min(op.Max-a.Amount, max(op.Min-a.Amount, delta))
			}
			measured[i] = true
			target[i] = delta
			for j := range residual {
				residual[j] -= delta / step * (float64(trial.Pix[j]) - float64(auto.Pix[j]))
			}
			break
		}
	}
	return
}
