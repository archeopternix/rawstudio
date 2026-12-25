package gui

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/preview"
	"github.com/archeopternix/rawstudio/internal/studio"
	"github.com/archeopternix/rawstudio/internal/ui/theme"
)

// Keep the last valid pixel count even while resizing is off.
type exportPreferences struct {
	jpeg, resize, metadata bool
	suffix                 string
	edge                   int
}

type exportForm struct {
	illumination, colorCorrection               yui.Value[float32]
	preserveBrightness                          yui.Value[bool]
	job                                         *exportJob
	folder, suffix, edge, summary, path, notice yui.Value[string]
	codec                                       yui.Value[int]
	quality                                     yui.Value[float32]
	resize, metadata, valid                     yui.Value[bool]
	body                                        *yui.Region
	timer                                       *time.Timer
	revision                                    uint64
	saved                                       string
}

func (s *shell) newExportForm() *exportForm {
	folder := s.exportFolder
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		folder = filepath.Dir(s.doc.photo.Path)
	}
	defaults := studio.DefaultExportOptions()
	defaults.Private, defaults.Suffix = true, "_edited"
	edge := 2048
	if p := s.exportPrefs; p != nil {
		defaults.JPEG, defaults.Suffix, defaults.Private = p.jpeg, p.suffix, !p.metadata
		edge = p.edge
		if p.resize {
			defaults.MaxEdge = edge
		}
	}
	if s.doc.exportOptions != nil {
		defaults = *s.doc.exportOptions
		if defaults.Quality == 0 {
			defaults.Quality = studio.DefaultExportOptions().Quality
		}
	}
	codec := 0
	if !defaults.JPEG {
		codec = 1
	}
	if defaults.MaxEdge > 0 {
		edge = defaults.MaxEdge
	}
	correction := preview.DefaultCorrection()
	f := &exportForm{
		illumination: yui.NewValue(100 * correction.Illumination), colorCorrection: yui.NewValue(100 * correction.Color), preserveBrightness: yui.NewValue(correction.PreserveBrightness),
		folder: yui.NewValue(folder), suffix: yui.NewValue(defaults.Suffix), edge: yui.NewValue(strconv.Itoa(edge)),
		codec: yui.NewValue(codec), quality: yui.NewValue(float32(max(1, defaults.Quality))), resize: yui.NewValue(defaults.MaxEdge > 0), metadata: yui.NewValue(!defaults.Private),
		valid: yui.NewValue(false), summary: yui.NewValue(""), path: yui.NewValue(""), notice: yui.NewValue(""),
	}
	prefs := exportPreferences{jpeg: defaults.JPEG, suffix: defaults.Suffix, resize: defaults.MaxEdge > 0, edge: edge, metadata: !defaults.Private}
	f.codec.SubscribeForever(func(v int) { prefs.jpeg = v == 0; s.exportPrefs = &prefs })
	f.resize.SubscribeForever(func(v bool) { prefs.resize = v; s.exportPrefs = &prefs })
	f.suffix.SubscribeForever(func(v string) {
		if (studio.ExportOptions{Suffix: v}).Validate() == nil && !hasControlCharacter(v) {
			prefs.suffix = v
			s.exportPrefs = &prefs
		}
		s.validateExport(f)
	})
	f.edge.SubscribeForever(func(v string) {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 && (studio.ExportOptions{MaxEdge: n}).Validate() == nil {
			prefs.edge = n
			s.exportPrefs = &prefs
		}
		s.validateExport(f)
	})
	f.folder.SubscribeForever(func(string) { s.validateExport(f) })
	f.quality.SubscribeForever(func(float32) { s.validateExport(f) })
	f.metadata.SubscribeForever(func(v bool) { prefs.metadata = v; s.exportPrefs = &prefs; s.validateExport(f) })
	return f
}

func hasControlCharacter(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < 32 }) >= 0
}

func (f *exportForm) options() (studio.ExportOptions, error) {
	o := studio.ExportOptions{Directory: strings.TrimSpace(f.folder.Get()), Suffix: f.suffix.Get(), JPEG: f.codec.Get() == 0, Quality: int(f.quality.Get()), Private: !f.metadata.Get()}
	if hasControlCharacter(o.Suffix) {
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
	if s.doc == nil {
		return
	}
	f.job = nil
	f.revision++
	rev := f.revision
	if f.timer != nil {
		f.timer.Stop()
	}
	f.valid.Set(false)
	f.saved = ""

	source := s.doc.photo.Path
	o, err := f.options()
	f.path.Set("")
	f.summary.Set("")
	if err != nil {
		log.Printf("[WARN] Export %s: %v", source, err)
		f.notice.Set(err.Error())
		return
	}
	path, err := o.Destination(source)
	if err != nil {
		log.Printf("[WARN] Export %s: %v", source, err)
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
		s.post(s.ctx, func() {
			if s.export != f || rev != f.revision {
				return
			}
			if err != nil {
				log.Printf("[WARN] Export %s: %v", source, err)
				f.notice.Set(err.Error())
				return
			}
			f.notice.Set("Ready to export")
			f.valid.Set(true)
		})
	})
}

func (s *shell) exportPage() yui.Component {
	s.canvas = yui.NewRegion(s.exportPreview())
	back := yui.Button("Back").OnClick(s.route)
	var body yui.Component = yui.Text("Open an image to export.").Muted()
	if s.doc != nil {

		if s.export == nil {
			s.export = s.newExportForm()
		}
		f := s.export

		s.validateExport(f)
		f.body = yui.NewRegion(s.exportControls(f))
		body = f.body
	}
	options := yui.Box(yui.BoxStyle{Width: theme.Rail + theme.Panel, PaddingX: 16, PaddingY: 16, Align: yui.Stretch}, yui.Expanded(yui.Scroll().Children(body)))
	return yui.Box(yui.BoxStyle{Align: yui.Stretch}, bar(back, yui.Button("New").OnClick(s.newCanvas), yui.Text("Export").Bold()),
		yui.Expanded(yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(s.canvas), options)), s.status())
}

func (s *shell) exportControls(f *exportForm) yui.Component {
	text := func(v yui.Value[string]) yui.Component {
		return yui.TextFunc(v.Get, yui.Observe(v)).Size(12).MiddleEllipsis()
	}
	items := []yui.Component{yui.Text("Export settings").Bold(), yui.Separator()}
	refresh := func() { s.validateExport(f); s.showError("Export", f.body.Replace(s.exportControls(f))) }
	if f.saved == "" {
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
	if f.saved != "" {
		items = append(items, yui.Button("Open folder").Primary().OnClick(func() { s.showError("Open folder", openFolder(filepath.Dir(f.saved))) }),
			yui.Button("Export again").OnClick(refresh))
	} else {
		items = append(items, yui.Button("Export image").Primary().EnabledWhen(f.valid).OnClick(s.exportImage))
	}
	s.queueControls = yui.NewRegion(s.exportActions())
	items = append(items, s.queueControls)
	items = append(items, yui.Separator(), yui.Text("White reference").Bold(),
		yui.Text("Reuse applied rotation and crop for this session.").Size(12).Helper())
	for _, control := range []struct {
		name  string
		value yui.Value[float32]
	}{{"Illumination correction", f.illumination}, {"Color correction", f.colorCorrection}} {
		items = append(items, yui.TextFunc(func() string { return fmt.Sprintf("%s   %.0f%%", control.name, control.value.Get()) }, yui.Observe(control.value)), yui.Slider(control.name, 0, 100, 1, control.value, func(float32) {}))
	}
	items = append(items, yui.Checkbox("Preserve image brightness", f.preserveBrightness),
		yui.Button("Use for Calibration").OnClick(s.useProjection))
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
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("[ERROR] Open folder %s: %v", path, err)
		}
	}()
	return nil
}

func (s *shell) rememberFolder(f *exportForm) {
	folder := strings.TrimSpace(f.folder.Get())
	if info, err := os.Stat(folder); err == nil && info.IsDir() {
		s.exportFolder = folder
	}
}
