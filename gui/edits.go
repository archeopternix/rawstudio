package gui

import (
	"context"
	"image"
	"time"

	geo "github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/archeopternix/rawstudio/internal/studio"
)

func (s *shell) swapPreview(original, aligned, front *image.RGBA) {
	// Cropping or swapping axes changes the frame, not the native zoom.
	// Only the resolution of the proxy changes the display scale.
	scale := float64(s.doc.size.X) / float64(s.doc.view.neutral.Bounds().Dx())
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
	s.dragging = false
	s.resetSky()
	s.previewed = false
	s.showSource.Set(false)
	s.invalidate()
	s.leaveInspection()
	s.settings = studio.Defaults()
	s.cropping = s.doc != nil && s.filter.Get() == "Crop"
	s.bypass = false
	s.restorePreview()
	s.updateControls()
}
func (s *shell) restorePreview() {
	if d := s.doc; d != nil {
		s.swapPreview(d.pristine, d.aligned, d.view.neutral)
		s.message.Set("")
		s.publish()
	}
}

// Superseded jobs lose both their status and their delayed overlay.
func (s *shell) calculate(label string, run func(context.Context) func()) {
	s.submit(func(ctx context.Context) func() {
		publish := run(ctx)
		return func() {
			s.finishActivity()
			if publish != nil {
				publish()
			}
			s.checkResize()
		}
	})
	s.message.Set(label)
	generation := s.generation
	var overlay *processingOverlay
	delay := time.AfterFunc(150*time.Millisecond, func() {
		s.post(s.ctx, func() {
			if generation != s.generation || s.endActivity == nil {
				return
			}
			s.busy = true
			overlay = newProcessingOverlay(label)
			overlay.cancelExport = s.cancelExport
			if label == autoActivity || label == projectionActivity {
				overlay.cancelExport = func() {
					s.invalidate()
					if label == projectionActivity {
						s.message.Set("Calibration cancelled")
					} else {
						s.message.Set("Auto cancelled")
					}
					s.checkResize()
				}
			}
			overlay.started = time.Now()
			s.app.Context().OverlayManager().PushOverlay(overlay, nil)
		})
	})
	s.endActivity = func() {
		delay.Stop()
		if overlay != nil {
			overlay.closed = true
			s.app.Context().OverlayManager().RemoveOverlay(overlay)
			s.busy = false
		}
		if s.message.Get() == label {
			s.message.Set("")
		}
	}
}

func (s *shell) finishActivity() {
	if done := s.endActivity; done != nil {
		s.endActivity = nil
		done()
	}
}

func (s *shell) runBusy(label string, work func(context.Context) (func(), error)) {
	if s.busy || s.loading {
		return
	}
	s.leaveInspection()
	s.calculate(label, func(job context.Context) func() {
		finish, err := work(job)
		return func() {
			if err != nil {
				s.message.Set(err.Error())
				s.showError(label, err)
				return
			}
			s.committing = true
			finish()
			s.committing = false
			if !s.exporting {
				s.updateControls()
				s.refreshHistory()
				s.publish()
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
		size = geo.Rotation(a).OutputSize(size)
	}
	return size
}

func (s *shell) apply() {
	d := s.doc
	edit, geometry := s.pending()
	if s.cropping {
		edit, geometry = previewSettings(s.settings, false)
	}
	if len(edit.Filters)+len(edit.Other) == 0 && edit.Crop.Empty() {
		s.warning("No changes to apply")
		return
	}
	name := s.filter.Get()
	if len(edit.Filters) == 0 && len(edit.Other) > 0 {
		edit.Filters, edit.Other = edit.Other, nil
		edit.Sky = !edit.Sky
	}
	if d.parts.Active() && len(geometry.Filters) == 0 && edit.Crop.Empty() {
		if len(edit.Other) > 0 {
			name = "Image + Sky · " + name
		} else if edit.Sky {
			name = "Sky · " + name
		} else {
			name = "Image · " + name
		}
	}
	reuse := !d.parts.Active() && s.previewed && edit.Crop.Empty() && len(geometry.Filters) == 0
	reuseRotation := s.previewed && edit.Crop.Empty() && name == "Rotation"
	front := s.front
	s.runBusy("Applying "+name, func(ctx context.Context) (func(), error) {
		f := frameState{d.parts, d.view.neutral, d.aligned, d.size, d.geometry}
		if reuse {
			f.output = front
			f.geometry = nil
		} else if g := edit.Transform(d.geometry); g != nil && reuseRotation && front.Bounds().Size() == canvasSize(g.Size(), d.area) {
			f = frameState{studio.Parts{}, front, front, g.Size(), g}
		} else {
			var err error
			f, err = f.applyCanvas(ctx, edit, d.area)
			if err != nil {
				return nil, err
			}
		}
		return s.commitFrame(ctx, f, func() string {
			if s.history.append(name, edit) {
				return "History limited to the last 500 edits"
			}
			return ""
		})
	})
}
