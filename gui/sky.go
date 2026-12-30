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
	s.showHorizon, s.showReasons, s.placingHorizon = false, false, false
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

func (s *shell) skyPreview() bool {
	return s.selecting || s.placingHorizon || s.overlay || s.showReasons || s.showHorizon
}

func (s *shell) placeHorizon(p image.Point) {
	if !s.placingHorizon || s.loading || s.busy {
		return
	}
	b := s.first.Get().Bounds()
	if !p.In(b) {
		return
	}
	s.sky.ManualY = float64(p.Y-b.Min.Y) / float64(b.Dy())
	s.placingHorizon = false
	s.showHorizon = true
	if !s.sample.Empty() {
		s.calculateSky()
		return
	}
	s.updateControls()
	s.publish()
}

func (s *shell) skyOverlay(src image.Image) image.Image {
	m := s.sky
	b := src.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, src, b.Min, draw.Src)
	if m.Raster != nil && (s.overlay || s.showReasons) {
		r := m.Raster.Bounds()
		diagnostic := s.showReasons && len(m.Reasons) == r.Dx()*r.Dy()
		var mask *image.Gray16
		if !diagnostic {
			mask = m.Scale(b)
		}
		palette := [...]color.RGBA{
			studio.SkyAccepted: {255, 0, 0, 255}, studio.SkyBelowHorizon: {255, 205, 0, 255},
			studio.SkyColorMismatch: {0, 100, 255, 255}, studio.SkyTooDark: {190, 50, 255, 255},
			studio.SkyDisconnected: {0, 235, 95, 255},
		}
		for y := range b.Dy() {
			sy := (2*y + 1) * r.Dy() / (2 * b.Dy())
			for x := range b.Dx() {
				sx := (2*x + 1) * r.Dx() / (2 * b.Dx())
				tint := palette[studio.SkyAccepted]
				a := uint32(32768)
				if diagnostic {
					tint = palette[m.Reasons[sy*r.Dx()+sx]]
				} else {
					a = uint32(mask.Gray16At(b.Min.X+x, b.Min.Y+y).Y) / 2
				}
				if a == 0 {
					continue
				}
				px, py := b.Min.X+x, b.Min.Y+y
				p := dst.RGBAAt(px, py)
				mix := func(v, t byte) byte { return byte((uint32(v)*(65535-a) + uint32(t)*uint32(p.A)/255*a) / 65535) }
				dst.SetRGBA(px, py, color.RGBA{R: mix(p.R, tint.R), G: mix(p.G, tint.G), B: mix(p.B, tint.B), A: p.A})
			}
		}
	}
	if s.showHorizon && !s.placingHorizon && (m.Mode == studio.HorizonManual || len(m.Horizon) > 0) {
		yellow := color.RGBA{255, 240, 0, 255}
		for x := range b.Dx() {
			y := int(m.ManualY*float64(b.Dy()) + .5)
			if m.Mode == studio.HorizonAuto {
				y = m.Horizon[x*len(m.Horizon)/b.Dx()] * b.Dy() / m.Raster.Bounds().Dy()
			}
			dst.SetRGBA(b.Min.X+x, b.Min.Y+y, yellow)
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
	recalc := func(featherOnly bool) {
		if !s.selecting && s.sky.Raster != nil && !s.sample.Empty() {
			s.detectSky(s.overlay, featherOnly)
		}
	}
	modes := []yui.RadioOption{{ID: "auto", Label: "Auto"}, {ID: "manual", Label: "Manual"}, {ID: "off", Label: "Off"}}
	choose := func(id string) {
		s.invalidate()
		s.selecting = false
		s.placingHorizon = id == "manual"
		s.showHorizon = id != "off"
		s.sky.Horizon = nil
		switch id {
		case "manual":
			s.sky.Mode = studio.HorizonManual
			s.sky.Reasons = nil
			s.sky.Raster = nil
			s.overlay, s.showReasons = false, false
			s.bypass = false
			s.showSource.Set(false)
		case "off":
			s.sky.Mode = studio.HorizonOff
		default:
			s.sky.Mode = studio.HorizonAuto
		}
		if !s.placingHorizon && !s.sample.Empty() {
			s.calculateSky()
			return
		}
		s.updateControls()
		s.publish()
	}
	controls := []yui.Component{
		yui.Text("Horizon").Bold(),
		yui.Radio("Horizon", modes, yui.NewValue(modes[s.sky.Mode].ID), choose),
	}
	if s.sky.Mode == studio.HorizonManual {
		controls = append(controls, yui.Button("Place horizon on image").OnClick(func() { choose("manual") }))
	}
	if s.sky.Mode != studio.HorizonOff {
		controls = append(controls, yui.CheckboxWith("Show horizon", yui.NewValue(s.showHorizon), yui.CheckboxOptions{OnChange: func(v bool) { s.showHorizon = v; s.publish() }}))
	}
	controls = append(controls, yui.CheckboxWith("Show rejection reasons", yui.NewValue(s.showReasons), yui.CheckboxOptions{OnChange: func(v bool) {
		s.showReasons = v
		if v && len(s.sky.Reasons) == 0 && !s.sample.Empty() && !s.placingHorizon {
			s.detectSky(s.overlay, false)
			return
		}
		s.updateControls()
		s.publish()
	}}))
	if s.showReasons {
		for _, line := range []string{"Red · Accepted sky", "Yellow · Below horizon", "Blue · Color mismatch", "Purple · Too dark", "Green · Disconnected"} {
			controls = append(controls, yui.Text(line).Helper())
		}
	}
	if s.placingHorizon {
		info = "Click the horizon in the preview."
	}
	feather := func(v float32) { s.sky.Feather = int(v); recalc(true) }
	sample := yui.Button("Select sky sample").Primary()
	if ready {
		sample.Secondary()
	}
	threshold := yui.NewValue(float32(s.sky.Threshold))
	change := func(v float32) { s.sky.Threshold = float64(v); recalc(false) }
	return yui.Box(yui.BoxStyle{Gap: 12, Align: yui.Stretch},
		sample.Disabled(s.placingHorizon).OnClick(func() {
			s.invalidate()
			s.leaveInspection()
			s.selecting = true
			s.showReasons = false
			s.placingHorizon = false
			s.sky.Raster = nil
			s.sky.Reasons = nil
			s.sky.Horizon = nil
			s.sample = image.Rectangle{}
			s.overlay = false
			s.updateControls()
			s.bypass = false
			s.showSource.Set(false)
			s.publish()
		}),
		yui.Text(info).Helper(),
		yui.Button("Calculate mask").Disabled(s.sample.Empty() || s.placingHorizon).OnClick(s.calculateSky),
		yui.CheckboxWith("Show mask overlay", yui.NewValue(s.overlay), yui.CheckboxOptions{OnChange: func(v bool) {
			s.overlay = v && ready
			s.selecting = false
			s.publish()
			s.updateControls()
		}}),
		yui.Box(yui.BoxStyle{Gap: 6, Align: yui.Stretch}, controls...),
		yui.SliderWithOptions("Sky threshold", .1, studio.MaxSkyThreshold, .1, threshold, yui.SliderOptions{Wheel: true, OnEnd: change, OnCancel: change, OnChange: func(v float32) { s.sky.Threshold = float64(v) }}),
		yui.CheckboxWith("Include enclosed sky areas", yui.NewValue(s.sky.Enclosed), yui.CheckboxOptions{OnChange: func(v bool) { s.sky.Enclosed = v; recalc(false) }}),
		yui.SliderWithOptions("Feather width (px)", 0, 10, 1, yui.NewValue(float32(s.sky.Feather)), yui.SliderOptions{Wheel: true, OnEnd: feather, OnCancel: feather, OnChange: func(v float32) { s.sky.Feather = int(v) }}),
		yui.Button("Apply mask").Primary().Disabled(!changed || s.selecting).OnClick(func() { s.commitMask(false) }),
		yui.Button("Remove mask").Secondary().Disabled(!s.hasMask.Get()).OnClick(func() { s.commitMask(true) }))
}

func (s *shell) calculateSky() { s.detectSky(true, false) }

func (s *shell) detectSky(show, featherOnly bool) {
	d := s.doc
	if s.sample.Empty() {
		return
	}
	m := s.sky
	// Committed masks can predate edits to the source image.
	reuse := featherOnly && m.Raster != d.parts.Mask.Raster && len(m.Reasons) > 0
	if !reuse {
		m.Horizon, m.Reasons, m.Raster = nil, nil, nil
	}
	w, h := float64(d.size.X), float64(d.size.Y)
	r := s.sample
	m.Sample = [4]float64{float64(r.Min.X) / w, float64(r.Min.Y) / h, float64(r.Max.X) / w, float64(r.Max.Y) / h}
	s.selecting = false
	s.sky.Raster = nil
	s.sky.Horizon, s.sky.Reasons = nil, nil
	s.overlay = false
	s.updateControls()
	s.publish()
	edits := s.history.active()
	s.runBusy("Calculating sky mask", func(ctx context.Context) (func(), error) {
		var err error
		if reuse {
			err = m.Refeather(ctx)
		} else {
			err = m.DetectEdits(ctx, d.source, edits)
		}
		if err != nil {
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
