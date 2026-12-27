package gui

import (
	"image"
	"image/color"
	"testing"

	"github.com/archeopternix/rawstudio/internal/studio"
)

func BenchmarkAutoLearning(b *testing.B) {
	ctx := b.Context()
	r := image.Rect(0, 0, 160, 120)
	src := image.NewRGBA(r)
	mask := image.NewGray16(r)
	for y := range r.Dy() {
		for x := range r.Dx() {
			src.SetRGBA(x, y, color.RGBA{R: byte(20 + x), G: byte(32 + y), B: byte(64 + x/2), A: 255})
			if y < 40 {
				mask.SetGray16(x, y, color.Gray16{Y: 65535})
			}
		}
	}
	base := studio.Base{Image: src, Size: r.Size()}
	parts := studio.Parts{Image: src, Sky: src, Mask: studio.SkyMask{Raster: mask, Threshold: 3}}
	s := shell{ctx: ctx, doc: &document{source: base, aligned: src, parts: parts, view: resolution{neutral: src}}}
	exposure := studio.Settings{Filters: []studio.Adjustment{{Type: "exposure", Enabled: true, Amount: 1}}}
	edited, err := s.doc.parts.Apply(ctx, base, exposure, 0)
	if err != nil {
		b.Fatal(err)
	}
	s.doc.view.neutral = asRGBA(edited)
	s.history.append("Exposure", exposure)
	sample := s.learningSample()
	if sample == nil {
		b.Fatal("manual edits skipped")
	}
	s.learned = map[[32]byte]bool{sample.key: true}
	exposure.Sky = true
	s.history.append("Sky", exposure)
	if s.learningSample() != nil {
		b.Fatal("Sky changed the learning key")
	}
	var prefs autoProfile
	for b.Loop() {
		target, measured, err := sample.fit(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if !measured[0] || target[0] <= 0 {
			b.Fatalf("exposure target %v, measured %v", target, measured)
		}
		before := prefs[0]
		prefs.update(target, measured)
		if prefs[0] != before+.05*(target[0]-before) {
			b.Fatal("unexpected learning rate")
		}
	}
	f := frameState{parts: parts, output: src, aligned: src, size: r.Size()}
	out, steps, _, err := restoreFrame(ctx, f, r.Size(), sample.noise, prefs, nil)
	if err != nil {
		b.Fatal(err)
	}
	if len(steps) == 0 || out.size != r.Size() {
		b.Fatal("missing Auto steps or changed geometry")
	}
	for _, step := range steps {
		if !step.Auto || step.Edit.Sky || !step.Edit.Crop.Empty() {
			b.Fatal("incorrect Auto history")
		}
	}
	for y := range 40 {
		for x := range r.Dx() {
			if out.output.RGBAAt(x, y) != src.RGBAAt(x, y) {
				b.Fatal("Sky changed")
			}
		}
	}
}
