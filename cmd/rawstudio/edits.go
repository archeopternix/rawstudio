package main

import (
	"context"
	"image"
	"math"
	"time"

	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/studio"
)

func (s *shell) swapPreview(original, aligned, front *image.RGBA) {
	// Cropping or swapping axes changes the frame, not the native zoom.
	// Only the resolution of the proxy changes the display scale.
	scale := float64(s.doc.source.Image.Bounds().Dx()) / float64(s.doc.pristine.Bounds().Dx())
	if original == s.doc.draft.neutral {
		scale *= float64(s.doc.view.neutral.Bounds().Dx()) / float64(original.Bounds().Dx())
	}
	if v := s.view.Get(); v.Zoom > 0 && s.original != nil {
		v.Zoom *= scale / s.ratio()
		s.view.Set(v)
	}
	s.proxyScale = scale
	s.original, s.aligned, s.front = original, aligned, front
}

func (s *shell) discard() {
	if s.loading || s.busy {
		return
	}
	s.stopTimers()
	s.invalidate()
	s.settings = studio.Defaults()
	s.cropping = s.doc != nil && !s.doc.embedded && s.filter.Get() == "Crop"
	s.bypass = false
	s.restorePreview()
	s.updateControls()
}
func (s *shell) restorePreview() {
	if d := s.doc; d != nil {
		s.swapPreview(d.pristine, d.aligned, d.view.neutral)
		s.message.Set("Ready")
		s.publish()
	}
}

// Capture input immediately, but avoid flashing a spinner for short jobs.
func (s *shell) runBusy(label string, work func(context.Context) (func(), error)) {
	if s.busy || s.loading {
		return
	}
	s.stopTimers()
	s.busy = true
	ctx := s.app.Context()
	manager := ctx.OverlayManager()
	overlay := newProcessingOverlay(label)
	manager.PushOverlay(overlay, nil)
	delay := time.AfterFunc(150*time.Millisecond, func() {
		s.app.Post(s.ctx, func() {
			if overlay.closed {
				return
			}
			overlay.started = time.Now()
			overlay.SetNeedsRedraw(true)
			ctx.InvalidateRect(overlay.Bounds())
		})
	})
	s.submit(func(job context.Context) func() {
		finish, err := work(job)
		return func() {
			delay.Stop()
			if err == nil {
				finish()
				if !s.exporting {
					s.updateControls()
					s.refreshHistory()
					s.publish()
				}
			}
			overlay.closed = true
			manager.RemoveOverlay(overlay)
			s.busy = false
			if err != nil {
				s.message.Set(err.Error())
				s.app.ShowError(label, err)
			}
		}
	})
}

// Track native coordinates independently of rounding on the display proxy.
func editedSize(size image.Point, edit studio.Settings) image.Point {
	if !edit.Crop.Empty() {
		size = edit.Crop.Size()
	}
	for _, a := range edit.Filters {
		if a.Type != "rotate" || !a.Enabled {
			continue
		}
		if a.SwapAxes {
			size = image.Pt(size.Y, size.X)
			a.Amount -= math.Copysign(90, a.Amount)
		}
		if a.Autoscale == nil && math.Abs(a.Amount) == 90 {
			size = image.Pt(size.Y, size.X)
		} else if a.Autoscale == nil || *a.Autoscale {
			size = geo.Inscribed(image.Rectangle{Max: size}, a.Amount).Size()
		}
	}
	return size
}

func (s *shell) apply() {
	d := s.doc
	edit, _ := previewSettings(s.settings, false)
	if len(edit.Filters) == 0 && edit.Crop.Empty() {
		s.message.Set("No changes to apply")
		return
	}
	name := s.filter.Get()
	s.runBusy("Applying "+name, func(ctx context.Context) (func(), error) {
		f, err := (frameState{d.view.neutral, d.aligned, d.size}).apply(ctx, edit)
		if err != nil {
			return nil, err
		}
		return s.commitFrame(ctx, f, func() string {
			if s.history.append(name, edit) {
				return "History limited to the last 500 edits"
			}
			return name + " applied"
		})
	})
}
