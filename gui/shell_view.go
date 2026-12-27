package gui

import (
	"fmt"
	"github.com/archeopternix/rawstudio/filter/api"
	geometry "github.com/archeopternix/rawstudio/filter/geometry/gui"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"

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
		s.showError("Unsaved edits", err)
	}
}

func (s *shell) closeGuard() bool {
	if s.busy || s.writing() {
		return false
	}
	if s.closing || !s.dirty.Get() {
		return true
	}
	s.confirm("Close and discard unsaved edits?", func() { s.closing = true; s.app.Close() })
	return false
}

func (s *shell) bindKeys() {
	key := func(name string, ctrl bool, action func()) {
		s.app.BindShortcuts(yui.Shortcut{Key: name, Ctrl: ctrl, Press: func() {
			if !s.busy && !s.exporting && !s.confirming && s.doc != nil {
				action()
			}
		}})
	}
	s.app.BindShortcuts(yui.Shortcut{Key: "O", Ctrl: true, Press: s.choose})
	key("S", true, s.saveEdits)
	key("L", true, s.loadEdits)
	key("Z", true, s.undo)
	key("Y", true, s.redo)
	s.app.BindShortcuts(yui.Shortcut{Key: "Z", Ctrl: true, Shift: true, Press: s.redo}, yui.Shortcut{Key: "Escape", Press: s.cancelExport})
	key("0", true, s.fit)
	key("1", true, func() { s.zoom(1) })
	key("Equal", true, func() { s.zoomBy(1.25) })
	key("Minus", true, func() { s.zoomBy(.8) })
	key("LeftBracket", false, func() { s.split.Set(max(.15, s.split.Get()-.05)) })
	key("RightBracket", false, func() { s.split.Set(min(.85, s.split.Get()+.05)) })
	s.app.BindShortcuts(yui.Shortcut{Key: "Backslash", Press: func() { s.setBypass(true) }, Release: func() { s.setBypass(false) }})
}

func (s *shell) updateControls() {
	s.pickingBalance = false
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
	return area.Sub(image.Pt(2, 2))
}

// Each pane shares zoom and pan, but projects the pan onto its own
// scrollable area. A cropped image can fit while the original overflows.
type boundedView struct {
	yui.Value[media.ViewportState]
	source image.Image
	area   func() image.Point
}

func limitPan(v media.ViewportState, src, box image.Point) media.ViewportState {
	limit := func(pixels, available, offset int) int {
		if v.Zoom <= 0 || available <= 0 {
			return 0
		}
		overflow := max(0, int(math.Round(float64(pixels)*min(64, v.Zoom)))-available)
		// Centering a negative odd difference truncates toward zero.
		return max(overflow/2-overflow, min(overflow/2, offset))
	}
	v.Pan = image.Pt(limit(src.X, box.X, v.Pan.X), limit(src.Y, box.Y, v.Pan.Y))
	return v
}
func (v boundedView) Get() media.ViewportState {
	return limitPan(v.Value.Get(), v.source.Bounds().Size(), v.area())
}
func (v boundedView) Set(next media.ViewportState) {
	v.Value.Set(limitPan(next, v.source.Bounds().Size(), v.area()))
}

func (s *shell) fitScale(src image.Point) float64 {
	area := s.viewportSize()
	return min(float64(max(1, area.X))/float64(src.X), float64(max(1, area.Y))/float64(src.Y))
}

func (s *shell) showOnlySource() bool {
	return s.bypass || s.showSource != nil && s.showSource.Get() && !s.side.Get() && (!s.comparing.Get() || s.cropping)
}

func (s *shell) viewer() yui.Component {
	if s.doc == nil {
		if s.loading {
			return viewport("Loading…")
		}
		return viewport("No image open")
	}
	view := boundedView{s.view, s.first.Get(), s.viewportSize}
	opts := media.ViewportOptions{Label: "Image preview", OnPick: s.pickBalance, View: view, Compare: s.second, Split: s.split, MinSplit: .15, MaxSplit: .85}
	label := func(text string) yui.Component {
		return yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Box(yui.BoxStyle{})),
			yui.Text(text).Size(11).Bold().Helper(), yui.Expanded(yui.Box(yui.BoxStyle{}))))
	}
	if s.placingHorizon {
		opts.OnPick = s.placeHorizon
	}
	before := "BEFORE"
	if s.useSource() {
		before = "ORIGINAL"
	}
	title := "ENHANCED"
	if s.selecting {
		title = "DRAG TO SAMPLE SKY"
	} else if s.placingHorizon {
		title = "CLICK TO PLACE HORIZON"
	} else if s.showReasons {
		title = "SKY CLASSIFICATION"
	} else if s.overlay {
		title = "SKY MASK"
	}
	labels := []yui.Component{label(title)}
	if s.showOnlySource() {
		labels = []yui.Component{label("ORIGINAL")}
	} else if s.side.Get() || s.comparing.Get() && !s.cropping && !s.skyPreview() {
		labels = []yui.Component{label(before), label(title)}
	}
	content := framedViewport(s.first, opts)
	if !s.showOnlySource() {
		if s.selecting && !s.loading {
			frame := &imageFrame{}
			e := s.editor()
			e.Crop = &s.sample
			e.Change = func(bool) { s.sky.Raster = nil; s.updateControls() }
			content = frame.wrap(geometry.SampleCanvas(e, s.first.Get(), view, frame.record))
		} else if s.cropping && !s.loading {
			for _, p := range panels {
				if overlay, ok := p.gui.(api.Overlay[yui.Component, yui.Value[media.ViewportState]]); ok && p.name == s.filter.Get() {
					frame := &imageFrame{}
					content = frame.wrap(overlay.Canvas(s.editor(), s.first.Get(), view, frame.record))
				}
			}
		}
		if s.side.Get() {
			ref := s.reference(false)
			left := framedViewport(yui.NewValue[image.Image](ref), media.ViewportOptions{Label: before, View: boundedView{s.view, ref, s.viewportSize}})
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
	s.scheduleResize()
	s.comparing.Set(!s.comparing.Get())
	if s.cropping {
		s.publish()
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
	s.scheduleResize()
	s.bypass = false
	s.fit()
	s.publish()
}
func (s *shell) setBypass(on bool) {
	if s.busy || s.doc == nil || s.exporting || s.loading || s.bypass == on {
		return
	}
	s.bypass = on
	s.publish()
	if !on {
		s.checkResize()
	}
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
		s.showError("Preview", s.canvas.Replace(s.viewer()))
		return
	}
	var first, second image.Image = s.front, nil
	if s.native != nil {
		first = s.native.front
	}
	if s.skyPreview() && !s.selecting && !s.showOnlySource() {
		first = s.skyOverlay(first)
	}
	if s.showOnlySource() {
		first = s.doc.pristine
		if s.native != nil {
			first = s.native.pristine
		}
	} else if s.comparing.Get() && !s.cropping && !s.skyPreview() {
		first, second = s.reference(true), first
	}
	if s.loading {
		first = dim(first)
		if second != nil {
			second = dim(second)
		}
	}

	s.first.Set(first)
	s.second.Set(second)
	s.output.Set(s.doc.view.neutral)
	if s.exporting {
		s.showError("Preview", s.canvas.Replace(s.exportPreview()))
	} else {
		s.showError("Preview", s.canvas.Replace(s.viewer()))
	}
}

func (s *shell) fit() { s.leaveInspection(); s.view.Set(media.ViewportState{}); s.checkResize() }

func (s *shell) ratio() float64 {
	if s.native != nil {
		return 1
	}
	return max(1, s.proxyScale)
}

func (s *shell) zoom(scale float64) {
	if s.doc != nil {
		s.view.Set(media.ViewportState{Zoom: min(64, scale*s.ratio())})
		if s.app != nil && scale >= 1 && s.native == nil && s.ratio() > 1 && !s.loading && s.endActivity == nil {
			s.inspect(scale)
		}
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
