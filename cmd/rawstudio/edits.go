package main

import (
	"context"
	"image"
	"math"

	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
	"time"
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
	edit, spatial := previewSettings(s.settings, false)
	if len(edit.Filters) == 0 && edit.Crop.Empty() {
		s.message.Set("No changes to apply")
		return
	}
	name := s.filter.Get()
	s.runBusy("Applying "+name, func(ctx context.Context) (func(), error) {
		base := studio.Base{Image: d.view.neutral, Size: d.size}
		out, err := process(ctx, base, edit)
		if err != nil {
			return nil, err
		}
		aligned := d.aligned
		if !spatial.Crop.Empty() || len(spatial.Filters) > 0 {
			if aligned == d.view.neutral {
				aligned = out
			} else {
				base.Image = aligned
				aligned, err = process(ctx, base, spatial)
				if err != nil {
					return nil, err
				}
			}
		}
		linear, err := preview.Linearize(ctx, out)
		if err != nil {
			return nil, err
		}
		var draft resolution
		if err = draft.prepare(ctx, linear, preview.DraftEdge); err != nil {
			return nil, err
		}
		return func() {
			d.view = resolution{neutral: out, proxy: linear}
			d.draft, d.aligned, d.size = draft, aligned, editedSize(d.size, edit)
			s.history = append(s.history, edit)
			s.names = append(s.names, name)
			s.settings = studio.Defaults()
			s.dirty.Set(true)
			s.bypass = false
			s.cropping = false
			s.filter.Set("")
			s.swapPreview(d.pristine, aligned, out)
			s.message.Set(name + " applied")
		}, nil
	})
}

func (s *shell) exportImage() {
	photo, edits := s.doc.photo, s.history
	s.runBusy("Exporting PNG", func(ctx context.Context) (func(), error) {
		path, err := photo.ExportEdits(ctx, s.calibration, edits)
		return func() { s.message.Set("Saved " + path) }, err
	})
}
