package main

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"time"

	"github.com/archeopternix/rawstudio/internal/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
)

type document struct {
	photo       studio.Photo
	base        *preview.Image
	pristine    *image.RGBA
	draft, view resolution
	embedded    bool
	fitted      [2]*image.RGBA
	originalFit *image.RGBA
}

type resolution struct {
	proxy   *preview.Image
	buffers [2]*image.RGBA
}

func (r *resolution) prepare(ctx context.Context, base *preview.Image, edge int) error {
	if r.proxy != nil {
		return ctx.Err()
	}
	p, err := base.Proxy(ctx, edge)
	if err != nil {
		return err
	}
	r.proxy = p
	for i := range r.buffers {
		r.buffers[i] = image.NewRGBA(image.Rectangle{Max: p.Size})
	}
	return nil
}

func (s *shell) decode(ctx context.Context, path string) (*document, error) {
	photo, err := studio.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	photo.RawWorkingBytes = s.rawMemory
	base, err := photo.DevelopBase(ctx, s.calibration)
	if err != nil && !base.Embedded {
		return nil, err
	}
	d := &document{photo: photo, embedded: base.Embedded}
	d.base, err = preview.Linearize(ctx, base.Image)
	if err != nil {
		return nil, err
	}
	if err = d.draft.prepare(ctx, d.base, preview.DraftEdge); err != nil {
		return nil, err
	}
	d.pristine = image.NewRGBA(image.Rectangle{Max: d.draft.proxy.Size})
	if err = d.draft.proxy.Render(ctx, d.pristine, 0); err != nil {
		return nil, err
	}
	return d, nil
}

type work struct {
	ctx        context.Context
	run        func(context.Context) func()
	generation uint64
}

// The UI thread owns generation, the visible frame and the queue's producer.
// A single consumer writes only the opposite slot. Queuing another write
// invalidates any pending publication before that slot can be reused.
func (s *shell) worker() {
	defer close(s.done)
	for {
		select {
		case <-s.ctx.Done():
			return
		case job := <-s.jobs:
			if job.ctx.Err() != nil {
				continue
			}
			publish := job.run(job.ctx)
			if job.ctx.Err() == nil && publish != nil {
				s.app.Post(job.ctx, func() {
					if s.generation == job.generation {
						publish()
					}
				})
			}
		}
	}
}

func (s *shell) invalidate() {
	s.generation++
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *shell) submit(run func(context.Context) func()) {
	s.invalidate()
	ctx, cancel := context.WithCancel(s.ctx)
	s.cancel = cancel
	select {
	case <-s.jobs:
	default:
	}
	s.jobs <- work{ctx, run, s.generation}
}

func (s *shell) open(path string) {
	if path == "" {
		return
	}
	s.confirm("Open another image and discard unsaved edits?", func() {
		s.stopTimers()
		s.loading = true
		s.publish()
		s.message.Set("Loading " + filepath.Base(path))
		s.updateControls()
		s.submit(func(ctx context.Context) func() {
			d, err := s.decode(ctx, path)
			return func() {
				s.loading = false
				if err != nil {
					s.message.Set("Load failed")
					s.publish()
					s.updateControls()
					if s.doc != nil {
						s.render(false)
					}
					s.app.ShowError("Open image", err)
					return
				}
				s.doc = d
				s.fittedOriginal = nil
				s.bypass = false
				s.split.Set(.5)
				s.ev.Set(0)
				s.filename.Set(filepath.Base(d.photo.Path))
				size := d.base.Size
				info := fmt.Sprintf("%d × %d", size.X, size.Y)
				m := d.photo.Info.Metadata
				if m.ISO != 0 {
					info += fmt.Sprintf("   ISO %d", m.ISO)
				}
				if m.ExposureSeconds > 0 {
					info += fmt.Sprintf("   %.4g s", m.ExposureSeconds)
				}
				if m.Aperture > 0 {
					info += fmt.Sprintf("   f/%.1f", m.Aperture)
				}
				if d.embedded {
					info += "   Embedded JPEG only · RAW development unavailable"
				}
				s.details.Set(info)
				s.slot = 0
				s.front = d.pristine
				s.fit()
				s.publish()
				s.updateControls()
				s.render(false)
			}
		})
	})
}

func (s *shell) render(draft bool) {
	if s.doc == nil || s.loading {
		return
	}
	if draft {
		s.lastDraft = time.Now()
	}
	s.draftBusy = draft
	d, ev, slot := s.doc, s.ev.Get(), 1-s.slot
	var fit image.Point
	if draft && s.view.Get().Zoom == 0 {
		area := s.viewportSize()
		src := d.pristine.Bounds().Size()
		if area.X > 0 && area.Y > 0 && area.X <= preview.ViewEdge && area.Y <= preview.ViewEdge {
			scale := s.fitScale(src)
			fit = image.Pt(max(1, int(float64(src.X)*scale)), max(1, int(float64(src.Y)*scale)))
		}
	}
	s.submit(func(ctx context.Context) func() {
		r, edge := &d.view, preview.ViewEdge
		if draft {
			r, edge = &d.draft, preview.DraftEdge
		}
		if r.prepare(ctx, d.base, edge) != nil {
			return nil
		}
		back := r.buffers[slot]
		if r.proxy.Render(ctx, back, ev) != nil {
			return nil
		}
		var original *image.RGBA
		if fit.X > 0 {
			b := image.Rectangle{Max: fit}
			if d.originalFit == nil || d.originalFit.Bounds() != b {
				dst := image.NewRGBA(b)
				if preview.Fit(ctx, d.pristine, dst) != nil {
					return nil
				}
				d.originalFit = dst
			}
			if d.fitted[slot] == nil || d.fitted[slot].Bounds() != b {
				d.fitted[slot] = image.NewRGBA(b)
			}
			if preview.Fit(ctx, back, d.fitted[slot]) != nil {
				return nil
			}
			original, back = d.originalFit, d.fitted[slot]
		}
		return func() {
			s.fittedOriginal = original
			s.slot, s.front = slot, back
			s.publish()
			if draft {
				s.message.Set("Draft")
				s.draftBusy = false
				if ev != s.ev.Get() {
					s.requestDraft()
				}
			} else {
				s.message.Set("Ready")
			}
		}
	})
}

func (s *shell) stopTimers() {
	s.draftBusy = false
	if s.draftTimer != nil {
		s.draftTimer.Stop()
		s.draftTimer = nil
	}
	if s.idleTimer != nil {
		s.idleTimer.Stop()
		s.idleTimer = nil
	}
}

type renderTimer struct{ *time.Timer }

// Expiry is delivered on the UI thread. A stopped timer may already have
// queued its callback, so check the timer identity again before dispatch.
func (s *shell) schedule(target **renderTimer, delay time.Duration, draft bool) {
	timer := &renderTimer{}
	timer.Timer = time.AfterFunc(delay, func() {
		s.app.Post(s.ctx, func() {
			if *target == timer {
				*target = nil
				s.render(draft)
			}
		})
	})
	*target = timer
}

func (s *shell) adjust(_ float32) {
	if s.loading {
		return
	}
	s.requestDraft()
	if s.idleTimer != nil {
		s.idleTimer.Stop()
	}
	s.schedule(&s.idleTimer, 120*time.Millisecond, false)
}

func (s *shell) requestDraft() {
	// Coalesce raw pointer events first. Cancelling on every mouse move
	// would starve the worker when events arrive faster than it renders.
	if s.draftBusy {
		return
	}
	if delay := 16*time.Millisecond - time.Since(s.lastDraft); delay <= 0 {
		if s.draftTimer != nil {
			s.draftTimer.Stop()
			s.draftTimer = nil
		}
		s.render(true)
	} else if s.draftTimer == nil {
		s.schedule(&s.draftTimer, delay, true)
	}
}

func (s *shell) commit(ev float32) {
	s.stopTimers()
	s.ev.Set(ev)
	s.render(false)
}
