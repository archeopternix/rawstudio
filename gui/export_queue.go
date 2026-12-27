package gui

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/archeopternix/rawstudio/internal/studio"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// Only the UI thread changes the queue. The head owns a separate context
// and worker, independent of preview generations and page lifetimes.
type exportQueue struct {
	post    func(context.Context, func())
	jobs    []*exportJob
	cancel  context.CancelFunc
	workers sync.WaitGroup
}

type exportJob struct {
	sample      *learningSample
	path        string
	photo       studio.Photo
	calibration *studio.Calibration
	edits       []studio.Settings
	options     studio.ExportOptions
}

func (q *exportQueue) contains(path string) bool {
	for _, j := range q.jobs {
		if j.path == path || runtime.GOOS == "windows" && strings.EqualFold(j.path, path) {
			return true
		}
	}
	return false
}

func (s *shell) writing() bool { return len(s.exports.jobs) > 0 }

func (s *shell) cancelExport() {
	if cancel := s.exports.cancel; cancel != nil {
		cancel()
		s.exports.cancel = nil
		s.updateExportStatus()
	}
}

func (s *shell) exportImage() {
	f := s.export
	if f == nil || !s.exporting || !f.valid.Get() || s.doc == nil {
		return
	}
	o, err := f.options()
	if err != nil {
		s.validateExport(f)
		return
	}
	path := f.path.Get()
	if s.exports.contains(path) {
		log.Printf("[WARN] Export already queued: %s", path)
		f.notice.Set("Already queued")
		return
	}
	edits := s.history.active()
	for i := range edits {
		edits[i].Filters = slices.Clone(edits[i].Filters)
		edits[i].Other = slices.Clone(edits[i].Other)
	}
	s.exportFolder = o.Directory

	job := &exportJob{sample: s.learningSample(), path: path, photo: s.doc.photo, calibration: s.calibration, edits: edits, options: o}
	f.job = job
	s.exports.jobs = append(s.exports.jobs, job)
	f.notice.Set("Queued")
	f.valid.Set(false)
	if len(s.exports.jobs) == 1 {
		s.startExport()
	} else {
		s.updateExportStatus()
	}
}

func (s *shell) startExport() {
	q := &s.exports
	job := q.jobs[0]
	ctx, cancel := context.WithCancel(s.ctx)
	q.cancel = cancel
	s.exportProgress.Set(0)
	s.updateExportStatus()
	if s.queueControls != nil {
		s.showError("Export", s.queueControls.Replace(s.exportActions()))
	}
	q.workers.Go(func() {
		_, err := job.photo.ExportHistory(ctx, job.calibration, job.edits, job.options, func(_ string, value float64) {
			q.post(ctx, func() {
				if s.writing() && q.jobs[0] == job {
					s.exportProgress.Set(value)
					s.updateExportStatus()
				}
			})
		})
		// A cancelled job still needs to release its destination and advance.
		q.post(s.ctx, func() { cancel(); s.finishExport(job, err) })
	})
}

func (s *shell) finishExport(job *exportJob, err error) {
	q := &s.exports
	q.jobs[0] = nil
	q.jobs = q.jobs[1:]
	q.cancel = nil
	if err == nil {
		s.learn(job.sample)
	}
	job.sample = nil
	result := "Saved " + job.path
	if errors.Is(err, context.Canceled) {
		result = "Export cancelled"
		log.Printf("[INFO] %s: %s", result, job.path)
	} else if err != nil {
		log.Printf("[ERROR] Export %s: %v", job.path, err)
		result = "Export failed: " + err.Error()
	}
	s.message.Set(result)
	if f := s.export; f != nil && s.exporting && f.job == job {
		f.job = nil
		f.notice.Set(result)
		if err == nil {
			f.saved = job.path
			s.showError("Export", f.body.Replace(s.exportControls(f)))
		} else {
			f.valid.Set(true)
		}
	}
	if s.writing() {
		s.startExport()
		return
	}
	s.exportStatus.Set("")
	if s.queueControls != nil {
		s.showError("Export", s.queueControls.Replace(nil))
	}
}

func (s *shell) updateExportStatus() {
	q := &s.exports
	label := fmt.Sprintf("Exporting %s · %.0f%% · Esc to cancel", filepath.Base(q.jobs[0].path), 100*s.exportProgress.Get())
	if q.cancel == nil {
		label = "Cancelling export…"
	}
	if n := len(q.jobs) - 1; n > 0 {
		label += fmt.Sprintf(" · %d queued", n)
	}
	s.exportStatus.Set(label)
}

func (s *shell) exportActions() yui.Component {
	if !s.writing() {
		return nil
	}
	return yui.Box(yui.BoxStyle{Gap: 8, Align: yui.Stretch}, yui.ProgressBar(s.exportProgress), yui.Button("Cancel active export").OnClick(s.cancelExport))
}

func (s *shell) newCanvas() {
	s.invalidate()
	s.doc = nil
	s.native = nil
	s.original, s.aligned, s.front = nil, nil, nil
	s.first.Set(nil)
	s.second.Set(nil)
	s.output.Set(nil)
	s.view.Set(media.ViewportState{})
	s.split.Set(.5)
	s.showSource.Set(false)
	s.history = editHistory{}
	s.settings = studio.Defaults()
	s.dirty.Set(false)
	s.loaded.Set(false)
	s.filename.Set("Untitled")
	s.details.Set("Develop")
	s.message.Set("Ready")
	s.filter.Set("Tone")
	if s.exporting {
		s.route()
	} else {
		s.showError("New", s.page.Replace(s.develop()))
	}
	s.export = nil
}

type statusSpinner struct {
	widget.WidgetBase
	active  func() bool
	started time.Time
}

func (s *shell) exportSpinner() yui.Component {
	return yui.Native(func() widget.Widget {
		w := &statusSpinner{active: s.writing, started: time.Now()}
		w.SetVisible(true)
		w.SetEnabled(true)
		return w
	})
}
func (w *statusSpinner) Event(widget.Context, event.Event) bool { return false }
func (w *statusSpinner) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(16, 16))
	w.SetBounds(geometry.FromPointSize(geometry.Point{}, size))
	return size
}
func (w *statusSpinner) Draw(ctx widget.Context, c widget.Canvas) {
	if !w.active() {
		return
	}
	b := w.Bounds()
	drawSpinner(c, b.Min.X+b.Width()/2, b.Min.Y+b.Height()/2, 16, ctx.Now().Sub(w.started))
	w.SetNeedsRedraw(true)
	if scheduler, ok := ctx.(widget.AnimationScheduler); ok {
		scheduler.ScheduleAnimationFrame()
	} else {
		ctx.InvalidateRect(b)
	}
}
