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
