package gui

import (
	"context"
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/archeopternix/go-photofilters/preview"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/internal/studio"
)

const historyLimit = studio.HistoryLimit

type historyEntry = studio.ProjectStep
type frameState struct {
	output, aligned *image.RGBA
	size            image.Point
	geometry        *preview.Geometry
}
type checkpoint struct {
	index int
	frameState
}
type editHistory struct {
	baseline []historyEntry
	entries  []historyEntry
	cursor   int // number of active entries, -1 means original before a rolled baseline
	cache    []checkpoint
}

func (h *editHistory) active() []studio.Settings {
	if h.cursor < 0 {
		return nil
	}
	edits := make([]studio.Settings, 0, len(h.baseline)+h.cursor)
	for _, e := range h.baseline {
		edits = append(edits, e.Edit)
	}
	for _, e := range h.entries[:h.cursor] {
		edits = append(edits, e.Edit)
	}
	return edits
}

func describeEdit(edit studio.Settings) string {
	if !edit.Crop.Empty() {
		return fmt.Sprintf("%d × %d", edit.Crop.Dx(), edit.Crop.Dy())
	}
	var parts []string
	for _, a := range edit.Filters {
		label := strings.ReplaceAll(a.Type, "_", " ")
		if c := a.WhiteBalance; c != nil {
			label = fmt.Sprintf("RGB gains %.4f, blend %.1f%%", c.Gains, 100*c.Blend)
		}
		if c := a.FilmFade; c != nil {
			label = fmt.Sprintf("Black %.4f, white %.4f, blend %.1f%%", c.Black, c.White, 100*c.Blend)
		}
		if c := a.ColorCast; c != nil {
			label = fmt.Sprintf("RGB offsets %+.4f, blend %.1f%%", c.Offsets, 100*c.Blend)
		}
		if c := a.AutoLevels; c != nil {
			label = fmt.Sprintf("Black %.4f, white %.4f, blend %.1f%%", c.Black, c.White, 100*c.Blend)
		}
		if a.Balance != nil {
			label = fmt.Sprintf("%d K, tint %+d", a.Balance.Kelvin, a.Balance.Tint)
		}
		if a.Cast != nil {
			label = fmt.Sprintf("RGB %+d / %+d / %+d", a.Cast[0], a.Cast[1], a.Cast[2])
		}
		if a.Type == "sharpen" {
			mode := "Auto"
			if a.Sharpen != nil && a.Sharpen.Manual {
				mode = "Custom"
			}
			c := a.Sharpen.Config()
			label = fmt.Sprintf("%s %.0f%%, %.2f px", mode, c.Amount*100, c.Radius)
		}
		if a.Amount != 0 {
			label += fmt.Sprintf(" %+.2f", a.Amount)
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, ", ")
}
func (h *editHistory) append(name string, edit studio.Settings) bool {
	if h.cursor < 0 {
		*h = editHistory{}
	}
	h.entries = append(h.entries[:h.cursor], historyEntry{Name: name, Time: time.Now(), Edit: edit})
	h.cursor++
	overflow := h.cursor > historyLimit
	if overflow {
		h.baseline = append(h.baseline, h.entries[0])
		h.entries = h.entries[1:]
		h.cursor--
	}
	kept := h.cache[:0]
	for _, c := range h.cache {
		if overflow {
			c.index--
		}
		if c.index >= 0 && c.index < h.cursor {
			kept = append(kept, c)
		}
	}
	clear(h.cache[len(kept):])
	h.cache = kept
	return overflow && len(h.baseline) == 1
}

// Cache immutable RGBA frames only. Rebuild the linear buffer once
// at the destination, never for intermediate edits.
func (h *editHistory) remember(f frameState) {
	if h.cursor < 0 || h.cursor == 0 && len(h.baseline) == 0 {
		return
	}
	budget := 64 << 20
	next := []checkpoint{}
	for _, c := range append([]checkpoint{{h.cursor, f}}, h.cache...) {
		if len(next) > 0 && c.index == h.cursor {
			continue
		}
		bytes := len(c.output.Pix)
		if c.output != c.aligned {
			bytes += len(c.aligned.Pix)
		}
		if bytes <= budget {
			next = append(next, c)
			budget -= bytes
		}
	}
	h.cache = next
}

func (f frameState) apply(ctx context.Context, edit studio.Settings) (frameState, error) {
	return f.applyAt(ctx, edit, image.Point{})
}
func (f frameState) applyAt(ctx context.Context, edit studio.Settings, area image.Point) (frameState, error) {
	if g := edit.Transform(f.geometry); g != nil {
		out, err := g.Display(ctx, canvasSize(g.Size(), area))
		return frameState{out, out, g.Size(), g}, err
	}
	f.geometry = nil
	base := studio.Base{Image: f.output, Size: f.size}
	out, err := process(ctx, base, edit)
	if err != nil {
		return f, err
	}
	_, spatial := previewSettings(edit, false)
	if !spatial.Crop.Empty() || len(spatial.Filters) > 0 {
		if f.aligned == f.output && len(spatial.Filters) == len(edit.Filters) {
			f.aligned = out
		} else {
			base.Image = f.aligned
			f.aligned, err = process(ctx, base, spatial)
			if err != nil {
				return f, err
			}
		}
	}
	f.output = out
	f.size = editedSize(f.size, edit)
	return f, nil
}

// Spatial edits can change which canvas dimension limits the preview.
func (f frameState) applyCanvas(ctx context.Context, edit studio.Settings, area image.Point) (frameState, error) {
	next, err := f.applyAt(ctx, edit, area)
	if err != nil || next.size == f.size {
		return next, err
	}
	size := canvasSize(next.size, area)
	if next.output.Bounds().Size() == size {
		return next, nil
	}
	fit := func(src *image.RGBA) (*image.RGBA, error) {
		dst := image.NewRGBA(image.Rectangle{Max: size})
		return dst, preview.Fit(ctx, src, dst)
	}
	same := next.output == next.aligned
	next.output, err = fit(next.output)
	if same {
		next.aligned = next.output
	} else if err == nil {
		next.aligned, err = fit(next.aligned)
	}
	return next, err
}

func (h *editHistory) restore(ctx context.Context, d *document, target int) (frameState, error) {
	f := frameState{d.pristine, d.pristine, d.source.Image.Bounds().Size(), d.source.StartingGeometry()}
	if target < 0 {
		return f, nil
	}
	start := -1
	for _, c := range h.cache {
		if c.index <= target && c.index > start {
			f, start = c.frameState, c.index
		}
	}
	var err error
	if start < 0 {
		for _, edit := range h.baseline {
			if f, err = f.applyCanvas(ctx, edit.Edit, d.area); err != nil {
				return f, err
			}
		}
		start = 0
	}
	for _, e := range h.entries[start:target] {
		if f, err = f.applyCanvas(ctx, e.Edit, d.area); err != nil {
			return f, err
		}
	}
	return f, nil
}

func (f frameState) prepare(ctx context.Context) (func(*document), error) {
	linear, err := preview.Linearize(ctx, f.output)
	if err != nil {
		return nil, err
	}
	return func(d *document) {
		d.draft = resolution{}
		d.view = resolution{neutral: f.output, proxy: linear}
		d.aligned, d.size = f.aligned, f.size
		d.geometry = f.geometry
	}, nil
}

func (s *shell) commitFrame(ctx context.Context, f frameState, commit func() string) (func(), error) {
	install, err := f.prepare(ctx)
	if err != nil {
		return nil, err
	}
	return func() {
		d := s.doc
		install(d)
		msg := commit()
		s.history.remember(f)
		s.settings = studio.Defaults()
		s.previewed = false
		s.showSource.Set(false)
		s.dirty.Set(d.colourChanged || s.history.cursor > 0 || s.history.cursor == 0 && len(s.history.baseline) > 0)
		s.bypass, s.cropping = false, false
		s.filter.Set("")
		s.swapPreview(d.pristine, f.aligned, f.output)
		s.message.Set(msg)
	}, nil
}

func (s *shell) jump(target int) {
	if s.auto != nil {
		s.warning("Apply or cancel Auto before navigating history")
		return
	}
	h := &s.history
	if s.busy || s.loading || s.confirming || s.exporting || s.doc == nil || target == h.cursor || target > len(h.entries) || target < 0 && (target != -1 || len(h.baseline) == 0) {
		return
	}
	s.runBusy("Restoring history", func(ctx context.Context) (func(), error) {
		f, err := h.restore(ctx, s.doc, target)
		if err != nil {
			return nil, err
		}
		return s.commitFrame(ctx, f, func() string { h.cursor = target; return "" })
	})
}
func (s *shell) undo() {
	if s.auto != nil {
		s.cancelAuto()
		return
	}
	if s.history.cursor > 0 {
		s.jump(s.history.cursor - 1)
	}
}
func (s *shell) redo() { s.jump(s.history.cursor + 1) }

func (s *shell) historyRows() []yui.Component {
	h := &s.history
	if s.doc == nil {
		return []yui.Component{yui.Text("No edits yet").Muted()}
	}
	rows := []yui.Component{}
	row := func(index int, label, details string) {
		full := label + details
		if chars := []rune(details); len(chars) > 30 {
			details = string(chars[:29]) + "…"
		}
		label += details
		jump := func() { s.jump(index) }
		if index > h.cursor {
			future := yui.Text(label).Muted().Size(12).MiddleEllipsis().OnActivate(jump)
			rows = append(rows, yui.Box(yui.BoxStyle{Height: 26, PaddingX: 8, PaddingY: 4, Align: yui.Stretch}, yui.Tooltip(future, full, yui.TooltipOptions{})))
			return
		}
		b := yui.Button(label).Small().OnClick(jump)
		if index == h.cursor {
			b.Primary()
		} else {
			b.Secondary()
		}
		rows = append(rows, yui.Tooltip(b, full, yui.TooltipOptions{}))
	}
	for i := len(h.entries) - 1; i >= 0; i-- {
		e := h.entries[i]
		row(i+1, fmt.Sprintf("%d   %s   %s   ", len(h.baseline)+i+1, e.Time.Format("15:04:05"), e.Name), describeEdit(e.Edit))
	}
	if len(h.baseline) > 0 {
		row(0, "Earlier edits", "")
		row(-1, "Original", "")
	} else {
		row(0, "Original", "")
	}
	return rows
}

func (h *editHistory) snapshot() ([]studio.ProjectStep, int) {
	steps := make([]studio.ProjectStep, 0, len(h.baseline)+len(h.entries))
	steps = append(steps, h.baseline...)
	steps = append(steps, h.entries...)
	cursor := len(h.baseline) + h.cursor
	if h.cursor < 0 {
		cursor = 0
	}
	return steps, cursor
}
func historyFromProject(p *studio.Project) editHistory {
	cut := max(0, len(p.History)-historyLimit)
	cursor := p.Cursor - cut
	if cursor < 0 {
		cursor = -1
	}
	return editHistory{baseline: p.History[:cut:cut], entries: p.History[cut:], cursor: cursor}
}
