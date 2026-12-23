package main

import (
	"context"
	"fmt"
	"github.com/archeopternix/rawstudio/filter"
	"image"
	"image/draw"
	"path/filepath"
	"time"

	"github.com/archeopternix/rawstudio/internal/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
)

type document struct {
	openPath      string
	exportOptions *studio.ExportOptions
	photo         studio.Photo
	source        studio.Base
	size          image.Point
	aligned       *image.RGBA
	pristine      *image.RGBA
	draft, view   resolution
}

type resolution struct {
	proxy   *preview.Image
	neutral *image.RGBA
}

func (r *resolution) prepare(ctx context.Context, base *preview.Image, edge int) error {
	if r.proxy != nil {
		return ctx.Err()
	}
	p, err := base.Proxy(ctx, edge)
	if err != nil {
		return err
	}
	neutral := image.NewRGBA(image.Rectangle{Max: p.Size})
	if err := p.Render(ctx, neutral, 0); err != nil {
		return err
	}
	r.proxy, r.neutral = p, neutral
	return nil
}

func (s *shell) decode(ctx context.Context, photo studio.Photo, calibration *studio.Calibration) (*document, error) {
	photo.RawWorkingBytes = s.rawMemory
	base, err := photo.DevelopBase(ctx, calibration)
	if err != nil {
		return nil, err
	}
	if photo.RGB == "pcd" {
		photo.PCDSize = base.Size
	}
	d := &document{photo: photo}
	d.source, d.size = base, base.Image.Bounds().Size()
	linear, err := preview.Linearize(ctx, base.Image)
	if err != nil {
		return nil, err
	}
	if err = d.draft.prepare(ctx, linear, preview.DraftEdge); err != nil {
		return nil, err
	}
	if err = d.view.prepare(ctx, linear, preview.ViewEdge); err != nil {
		return nil, err
	}
	d.pristine, d.aligned = d.view.neutral, d.view.neutral
	return d, nil
}

type work struct {
	ctx        context.Context
	run        func(context.Context) func()
	generation uint64
}

// Only the latest generation may publish immutable frames to the UI.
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
	if s.busy || s.exporting || path == "" {
		return
	}
	s.confirm("Open another image and discard unsaved edits?", func() {
		s.loadDocument(openRequest{path: path})
	})
}

func (s *shell) loadDocument(req openRequest) {
	s.stopTimers()
	s.loading = true
	s.publish()
	s.message.Set("Loading " + filepath.Base(req.path))
	s.updateControls()
	s.submit(func(ctx context.Context) func() {
		result, err := s.readDocument(ctx, req)
		return func() {
			if err != nil {
				s.loading = false
				s.publish()
				s.updateControls()
				s.handleOpenError(req, err)
				return
			}
			d := result.doc
			if d.exportOptions != nil {
				s.filter.Set("")
			}
			s.loading = false
			s.doc = d
			s.calibration = result.calibration
			s.original, s.aligned = d.pristine, d.pristine
			s.bypass = false
			s.split.Set(.5)
			s.settings = studio.Defaults()
			s.dirty.Set(false)
			s.history = result.history
			s.export = nil
			s.refreshHistory()
			s.cropping = s.filter.Get() == "Crop"
			s.filename.Set(filepath.Base(d.photo.Path))
			size := d.size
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
			if d.photo.RGB == "pcd" {
				info += "   Photo CD " + d.source.Resolution
				if len(d.source.Warnings) > 0 {
					result.notice += " · " + d.source.Warnings[0]
				}
			}
			s.details.Set(info)

			s.fit()
			s.swapPreview(d.pristine, d.aligned, d.view.neutral)
			s.message.Set(result.notice)
			s.publish()
			s.updateControls()
		}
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
	d, revision := s.doc, s.revision
	settings, geometry := previewSettings(s.settings, s.cropping)
	s.submit(func(ctx context.Context) func() {
		r := &d.view
		if draft {
			r = &d.draft
		}
		base := studio.Base{Image: r.neutral, Size: d.size}
		back, aligned, err := r.frames(ctx, base, settings, geometry)
		return func() {
			if err != nil {
				s.draftBusy = false
				s.message.Set(err.Error())
				return
			}
			s.swapPreview(r.neutral, aligned, back)
			s.publish()
			s.message.Set("Temporary preview")
			if draft {
				s.draftBusy = false
				if revision != s.revision {
					s.requestDraft()
				}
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

func (s *shell) adjust() {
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

func process(ctx context.Context, base studio.Base, settings studio.Settings) (*image.RGBA, error) {
	img, _, err := studio.Render(ctx, base, settings)
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	dst := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst, ctx.Err()
}

// Snapshot only active operations. The split layer follows spatial changes,
// while the side-by-side original always uses the untouched proxy.
func previewSettings(source studio.Settings, editing bool) (studio.Settings, studio.Settings) {
	var enhanced, aligned studio.Settings
	if !editing {
		enhanced.Crop = source.Crop
		aligned.Crop = source.Crop
	}
	for _, a := range source.Filters {
		op, ok := filter.Lookup(a.Type)
		if !ok || !a.Enabled || op.Min != op.Max && a.Amount == op.Default.Amount {
			continue
		}
		if op.Spatial {
			if editing {
				continue
			}
			aligned.Filters = append(aligned.Filters, a)
		}
		enhanced.Filters = append(enhanced.Filters, a)
	}
	return enhanced, aligned
}

func (r *resolution) frames(ctx context.Context, base studio.Base, settings, geometry studio.Settings) (*image.RGBA, *image.RGBA, error) {
	spatial := geometry.Crop != (image.Rectangle{}) || len(geometry.Filters) > 0
	if !spatial {
		if len(settings.Filters) == 0 {
			return r.neutral, r.neutral, nil
		}
		// Preserve the parallel linear-light exposure path for interactive drags.
		if len(settings.Filters) == 1 && settings.Filters[0].Type == "exposure" {
			dst := image.NewRGBA(r.neutral.Bounds())
			return dst, r.neutral, r.proxy.Render(ctx, dst, float32(settings.Filters[0].Amount))
		}
	}
	enhanced, err := process(ctx, base, settings)
	if err != nil || !spatial {
		return enhanced, r.neutral, err
	}
	if len(settings.Filters) == len(geometry.Filters) {
		return enhanced, enhanced, nil
	}
	aligned, err := process(ctx, base, geometry)
	return enhanced, aligned, err
}
