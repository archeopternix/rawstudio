package gui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/archeopternix/rawstudio/internal/studio"
)

// BenchmarkAutoPresetPreview measures interactive replay after analysis.
// Keep the profile store and the initial estimate outside the timed loop.
func BenchmarkAutoPresetPreview(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	for _, key := range []string{"AppData", "XDG_CONFIG_HOME", "HOME"} {
		b.Setenv(key, dir)
	}
	size := image.Pt(384, 256)
	src := image.NewRGBA(image.Rectangle{Max: size})
	for y := range size.Y {
		for x := range size.X {
			v := uint8(12 + 200*x/size.X)
			src.SetRGBA(x, y, color.RGBA{R: v + uint8(y%12), G: v, B: v - 6, A: 255})
		}
	}
	start := frameState{output: src, aligned: src, size: size}
	var a autoSession
	original, _, err := a.render(ctx, start, size, src, false)
	if err != nil {
		b.Fatal(err)
	}
	a.base = a.current

	// Model corrections learned from another scan with different estimates.
	reference := a.base
	reference.Exposure.EV = .5
	reference.Gamma.Gamma = 1.2
	reference.Clarity = 0
	edited := reference
	edited.Exposure.EV = .6
	edited.Gamma.Gamma = 1.3
	edited.Clarity = .08
	presets, err := studio.LoadAutoPresets()
	if err != nil {
		b.Fatal(err)
	}
	presets.Selected = "Scan"
	presets.Profiles["Scan"] = edited.ProfileFrom(reference)
	if err = presets.Save(ctx); err != nil {
		b.Fatal(err)
	}
	presets, err = studio.LoadAutoPresets()
	if err != nil {
		b.Fatal(err)
	}
	profile := presets.Profiles[presets.Selected]
	another := reference
	another.Exposure.EV = .8
	another.Gamma.Gamma = 1.1
	adjusted, err := profile.Apply(another)
	if err != nil || math.Abs(adjusted.Exposure.EV-.96) > 1e-10 || math.Abs(adjusted.Gamma.Gamma-1.15) > 1e-10 || adjusted.Clarity != .08 {
		b.Fatal("unexpected adaptive correction", err)
	}
	var steps []historyEntry
	for b.Loop() {
		if err = a.selectProfile(profile); err != nil {
			b.Fatal(err)
		}
		_, steps, err = a.render(ctx, start, size, nil, false)
		if err != nil {
			b.Fatal(err)
		}
	}
	for _, step := range steps {
		if err = step.Edit.Validate(); err != nil {
			b.Fatal(err)
		}
	}
	if err = a.selectProfile(nil); err != nil {
		b.Fatal(err)
	}
	restored, _, err := a.render(ctx, start, size, nil, false)
	if err != nil || !bytes.Equal(original.output.Pix, restored.output.Pix) {
		b.Fatal("default preview changed", err)
	}
}
