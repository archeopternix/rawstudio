package main

import (
	"context"
	"encoding/json"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/archeopternix/rawstudio/filter"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/internal/studio"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestFilterPanels(t *testing.T) {
	settings := studio.Defaults()
	if err := settings.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, a := range settings.Filters {
		op, ok := filter.Lookup(a.Type)
		if !ok {
			t.Fatal(a)
		}
		if op.Max > op.Min {
			a.Amount = op.Max
		}
		if _, err := op.Build(a, image.Rect(0, 0, 100, 100)); err != nil {
			t.Fatal(a, err)
		}
	}
	for _, p := range panels {
		e := api.Editor{Steps: settings.Filters, Crop: &settings.Crop, Size: image.Pt(200, 100), Detect: func() {}}
		if _, err := p.gui.Panel(e).Build(); err != nil {
			t.Fatal(p.name, err)
		}
	}
}
func TestGammaCompatibility(t *testing.T) {
	for _, gamma := range []float64{.2, .4, 1, 1.4, 5} {
		settings := studio.Settings{Filters: []studio.Adjustment{{Type: "gamma", Amount: gamma, Enabled: true}}}
		if err := settings.Validate(); err != nil {
			t.Fatal(gamma, err)
		}
		active, _ := previewSettings(settings, false)
		if (len(active.Filters) == 0) != (gamma == 1) {
			t.Fatal(gamma, active)
		}
	}
}

func TestPreviewModes(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 200, 100))
	s := shell{doc: &document{}, original: src, first: yui.NewValue[image.Image](src), second: yui.NewValue[image.Image](nil), view: yui.NewValue(media.ViewportState{}), split: yui.NewValue(float32(.5)), comparing: yui.NewValue(false), side: yui.NewValue(false)}
	for _, mode := range []string{"single", "split", "side"} {
		s.comparing.Set(mode == "split")
		s.side.Set(mode == "side")
		if _, err := s.viewer().Build(); err != nil {
			t.Fatal(mode, err)
		}
	}
}

func TestLegacySharpenPreview(t *testing.T) {
	var edit studio.Adjustment
	if err := json.Unmarshal([]byte(`{"type":"sharpen","enabled":true}`), &edit); err != nil {
		t.Fatal(err)
	}
	src := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	settings, aligned := previewSettings(studio.Settings{Filters: []studio.Adjustment{edit}}, false)
	if len(settings.Filters) != 1 || len(aligned.Filters) != 0 {
		t.Fatal(settings, aligned)
	}
	out, warning, err := processPreview(t.Context(), studio.Base{Image: src, Size: src.Bounds().Size()}, settings)
	if err != nil || warning == "" || out.RGBAAt(5, 5) != src.RGBAAt(5, 5) {
		t.Fatal(err, warning)
	}
}
func TestRotationCompatibility(t *testing.T) {
	base := studio.Base{Image: image.NewRGBA(image.Rect(0, 0, 160, 100)), Size: image.Pt(320, 200)}
	for _, test := range []struct {
		step string
		want image.Point
	}{
		{`{"type":"rotate","enabled":true,"amount":90}`, image.Pt(80, 140)},
		{`{"type":"rotate","enabled":true,"amount":2.37,"autoscale":false}`, image.Pt(140, 80)},
		{`{"type":"rotate","enabled":true,"amount":90,"autoscale":true}`, image.Pt(80, 46)},
	} {
		var a studio.Adjustment
		if err := json.Unmarshal([]byte(test.step), &a); err != nil {
			t.Fatal(err)
		}
		out, err := process(context.Background(), base, studio.Settings{Crop: image.Rect(20, 20, 300, 180), Filters: []studio.Adjustment{a}})
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds().Size() != test.want {
			t.Fatal(test, out.Bounds())
		}
	}
}

func TestComparisonSnapshot(t *testing.T) {
	s := studio.Defaults()
	s.Crop = image.Rect(10, 20, 90, 80)
	e := api.Editor{Steps: s.Filters}
	e.Step("rotate").Enabled = true
	e.Step("rotate").Amount = 12.34
	e.Step("exposure").Amount = 1
	enhanced, aligned := previewSettings(s, false)
	if len(enhanced.Filters) != 2 || len(aligned.Filters) != 1 || aligned.Filters[0].Type != "rotate" || aligned.Crop != s.Crop {
		t.Fatal(enhanced, aligned)
	}
	e.Step("rotate").Amount = 0
	if aligned.Filters[0].Amount != 12.34 {
		t.Fatal("worker snapshot mutated")
	}
	enhanced, aligned = previewSettings(s, true)
	if len(enhanced.Filters) != 1 || !enhanced.Crop.Empty() || !aligned.Crop.Empty() || len(aligned.Filters) > 0 {
		t.Fatal("crop editing must expose the full source")
	}
}

func TestAppliedSequence(t *testing.T) {
	ctx := context.Background()
	src := image.NewRGBA(image.Rect(0, 0, 240, 160))
	base := studio.Base{Image: src, Size: src.Bounds().Size()}
	turn := studio.Settings{Filters: []studio.Adjustment{{Type: "rotate", Enabled: true, Amount: 90}}}
	crop := studio.Settings{Crop: image.Rect(10, 20, 150, 210)}
	edits := []studio.Settings{turn, crop, turn}
	size := base.Size
	for _, edit := range edits {
		size = editedSize(size, edit)
	}
	out, err := studio.Replay(ctx, base, edits)
	if err != nil {
		t.Fatal(err)
	}
	if size != image.Pt(190, 140) || out.Bounds().Size() != size || src.Bounds().Size() != base.Size {
		t.Fatal(size, out.Bounds(), src.Bounds())
	}
}

func BenchmarkRotation(b *testing.B) {
	for _, tc := range []struct {
		name string
		size image.Point
	}{{"view", image.Pt(2560, 1707)}, {"draft", image.Pt(1024, 683)}} {
		b.Run(tc.name, func(b *testing.B) {
			base := studio.Base{Image: image.NewRGBA(image.Rectangle{Max: tc.size}), Size: image.Pt(6000, 4000)}
			edit := studio.Settings{Filters: []studio.Adjustment{{Type: "rotate", Enabled: true, Amount: 7.25}}}
			for b.Loop() {
				if _, err := process(context.Background(), base, edit); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestFullResolutionExport(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "source.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(file, image.NewRGBA(image.Rect(0, 0, 3000, 200))); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	photo, err := studio.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	history := []studio.Settings{{Filters: []studio.Adjustment{{Type: "rotate", Enabled: true, Amount: 90}}}, {Crop: image.Rect(5, 20, 190, 2980)}}
	out, err := photo.ExportEdits(ctx, nil, history)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil || cfg.Width != 185 || cfg.Height != 2960 {
		t.Fatal(cfg, err)
	}
}

func TestFineRotationAfterQuarterTurn(t *testing.T) {
	size := image.Pt(240, 160)
	base := studio.Base{Image: image.NewRGBA(image.Rectangle{Max: size}), Size: size}
	for _, angle := range []float64{-92, 89, 90} {
		edit := studio.Settings{Filters: []studio.Adjustment{{Type: "rotate", Enabled: true, Amount: angle, SwapAxes: true}}}
		out, err := studio.Replay(context.Background(), base, []studio.Settings{edit})
		if err != nil {
			t.Fatal(err)
		}
		got := out.Bounds().Size()
		if got != editedSize(size, edit) || got.Y <= got.X {
			t.Fatal(angle, got)
		}
	}
}

func TestPanLimits(t *testing.T) {
	box := image.Pt(500, 400)
	for _, tc := range []struct{ src, want image.Point }{
		{image.Pt(300, 200), image.Point{}},
		{image.Pt(500, 400), image.Point{}},
		{image.Pt(601, 200), image.Pt(50, 0)},
		{image.Pt(300, 501), image.Pt(0, -51)},
		{image.Pt(700, 600), image.Pt(100, -100)},
	} {
		v := media.ViewportState{Zoom: 1, Pan: image.Pt(999, -999)}
		if got := limitPan(v, tc.src, box); got.Pan != tc.want {
			t.Fatal(tc, got)
		}
		v.Zoom = 0
		if got := limitPan(v, tc.src, box); got.Pan != (image.Point{}) {
			t.Fatal("fit", got)
		}
	}
}

func TestZoomAfterCropAndRotation(t *testing.T) {
	pixels := func(w, h int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, w, h)) }
	d := &document{source: studio.Base{Image: pixels(800, 600)}, pristine: pixels(400, 300), size: image.Pt(300, 500)}
	d.view.neutral = pixels(150, 250)
	d.draft.neutral = pixels(75, 125)
	s := shell{doc: d, view: yui.NewValue(media.ViewportState{})}
	s.swapPreview(d.pristine, d.view.neutral, d.view.neutral)
	s.zoom(1)
	if s.view.Get().Zoom != 2 {
		t.Fatal(s.view.Get())
	}
	s.swapPreview(d.draft.neutral, d.draft.neutral, d.draft.neutral)
	if s.view.Get().Zoom != 4 {
		t.Fatal(s.view.Get())
	}
	s.swapPreview(d.pristine, d.view.neutral, d.view.neutral)
	if s.view.Get().Zoom != 2 {
		t.Fatal(s.view.Get())
	}
}
