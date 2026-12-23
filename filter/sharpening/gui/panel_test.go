package gui

import (
	filters "github.com/archeopternix/go-photofilters"
	"github.com/archeopternix/rawstudio/filter/api"
	"testing"
)

func TestPresetChanges(t *testing.T) {
	a := api.Adjustment{Type: "sharpen"}
	s := newSliders(&a)
	if a.Enabled || s.selected.Get() != customPreset {
		t.Fatal("opening activated sharpening")
	}
	s.selectPreset(autoPreset, &a)
	if !a.Enabled || a.Sharpen.Config() != filters.DefaultSharpenConfig() {
		t.Fatal(a.Sharpen)
	}
	original := a.Sharpen
	s.radius.Set(1.75)
	s.selectPreset(customPreset, &a)
	if s.selected.Get() != customPreset || !a.Sharpen.Manual || a.Sharpen.Radius != 1.75 || a.Sharpen.Amount != original.Amount || original.Radius != .8 {
		t.Fatal(a.Sharpen)
	}
	for i := autoPreset + 1; i < len(presets); i++ {
		s.selectPreset(i, &a)
		if !a.Enabled || !a.Sharpen.Manual {
			t.Fatal(presets[i].name)
		}
	}
	s.amount.Set(0)
	s.selectPreset(customPreset, &a)
	if a.Enabled {
		t.Fatal("zero amount still active")
	}
}
