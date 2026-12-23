package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
)

func TestExportDefaults(t *testing.T) {
	s := shell{doc: &document{}, exportFolder: t.TempDir()}
	f := s.newExportForm()
	o, err := f.options()
	if err != nil || !o.JPEG || o.Quality != 93 || o.MaxEdge != 0 || f.resize.Get() {
		t.Fatal(o, err)
	}
	f.resize.Set(true)
	o, err = f.options()
	if err != nil || o.MaxEdge != 2048 {
		t.Fatal(o, err)
	}
	s.doc.exportOptions = &studio.ExportOptions{JPEG: false, Quality: 81, MaxEdge: 1250}
	o, err = s.newExportForm().options()
	if err != nil || o.JPEG || o.Quality != 81 || o.MaxEdge != 1250 {
		t.Fatal(o, err)
	}
}

func TestExportQueueAcrossDocuments(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "input.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 24, 16))); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	p, err := studio.Open(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	s := &shell{ctx: t.Context(), exporting: true, doc: &document{photo: p}, exportFolder: dir, message: yui.NewValue(""), exportStatus: yui.NewValue(""), exportProgress: yui.NewValue(float64(0))}
	callbacks := make(chan func(), 100)
	s.exports.post = func(ctx context.Context, fn func()) {
		select {
		case callbacks <- func() {
			if ctx.Err() == nil {
				fn()
			}
		}:
		case <-ctx.Done():
		}
	}
	// Hold a first job at the queue head to test cancellation deterministically.
	ctx, cancel := context.WithCancel(s.ctx)
	first := &exportJob{path: "first.png"}
	s.exports.jobs = []*exportJob{first}
	s.exports.cancel = cancel
	s.history.entries = []studio.ProjectStep{{Name: "Exposure", Time: time.Now(), Edit: studio.Defaults()}}
	s.history.cursor = 1
	f := s.newExportForm()
	s.export = f
	o, err := f.options()
	if err != nil {
		t.Fatal(err)
	}
	path, err := o.Destination(source)
	if err != nil {
		t.Fatal(err)
	}
	f.path.Set(path)
	f.valid.Set(true)
	s.exportImage()
	if len(s.exports.jobs) != 2 || !strings.Contains(s.exportStatus.Get(), "1 queued") {
		t.Fatal(s.exportStatus.Get())
	}
	job := s.exports.jobs[1]
	s.history.entries[0].Edit.Filters[0].Amount = 12345
	if job.steps[0].Edit.Filters[0].Amount == 12345 {
		t.Fatal("shared edit snapshot")
	}
	f.valid.Set(true)
	s.exportImage()
	if len(s.exports.jobs) != 2 {
		t.Fatal("duplicate destination")
	}
	s.doc = nil
	s.export = nil
	s.exporting = false
	s.history = editHistory{}
	overlay := newProcessingOverlay("Loading")
	overlay.cancelExport = s.cancelExport
	overlay.Event(nil, &event.KeyEvent{Key: event.KeyEscape, KeyType: event.KeyPress})
	if ctx.Err() == nil || len(s.exports.jobs) != 2 {
		t.Fatal("wrong cancellation scope")
	}
	s.finishExport(first, ctx.Err())
	timeout := time.After(10 * time.Second)
	for s.writing() {
		select {
		case fn := <-callbacks:
			fn()
		case <-timeout:
			t.Fatal("worker timed out")
		}
	}
	s.exports.workers.Wait()
	if _, err := os.Stat(path); err != nil || s.exportStatus.Get() != "" {
		t.Fatalf("%v: %s", err, s.message.Get())
	}
}

func TestExportSpinnerDoesNotCaptureInput(t *testing.T) {
	clock := &overlayClock{now: time.Unix(2, 0)}
	active := true
	w := &statusSpinner{active: func() bool { return active }, started: clock.now.Add(-time.Second)}
	w.Layout(clock, geometry.Tight(geometry.Sz(16, 16)))
	frame := new(overlayFrame)
	w.Draw(clock, frame)
	active = false
	w.Draw(clock, frame)
	if w.Event(clock, nil) || len(frame.dots) != 12 || clock.frames != 1 {
		t.Fatal("unexpected spinner animation or input capture")
	}
}
