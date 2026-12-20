package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/archeopternix/rawstudio/internal/ui/theme"
)

func (s *shell) confirm(question string, proceed func()) {
	if s.confirming {
		return
	}
	if s.ev.Get() == 0 {
		proceed()
		return
	}
	s.confirming = true
	err := s.app.Confirm("Unsaved edits", question, func(ok bool) {
		s.confirming = false
		if ok {
			proceed()
		}
	})
	if err != nil {
		s.confirming = false
		s.app.ShowError("Unsaved edits", err)
	}
}

func (s *shell) closeGuard() bool {
	if s.closing || s.ev.Get() == 0 {
		return true
	}
	s.confirm("Close and discard unsaved edits?", func() { s.closing = true; s.app.Close() })
	return false
}

func (s *shell) bindKeys() {
	key := func(name string, ctrl bool, action func()) {
		s.app.BindShortcuts(yui.Shortcut{Key: name, Ctrl: ctrl, Press: func() {
			if !s.exporting && !s.confirming && s.doc != nil {
				action()
			}
		}})
	}
	s.app.BindShortcuts(yui.Shortcut{Key: "O", Ctrl: true, Press: s.choose})
	key("0", true, s.fit)
	key("1", true, func() { s.zoom(1) })
	key("Equal", true, func() { s.zoomBy(1.25) })
	key("Minus", true, func() { s.zoomBy(.8) })
	key("LeftBracket", false, func() { s.split.Set(max(.15, s.split.Get()-.05)) })
	key("RightBracket", false, func() { s.split.Set(min(.85, s.split.Get()+.05)) })
	s.app.BindShortcuts(yui.Shortcut{Key: "Backslash", Press: func() { s.setBypass(true) }, Release: func() { s.setBypass(false) }})
}

func (s *shell) updateControls() {
	s.loaded.Set(s.doc != nil && !s.loading)
	if s.exporting {
		return
	}
	if err := s.controls.Replace(s.parameterBody()); err != nil {
		log.Print(err)
	}
}

const (
	viewInset  = 24
	viewLabels = 24
)

func (s *shell) viewportSize() image.Point {
	return s.window.Sub(image.Pt(theme.Rail+theme.Panel+2*viewInset, theme.Bar+theme.Status+2*viewInset+viewLabels))
}

func (s *shell) fitScale(src image.Point) float64 {
	area := s.viewportSize()
	return min(float64(max(1, area.X))/float64(src.X), float64(max(1, area.Y))/float64(src.Y))
}

func (s *shell) viewer() yui.Component {
	if s.doc == nil {
		if s.loading {
			return viewport("Loading…")
		}
		return viewport("No image open")
	}
	opts := media.ViewportOptions{Label: "Image preview", View: s.view, Compare: s.second, Split: s.split, MinSplit: .15, MaxSplit: .85}
	label := func(text string) yui.Component {
		return yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Box(yui.BoxStyle{})),
			yui.Text(text).Size(11).Bold().Helper(), yui.Expanded(yui.Box(yui.BoxStyle{}))))
	}
	labels := []yui.Component{label("PREVIEW")}
	if s.bypass {
		labels = []yui.Component{label("ORIGINAL")}
	} else if s.comparing.Get() {
		labels = []yui.Component{label("ORIGINAL"), label("PREVIEW")}
	}
	return yui.Box(yui.BoxStyle{Surface: yui.AccentTint, PaddingX: viewInset, PaddingY: viewInset, Align: yui.Stretch},
		yui.Box(yui.BoxStyle{Height: viewLabels, Horizontal: true}, labels...), yui.Expanded(media.ImageViewport(s.first, opts)))
}

func (s *shell) toggleSplit() {
	if s.doc == nil || s.loading {
		return
	}
	s.comparing.Set(!s.comparing.Get())
	s.bypass = false
	s.publish()
}

func (s *shell) setBypass(on bool) {
	if s.doc == nil || s.exporting || s.loading || s.bypass == on {
		return
	}
	s.bypass = on
	s.publish()
}

func dim(src image.Image) image.Image {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{A: 102}), image.Point{}, draw.Over)
	return dst
}

// Publish both layers in one UI callback. Divider, wheel and pan updates
// belong entirely to ImageViewport and never enqueue a render.
func (s *shell) publish() {
	// A mounted ImageViewport can retain its previous sampled texture at
	// unchanged bounds. Replace only this region after swapping the layers.
	if s.doc == nil {
		s.app.ShowError("Preview", s.canvas.Replace(s.viewer()))
		return
	}
	var first, second image.Image = s.front, nil
	original := s.doc.pristine
	if s.fittedOriginal != nil {
		original = s.fittedOriginal
	}
	if s.bypass {
		first = original
	} else if s.comparing.Get() {
		first, second = original, s.front
	}
	if s.loading {
		first = dim(first)
		if second != nil {
			second = dim(second)
		}
	}
	// GoYUI expresses zoom in primary-layer pixels. Preserve the native
	// magnification when a proxy or comparison mode changes.
	v := s.view.Get()
	if old := s.first.Get(); old != nil && v.Zoom > 0 {
		v.Zoom *= float64(old.Bounds().Dx()) / float64(first.Bounds().Dx())
		s.view.Set(v)
	}
	s.first.Set(first)
	s.second.Set(second)
	s.output.Set(s.front)
	if s.exporting {
		s.app.ShowError("Preview", s.canvas.Replace(s.exportPreview()))
	} else {
		s.app.ShowError("Preview", s.canvas.Replace(s.viewer()))
	}
}

func (s *shell) fit() { s.view.Set(media.ViewportState{}) }

func (s *shell) ratio() float64 {
	if s.first.Get() == nil {
		return 1
	}
	return float64(s.doc.base.Size.X) / float64(s.first.Get().Bounds().Dx())
}

func (s *shell) zoom(scale float64) {
	if s.doc != nil {
		s.view.Set(media.ViewportState{Zoom: min(64, scale*s.ratio())})
	}
}

func (s *shell) zoomBy(factor float64) {
	v := s.view.Get()
	if v.Zoom == 0 {
		v.Zoom = s.fitScale(s.first.Get().Bounds().Size())
	}
	v.Zoom = max(.01, min(64, v.Zoom*factor))
	s.view.Set(v)
}

func (s *shell) zoomLabel() string {
	if s.view.Get().Zoom == 0 {
		return "Fit"
	}
	return fmt.Sprintf("%.0f%%", 100*s.view.Get().Zoom/s.ratio())
}

func (s *shell) cycleZoom() {
	if s.exporting {
		return
	}
	switch z := s.view.Get().Zoom / s.ratio(); {
	case z == 0:
		s.zoom(1)
	case z <= 1:
		s.zoom(2)
	default:
		s.fit()
	}
}
