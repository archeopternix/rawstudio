package gui

import (
	"context"
	xdraw "golang.org/x/image/draw"
	"image"
	"image/draw"
	"time"

	"github.com/archeopternix/go-photofilters/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
)

func canvasSize(size, area image.Point) image.Point {
	if area.X <= 0 || area.Y <= 0 {
		return size
	}
	if size.X <= area.X && size.Y <= area.Y {
		return size
	}
	if size.X*area.Y > size.Y*area.X {
		return image.Pt(area.X, max(1, (size.Y*area.X+size.X/2)/size.X))
	}
	return image.Pt(max(1, (size.X*area.Y+size.Y/2)/size.Y), area.Y)
}

func canvasDocument(ctx context.Context, photo studio.Photo, base studio.Base, area image.Point) (*document, error) {
	size := base.Image.Bounds().Size()
	linear, err := preview.Reduce(ctx, base.Image, canvasSize(size, area))
	if err != nil {
		return nil, err
	}
	original := image.NewRGBA(image.Rectangle{Max: linear.Size})
	if err = linear.Render(ctx, original, 0); err != nil {
		return nil, err
	}
	return &document{photo: photo, source: base, geometry: base.StartingGeometry(), size: size, area: area, pristine: original, aligned: original, view: resolution{linear, original}}, nil
}

func (s *shell) scheduleResize() {
	if s.resizeTimer != nil {
		s.resizeTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(180*time.Millisecond, func() {
		s.post(s.ctx, func() {
			if s.resizeTimer == timer {
				s.resizeTimer = nil
				s.checkResize()
			}
		})
	})
	s.resizeTimer = timer
}

// Replay only the applied history on a fresh canvas. Cached frames from
// the previous canvas must never participate in the new replay.
func (s *shell) checkResize() {
	if s.doc == nil || s.loading || s.exporting || s.endActivity != nil || s.resizeTimer != nil || s.dragging || s.native != nil || s.bypass {
		return
	}
	d, area := s.doc, s.viewportSize()
	if area.X <= 0 || area.Y <= 0 || area == d.area {
		return
	}
	if canvasSize(d.source.Size, area) == d.pristine.Bounds().Size() && canvasSize(d.size, area) == canvasSize(d.size, d.area) {
		d.area = area
		return
	}
	h := s.history
	h.cache = nil
	s.calculate("Resizing preview…", func(ctx context.Context) func() {
		next, err := canvasDocument(ctx, d.photo, d.source, area)
		if err == nil && (h.cursor > 0 || h.cursor == 0 && len(h.baseline) > 0) {
			var f frameState
			f, err = h.restore(ctx, next, h.cursor)
			if err == nil {
				var install func(*document)
				install, err = f.prepare(ctx)
				if err == nil {
					install(next)
					h.remember(f)
				}
			}
		}
		return func() {
			if err != nil {
				d.area = area
				s.processingError(err)
				return
			}
			next.openPath, next.exportOptions = d.openPath, d.exportOptions
			s.doc = next
			s.previewed = false
			s.history.cache = h.cache
			s.swapPreview(next.pristine, next.aligned, next.view.neutral)
			if s.auto != nil {
				s.previewAuto(true)
			} else if active, _ := previewSettings(s.settings, s.cropping); len(active.Filters) > 0 {
				s.render()
			} else {
				s.publish()
			}
		}
	})
}

func (s *shell) useSource() bool {
	return s.filter == nil || s.filter.Get() == "" || s.showSource != nil && s.showSource.Get()
}

// The split viewport draws both layers in one rectangle. Fit the
// unrotated reference inside that rectangle to avoid stretching it.
func splitReference(ref, front *image.RGBA) *image.RGBA {
	if ref.Bounds().Size() == front.Bounds().Size() {
		return ref
	}
	dst := image.NewRGBA(front.Bounds())
	size := canvasSize(ref.Bounds().Size(), dst.Bounds().Size())
	offset := dst.Bounds().Size().Sub(size).Div(2)
	xdraw.ApproxBiLinear.Scale(dst, image.Rectangle{Max: size}.Add(offset), ref, ref.Bounds(), draw.Src, nil)
	return dst
}

func (s *shell) reference(split bool) *image.RGBA {
	if s.native != nil {
		if s.useSource() {
			if split {
				return s.native.aligned
			}
			return s.native.pristine
		}
		if split {
			return s.native.splitBefore
		}
		return s.native.before
	}
	if s.doc.pristine == nil {
		return s.original
	}
	if s.useSource() {
		if split {
			return s.aligned
		}
		return s.doc.pristine
	}
	if split && s.previewed {
		return s.original
	}
	return s.doc.view.neutral
}

// Native inspection is temporary. Its pixels never replace the canvas
// buffers used for slider changes, analysis, Apply or history navigation.
type inspection struct{ pristine, before, aligned, front, splitBefore *image.RGBA }

func (s *shell) inspect(scale float64) {
	d := s.doc
	edits := s.history.active()
	active, _ := previewSettings(s.settings, s.cropping)
	var session *autoSession
	if s.auto != nil {
		snapshot := *s.auto
		session = &snapshot
	}
	s.calculate("Preparing native view…", func(ctx context.Context) func() {
		src := d.source.Image
		original := image.NewRGBA(image.Rectangle{Max: src.Bounds().Size()})
		draw.Draw(original, original.Bounds(), src, src.Bounds().Min, draw.Src)
		f := frameState{original, original, original.Bounds().Size(), d.source.StartingGeometry()}
		var err error
		for _, edit := range edits {
			if f, err = f.apply(ctx, edit); err != nil {
				return func() { s.processingError(err) }
			}
		}
		view := &inspection{pristine: original, before: f.output, aligned: f.aligned, front: f.output}
		if session != nil {
			next, _, err := session.render(ctx, f, image.Point{}, nil, false)
			if err != nil {
				return func() { s.processingError(err) }
			}
			view.before, view.front = session.before, next.output
		} else if len(active.Filters) > 0 {
			var next frameState
			next, err = f.apply(ctx, active)
			view.front = next.output
			if err != nil {
				return func() { s.processingError(err) }
			}
		}
		view.splitBefore = splitReference(view.before, view.front)
		if view.before == view.aligned {
			view.aligned = view.splitBefore
		} else {
			view.aligned = splitReference(view.aligned, view.front)
		}
		return func() {
			if s.view.Get().Zoom == 0 {
				return
			}
			s.native = view
			v := s.view.Get()
			v.Zoom = scale
			s.view.Set(v)
			s.publish()
		}
	})
}

func (s *shell) leaveInspection() {
	if s.native == nil {
		return
	}
	s.native = nil
	v := s.view.Get()
	v.Zoom = min(64, v.Zoom*s.ratio())
	s.view.Set(v)
	s.publish()
	s.scheduleResize()
}
