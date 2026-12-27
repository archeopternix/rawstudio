package gui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
)

func (s *shell) resetSky() {
	s.selecting, s.overlay = false, false
	s.other = studio.Defaults()
	s.sky = studio.SkyMask{Threshold: 3}
	s.sample = image.Rectangle{}
	active := s.doc != nil && s.doc.parts.Active()
	s.hasMask.Set(active)
	if active {
		s.sky = s.doc.parts.Mask
		a := s.sky.Sample
		w, h := float64(s.doc.size.X), float64(s.doc.size.Y)
		s.sample = image.Rect(int(a[0]*w+.5), int(a[1]*h+.5), int(a[2]*w+.5), int(a[3]*h+.5))
	} else {
		s.skyActive.Set(false)
		s.imageActive.Set(true)
	}
}

func (s *shell) pending() (studio.Settings, studio.Settings) {
	edit, spatial := previewSettings(s.settings, s.cropping)
	if s.doc != nil && s.doc.parts.Active() && !s.cropping && s.filter.Get() != "Rotation" {
		edit.Sky = s.skyActive.Get()
		other, _ := previewSettings(s.other, false)
		edit.Other = other.Filters
	}
	return edit, spatial
}

func (s *shell) selectPart(sky bool) {
	if s.busy || s.loading || !s.hasMask.Get() || sky == s.skyActive.Get() {
		return
	}
	s.skyActive.Set(sky)
	s.imageActive.Set(!sky)
	if s.filter.Get() == "Sky" || s.cropping || s.filter.Get() == "Rotation" {
		return
	}
	s.settings, s.other = s.other, s.settings
	s.updateControls()
	s.change(true)
}

func skyOverlay(src image.Image, m studio.SkyMask) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	mask := m.Scale(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := dst.RGBAAt(x, y)
			a := uint32(mask.Gray16At(x, y).Y) / 2
			mix := func(v, t byte) byte { return byte((uint32(v)*(65535-a) + uint32(t)*a) / 65535) }
			dst.SetRGBA(x, y, color.RGBA{R: mix(p.R, p.A), G: mix(p.G, 0), B: mix(p.B, 0), A: p.A})
		}
	}
	return dst
}

func (s *shell) skyPanel() yui.Component {
	ready := s.sky.Raster != nil
	changed := ready && s.sky.Raster != s.doc.parts.Mask.Raster
	info := "Drag over a representative patch of sky."
	if ready {
		info = fmt.Sprintf("Sky coverage %.1f%%   %s", s.sky.Coverage*100, s.sky.Warning)
		if s.sample.Empty() {
			info = "Mask transformed. Select a new sample to recalculate."
		}
	}
	recalc := func() {
		if !s.selecting && s.sky.Raster != nil && !s.sample.Empty() {
			s.detectSky(s.overlay)
		}
	}
	threshold := yui.NewValue(float32(s.sky.Threshold))
	change := func(v float32) { s.sky.Threshold = float64(v); recalc() }
	return yui.Box(yui.BoxStyle{Gap: 12, Align: yui.Stretch},
		yui.Button("Select sky sample").Secondary().OnClick(func() {
			s.invalidate()
			s.leaveInspection()
			s.selecting = true
			s.sample = image.Rectangle{}
			s.overlay = false
			s.updateControls()
			s.bypass = false
			s.showSource.Set(false)
			s.publish()
		}),
		yui.Text(info).Helper(),
		yui.Button("Calculate mask").Disabled(s.sample.Empty()).OnClick(s.calculateSky),
		yui.CheckboxWith("Show mask overlay", yui.NewValue(s.overlay), yui.CheckboxOptions{OnChange: func(v bool) {
			s.overlay = v && ready
			s.selecting = false
			s.publish()
			s.updateControls()
		}}),
		yui.SliderWithOptions("Sky threshold", .1, 10, .1, threshold, yui.SliderOptions{Wheel: true, OnEnd: change, OnCancel: change, OnChange: func(v float32) { s.sky.Threshold = float64(v) }}),
		yui.CheckboxWith("Include enclosed sky areas", yui.NewValue(s.sky.Enclosed), yui.CheckboxOptions{OnChange: func(v bool) { s.sky.Enclosed = v; recalc() }}),
		yui.Button("Apply mask").Primary().Disabled(!changed || s.selecting).OnClick(func() { s.commitMask(false) }),
		yui.Button("Remove mask").Secondary().Disabled(!s.hasMask.Get()).OnClick(func() { s.commitMask(true) }),
		yui.Separator(),
		yui.Button("Save edits").OnClick(s.saveEdits),
		yui.Button("Load edits").OnClick(s.loadEdits))
}

func (s *shell) calculateSky() { s.detectSky(true) }

func (s *shell) detectSky(show bool) {
	d := s.doc
	if s.sample.Empty() {
		return
	}
	m := s.sky
	w, h := float64(d.size.X), float64(d.size.Y)
	r := s.sample
	m.Sample = [4]float64{float64(r.Min.X) / w, float64(r.Min.Y) / h, float64(r.Max.X) / w, float64(r.Max.Y) / h}
	s.selecting = false
	s.sky.Raster = nil
	s.overlay = false
	s.updateControls()
	s.publish()
	s.runBusy("Calculating sky mask", func(ctx context.Context) (func(), error) {
		if err := m.Detect(ctx, d.view.neutral); err != nil {
			return nil, err
		}
		return func() { s.sky = m; s.overlay = show }, nil
	})
}

func (s *shell) commitMask(remove bool) {
	m, d := s.sky, s.doc
	edit, name := studio.Settings{Mask: &m}, "Apply sky mask"
	if !remove && (m.Raster == nil || m.Raster == d.parts.Mask.Raster) {
		return
	}
	if remove {
		edit, name = studio.Settings{RemoveMask: true}, "Remove sky mask"
	}
	s.runBusy(name, func(ctx context.Context) (func(), error) {
		f := frameState{d.parts, d.view.neutral, d.aligned, d.size, d.geometry}
		next, err := f.applyAt(ctx, edit, d.area)
		if err != nil {
			return nil, err
		}
		return s.commitFrame(ctx, next, func() string { s.history.append(name, edit); return "" })
	})
}
