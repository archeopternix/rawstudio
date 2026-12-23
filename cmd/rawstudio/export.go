package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
	"github.com/archeopternix/rawstudio/internal/ui/theme"
)

type exportForm struct {
	folder, suffix, edge, summary, path, notice yui.Value[string]
	codec                                       yui.Value[int]
	quality                                     yui.Value[float32]
	resize, metadata, valid                     yui.Value[bool]
	progress                                    yui.Value[float64]
	body                                        *yui.Region
	cancel                                      context.CancelFunc
	timer                                       *time.Timer
	revision                                    uint64
	saved                                       string
	lastResult                                  string
	backEnabled                                 yui.Value[bool]
}

func (s *shell) writing() bool { return s.export != nil && s.export.cancel != nil }
func (s *shell) cancelExport() {
	if s.writing() {
		s.export.cancel()
		s.export.notice.Set("Cancelling…")
	}
}

func (s *shell) newExportForm() *exportForm {
	folder := s.exportFolder
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		folder = filepath.Dir(s.doc.photo.Path)
	}
	defaults := studio.ExportOptions{JPEG: true, Quality: 90, Suffix: "_edited"}
	if s.doc.exportOptions != nil {
		defaults = *s.doc.exportOptions
	}
	codec, edge := 0, 2048
	if !defaults.JPEG {
		codec = 1
	}
	if defaults.MaxEdge > 0 {
		edge = defaults.MaxEdge
	}
	f := &exportForm{
		backEnabled: yui.NewValue(true), folder: yui.NewValue(folder), suffix: yui.NewValue(defaults.Suffix), edge: yui.NewValue(strconv.Itoa(edge)),
		codec: yui.NewValue(codec), quality: yui.NewValue(float32(max(1, defaults.Quality))), resize: yui.NewValue(defaults.MaxEdge > 0), metadata: yui.NewValue(true),
		valid: yui.NewValue(false), progress: yui.NewValue(float64(0)), summary: yui.NewValue(""), path: yui.NewValue(""), notice: yui.NewValue(""),
	}
	for _, v := range []yui.Value[string]{f.folder, f.suffix, f.edge} {
		v.SubscribeForever(func(string) { s.validateExport(f) })
	}
	f.quality.SubscribeForever(func(float32) { s.validateExport(f) })
	f.metadata.SubscribeForever(func(bool) { s.validateExport(f) })
	return f
}

func (f *exportForm) options() (studio.ExportOptions, error) {
	o := studio.ExportOptions{Directory: strings.TrimSpace(f.folder.Get()), Suffix: f.suffix.Get(), JPEG: f.codec.Get() == 0, Quality: int(f.quality.Get()), Private: !f.metadata.Get()}
	if strings.IndexFunc(o.Suffix, func(r rune) bool { return r < 32 }) >= 0 {
		return o, errors.New("Invalid filename suffix")
	}
	if o.Directory == "" {
		return o, errors.New("Choose a destination folder")
	}
	if f.resize.Get() {
		n, err := strconv.Atoi(strings.TrimSpace(f.edge.Get()))
		if err != nil || n < 1 {
			return o, errors.New("Enter a positive long edge in pixels")
		}
		o.MaxEdge = n
	}
	return o, nil
}

// Probe with a unique, short-lived file. Never create directories while typing.
func checkDestination(source string, o studio.ExportOptions) error {
	if err := o.Preflight([]string{source})[0]; err != nil {
		return err
	}
	dir := o.Directory
	file, err := os.CreateTemp(dir, ".goraw-check-*")
	if err != nil {
		return fmt.Errorf("Cannot write to folder: %w", err)
	}
	return errors.Join(file.Close(), os.Remove(file.Name()))
}

func (s *shell) validateExport(f *exportForm) {
	if s.doc == nil || s.doc.embedded || f.cancel != nil {
		return
	}
	f.revision++
	rev := f.revision
	if f.timer != nil {
		f.timer.Stop()
	}
	f.valid.Set(false)
	f.saved = ""
	f.lastResult = ""
	source := s.doc.photo.Path
	o, err := f.options()
	f.path.Set("")
	f.summary.Set("")
	if err != nil {
		f.notice.Set(err.Error())
		return
	}
	path, err := o.Destination(source)
	if err != nil {
		f.notice.Set(err.Error())
		return
	}
	size := s.doc.size
	if long := max(size.X, size.Y); o.MaxEdge > 0 && long > o.MaxEdge {
		size.X = max(1, size.X*o.MaxEdge/long)
		size.Y = max(1, size.Y*o.MaxEdge/long)
	}
	codec := "16-bit PNG"
	if o.JPEG {
		codec = fmt.Sprintf("JPEG · Quality %d", o.Quality)
	}
	f.summary.Set(fmt.Sprintf("%d × %d   ·   %s   ·   sRGB", size.X, size.Y, codec))
	f.path.Set(path)
	f.notice.Set("Checking destination…")
	f.timer = time.AfterFunc(180*time.Millisecond, func() {
		err := checkDestination(source, o)
		s.app.Post(s.ctx, func() {
			if s.export != f || rev != f.revision || f.cancel != nil {
				return
			}
			if err != nil {
				f.notice.Set(err.Error())
				return
			}
			if f.lastResult != "" {
				f.notice.Set(f.lastResult)
			} else {
				f.notice.Set("Ready to export")
			}
			f.valid.Set(true)
		})
	})
}

func (s *shell) exportPage() yui.Component {
	s.canvas = yui.NewRegion(s.exportPreview())
	back := yui.Button("Back").OnClick(s.route)
	var body yui.Component = yui.Text("Open an image to export.").Muted()
	if s.doc != nil {
		if s.doc.embedded {
			body = yui.Text("Embedded preview only. RAW development is required.").Muted()
		} else {
			if s.export == nil {
				s.export = s.newExportForm()
			}
			f := s.export
			back.EnabledWhen(f.backEnabled)
			s.validateExport(f)
			f.body = yui.NewRegion(s.exportControls(f))
			body = f.body
		}
	}
	options := yui.Box(yui.BoxStyle{Width: theme.Rail + theme.Panel, PaddingX: 16, PaddingY: 16, Align: yui.Stretch}, yui.Expanded(yui.Scroll().Children(body)))
	return yui.Box(yui.BoxStyle{Align: yui.Stretch}, bar(back, yui.Text("Export").Bold()),
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(s.canvas), options)), s.status())
}

func (s *shell) exportControls(f *exportForm) yui.Component {
	text := func(v yui.Value[string]) yui.Component {
		return yui.TextFunc(v.Get, yui.Observe(v)).Size(12).MiddleEllipsis()
	}
	items := []yui.Component{yui.Text("Export settings").Bold(), yui.Separator()}
	refresh := func() { s.validateExport(f); s.app.ShowError("Export", f.body.Replace(s.exportControls(f))) }
	if f.cancel == nil && f.saved == "" {
		items = append(items, yui.DropdownWith("Format", "Output format", []string{"JPEG", "16-bit PNG"}, f.codec, func(int, string) { refresh() }))
		if f.codec.Get() == 0 {
			items = append(items, yui.TextFunc(func() string { return fmt.Sprintf("JPEG quality   %d", int(f.quality.Get())) }, yui.Observe(f.quality)), yui.Slider("JPEG quality", 1, 100, 1, f.quality, func(float32) {}))
		}
		items = append(items, yui.CheckboxWith("Limit long edge", f.resize, yui.CheckboxOptions{OnChange: func(bool) { refresh() }}))
		if f.resize.Get() {
			items = append(items, yui.TextField("Long edge (px)").Bind(f.edge))
		}
		picker := yui.DirectoryPicker(s.app, "Choose folder", f.folder)
		items = append(items, yui.TextField("Destination folder").Bind(f.folder), picker.Button(),
			yui.TextField("Filename suffix").Bind(f.suffix), yui.Checkbox("Save editable project metadata", f.metadata))
	}
	items = append(items, yui.Separator(), text(f.summary), text(f.path), text(f.notice))
	switch {
	case f.cancel != nil:
		items = append(items, yui.ProgressBar(f.progress), yui.Button("Cancel").OnClick(s.cancelExport))
	case f.saved != "":
		items = append(items, yui.Button("Open folder").Primary().OnClick(func() { s.app.ShowError("Open folder", openFolder(filepath.Dir(f.saved))) }),
			yui.Button("Export again").OnClick(refresh))
	default:
		items = append(items, yui.Button("Export image").Primary().EnabledWhen(f.valid).OnClick(s.exportImage))
	}
	return yui.Box(yui.BoxStyle{Gap: 12, Align: yui.Stretch}, items...)
}

func openFolder(path string) error {
	command := "xdg-open"
	switch runtime.GOOS {
	case "windows":
		command = "explorer.exe"
	case "darwin":
		command = "open"
	}
	cmd := exec.Command(command, path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func (s *shell) exportImage() {
	f := s.export
	if f == nil || s.writing() || !f.valid.Get() || !s.exporting {
		return
	}
	o, err := f.options()
	if err != nil {
		s.validateExport(f)
		return
	}
	photo := s.doc.photo
	steps, cursor := s.history.snapshot()
	s.exportFolder = o.Directory
	ctx, cancel := context.WithCancel(s.ctx)
	f.backEnabled.Set(false)
	f.cancel = cancel
	f.valid.Set(false)
	f.progress.Set(0)
	f.notice.Set("Starting export…")
	if err := f.body.Replace(s.exportControls(f)); err != nil {
		cancel()
		f.cancel = nil
		f.backEnabled.Set(true)
		s.validateExport(f)
		s.app.ShowError("Export", err)
		return
	}
	// The worker discards cancelled jobs. Cancel the encoder's context only
	// so its completion callback still restores the form and reports errors.
	s.submit(func(_ context.Context) func() {
		path, err := photo.ExportProject(ctx, s.calibration, steps, cursor, o, func(label string, value float64) {
			s.app.Post(ctx, func() {
				if ctx.Err() == nil {
					f.progress.Set(value)
					f.notice.Set(fmt.Sprintf("%s   %.0f%%", label, 100*value))
				}
			})
		})
		return func() {
			cancel()
			f.cancel = nil
			f.backEnabled.Set(true)
			if err == nil {
				f.saved = path
				f.progress.Set(1)
				f.notice.Set("Export complete")
				s.message.Set("Saved " + path)
			} else {
				s.validateExport(f)
				if errors.Is(err, context.Canceled) {
					f.lastResult = "Export cancelled"
					s.message.Set(f.lastResult)
				} else {
					f.lastResult = err.Error()
					s.message.Set(f.lastResult)
				}
			}
			s.app.ShowError("Export", f.body.Replace(s.exportControls(f)))
		}
	})
}

func (s *shell) rememberFolder(f *exportForm) {
	folder := strings.TrimSpace(f.folder.Get())
	if info, err := os.Stat(folder); err == nil && info.IsDir() {
		s.exportFolder = folder
	}
}
