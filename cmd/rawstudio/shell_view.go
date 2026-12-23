package main

import (
	"fmt"
	"github.com/archeopternix/rawstudio/filter/api"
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
	if !s.dirty.Get() {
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
	if s.closing || !s.dirty.Get() {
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
	area := s.window.Sub(image.Pt(theme.Rail+theme.Panel+2*viewInset, theme.Bar+theme.Status+2*viewInset+viewLabels))
	if s.side.Get() && !s.bypass {
		area.X = (area.X - 8) / 2
	}
	return area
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
	labels := []yui.Component{label("ENHANCED")}
	if s.bypass {
		labels = []yui.Component{label("ORIGINAL")}
	} else if s.side.Get() || s.comparing.Get() && !s.cropping {
		labels = []yui.Component{label("ORIGINAL"), label("ENHANCED")}
	}
	var content yui.Component = media.ImageViewport(s.first, opts)
	if !s.bypass {
		if s.cropping && !s.loading {
			for _, p := range panels {
				if overlay, ok := p.gui.(api.Overlay[yui.Component, yui.Value[media.ViewportState]]); ok && p.name == s.filter.Get() {
					content = overlay.Canvas(s.editor(), s.first.Get(), s.view)
				}
			}
		}
		if s.side.Get() {
			left := media.ImageViewport(yui.NewValue[image.Image](s.original), media.ViewportOptions{Label: "Original", View: s.view})
			content = yui.Box(yui.BoxStyle{Horizontal: true, Gap: 8}, yui.Expanded(left), yui.Expanded(content))
		}
	}
	return yui.Box(yui.BoxStyle{Surface: yui.AccentTint, PaddingX: viewInset, PaddingY: viewInset, Align: yui.Stretch},
		yui.Box(yui.BoxStyle{Height: viewLabels, Horizontal: true}, labels...), yui.Expanded(content))
}

func (s *shell) toggleSplit() {
	if s.doc == nil || s.loading {
		return
	}
	s.side.Set(false)
	s.comparing.Set(!s.comparing.Get())
	if s.cropping {
		s.editCrop(false)
		return
	}
	s.bypass = false
	s.publish()
}

func (s *shell) toggleSide() {
	if s.doc == nil || s.loading {
		return
	}
	s.comparing.Set(false)
	s.side.Set(!s.side.Get())
	s.bypass = false
	s.fit()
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
	if s.bypass {
		first = s.original
	} else if s.comparing.Get() && !s.cropping {
		first, second = s.aligned, s.front
	}
	if s.loading {
		first = dim(first)
		if second != nil {
			second = dim(second)
		}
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
	return float64(s.doc.base.Size.X) / float64(s.original.Bounds().Dx())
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
