package gui

import (
	"context"
	"fmt"
	"github.com/archeopternix/rawstudio/filter"
	"image"
	"image/draw"
	"path/filepath"

	"github.com/archeopternix/go-photofilters/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
)

type document struct {
	parts         studio.Parts
	geometry      *preview.Geometry
	colourChanged bool
	photo         studio.Photo
	source        studio.Base
	size          image.Point
	aligned       *image.RGBA
	pristine      *image.RGBA
	draft, view   resolution
	area          image.Point
}

type resolution struct {
	proxy   *preview.Image
	neutral *image.RGBA
}

func (s *shell) decode(ctx context.Context, photo studio.Photo, calibration *studio.Calibration, area image.Point) (*document, error) {
	base, err := photo.DevelopBase(ctx, calibration)
	if err != nil {
		return nil, err
	}
	if photo.RGB == "pcd" {
		if photo.Projection == nil {
			photo.PCDSize = base.Size
		} else {
			photo.PCDSize = photo.Projection.OriginalSize()
		}
		photo.PCD = base.PCD.Settings
	}
	return canvasDocument(ctx, photo, base, area)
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
				s.post(job.ctx, func() {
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
	s.finishActivity()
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
	req.area = s.viewportSize()
	s.invalidate()
	s.dragging = false
	s.loading = true
	s.publish()

	s.updateControls()
	s.calculate("Loading "+filepath.Base(req.path)+"…", func(ctx context.Context) func() {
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
			s.loading = false
			s.native = nil
			s.previewed = false
			s.showSource.Set(false)
			s.doc = d
			s.calibration = result.calibration
			s.original, s.aligned = d.pristine, d.pristine
			s.bypass = false
			s.split.Set(.5)
			s.settings = studio.Defaults()
			d.colourChanged = req.reprocess != nil
			s.dirty.Set(d.colourChanged)
			s.history = result.history
			s.resetSky()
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
				info += "   Photo CD " + d.source.Resolution + "   ·   Image Info"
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
			s.checkResize()
		}
	})
}

func (s *shell) render() {
	d := s.doc
	settings, _ := s.pending()
	draft := !d.parts.Active() && s.dragging && s.filter.Get() != "Sharpen" && !(len(settings.Filters) == 1 && settings.Filters[0].Type == "exposure")
	cached := d.draft
	run := func(ctx context.Context) func() {
		r := &d.view
		if draft {
			size := canvasSize(r.neutral.Bounds().Size(), image.Pt(512, 512))
			if size != r.neutral.Bounds().Size() {
				if cached.neutral == nil {
					small := image.NewRGBA(image.Rectangle{Max: size})
					if err := preview.Fit(ctx, r.neutral, small); err != nil {
						return nil
					}
					cached.neutral = small
				}
				r = &cached
			}
		}
		var back *image.RGBA
		var warning string
		var err error
		if d.parts.Active() {
			parts := d.parts
			var img image.Image
			img, err = parts.Apply(ctx, studio.Base{Image: r.neutral, Size: d.size}, settings, 0)
			if err == nil {
				back = asRGBA(img)
			}
		} else if g := settings.Transform(d.geometry); !draft && g != nil {
			back, err = g.Display(ctx, canvasSize(g.Size(), d.area))
		} else {
			back, warning, err = r.frame(ctx, d.size, settings, draft)
		}
		var before, aligned *image.RGBA
		if err == nil {
			before = splitReference(r.neutral, back)
			aligned = before
			if d.aligned != r.neutral {
				aligned = splitReference(d.aligned, back)
			}
		}
		return func() {
			if err != nil {
				s.processingError(err)
				return
			}
			if draft {
				d.draft = cached
			}
			s.previewed = !draft
			s.swapPreview(before, aligned, back)
			if warning != "" {
				s.message.Set(warning)
			}
			s.publish()
		}
	}
	if s.dragging {
		// Drag updates supersede each other without opening a blocking overlay.
		s.submit(run)
		return
	}
	s.calculate("Previewing "+s.filter.Get()+"…", run)
}

func process(ctx context.Context, base studio.Base, settings studio.Settings) (*image.RGBA, error) {
	out, _, err := processPreview(ctx, base, settings)
	return out, err
}

func processPreview(ctx context.Context, base studio.Base, settings studio.Settings) (*image.RGBA, string, error) {
	img, diagnostics, err := studio.Render(ctx, base, settings)
	if err != nil {
		return nil, "", err
	}
	var warning string
	for _, step := range diagnostics {
		if step.Filter == "Sharpen" && len(step.Warnings) > 0 {
			warning = "Sharpen preview: " + step.Warnings[0]
		}
	}
	return asRGBA(img), warning, ctx.Err()
}
func asRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	dst := image.NewRGBA(image.Rectangle{Max: img.Bounds().Size()})
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst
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

func (r *resolution) frame(ctx context.Context, size image.Point, settings studio.Settings, draft bool) (*image.RGBA, string, error) {
	if r.proxy != nil && len(settings.Filters) == 1 && settings.Filters[0].Type == "exposure" && settings.Crop.Empty() {
		dst := image.NewRGBA(r.neutral.Bounds())
		return dst, "", r.proxy.Render(ctx, dst, float32(settings.Filters[0].Amount))
	}
	return processPreview(ctx, studio.Base{Image: r.neutral, Size: size, Draft: draft}, settings)
}
