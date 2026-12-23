package gui

import (
	"fmt"
	"math"

	filters "github.com/archeopternix/go-photofilters"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/sharpening/logic"
)

type Panel struct{}

const (
	customPreset = iota
	autoPreset
)

var presets = []struct {
	name                            string
	amount, radius, threshold, halo float32
}{
	{"Custom", 0, 0, 0, 0},
	{"Auto", 40, .8, 1, 3},
	{"Subtle", 25, .6, 2, 2},
	{"Fine detail", 60, .5, 1, 3},
	{"Photo CD restoration", 45, 1.2, 3, 3},
	{"Strong", 80, 1.5, 2, 5},
}

type sliders struct {
	selected                        yui.Value[int]
	amount, radius, threshold, halo yui.Value[float32]
}

func newSliders(a *api.Adjustment) sliders {
	c := a.Sharpen.Config()
	selected := yui.NewValue(customPreset)
	if a.Enabled && c.Mode == filters.Auto {
		selected.Set(autoPreset)
	}
	return sliders{selected: selected, amount: yui.NewValue(float32(c.Amount * 100)), radius: yui.NewValue(float32(c.Radius)), threshold: yui.NewValue(float32(c.Threshold * 100)), halo: yui.NewValue(float32(c.HaloLimit * 100))}
}

func (s sliders) selectPreset(i int, a *api.Adjustment) {
	s.selected.Set(i)
	if i != customPreset {
		p := presets[i]
		s.amount.Set(p.amount)
		s.radius.Set(p.radius)
		s.threshold.Set(p.threshold)
		s.halo.Set(p.halo)
	}
	a.Enabled = s.amount.Get() > 0
	a.Sharpen = &api.Sharpen{
		Manual: i != autoPreset, Amount: float64(s.amount.Get()) / 100,
		Radius:    math.Round(float64(s.radius.Get())*100) / 100,
		Threshold: float64(s.threshold.Get()) / 100, HaloLimit: float64(s.halo.Get()) / 100,
		MinConfidence: filters.DefaultSharpenConfig().MinConfidence,
	}
}

func (Panel) Panel(e api.Editor) yui.Component {
	a := e.Step("sharpen")
	s := newSliders(a)
	defaults := filters.DefaultSharpenConfig()
	adjust := func(final bool) {
		s.selectPreset(customPreset, a)
		e.Change(final)
	}
	names := make([]string, len(presets))
	for i, p := range presets {
		names[i] = p.name
	}
	items := []yui.Component{
		yui.DropdownWith("Preset", "Sharpen preset", names, s.selected, func(i int, _ string) {
			if i < 0 || i >= len(presets) {
				return
			}
			s.selectPreset(i, a)
			e.Change(true)
		}),
		slider("Amount", "%.0f%%", s.amount, 0, 200, 1, float32(defaults.Amount*100), adjust),
		slider("Radius", "%.2f px", s.radius, .11, 10, .01, float32(defaults.Radius), adjust),
		slider("Threshold", "%.0f%%", s.threshold, 0, 100, 1, float32(defaults.Threshold*100), adjust),
		slider("Halo limit", "%.0f%%", s.halo, 0, 100, 1, float32(defaults.HaloLimit*100), adjust),
	}
	return controls.WithReset(e, logic.Filter{}.Parameters(), items)
}

func slider(label, format string, v yui.Value[float32], lo, hi, step, reset float32, change func(bool)) yui.Component {
	value := yui.TextFunc(func() string { return fmt.Sprintf(format, v.Get()) }, yui.Observe(v)).Monospace()
	set := func(x float32, final bool) {
		v.Set(max(lo, min(hi, lo+step*float32(math.Round(float64((x-lo)/step))))))
		change(final)
	}
	end := func(x float32) { set(x, true) }
	return yui.Box(yui.BoxStyle{Align: yui.Stretch, Gap: 4},
		yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Text(label).Helper()), value),
		yui.SliderWithOptions(label, lo, hi, step, v, yui.SliderOptions{
			Wheel: true, Reset: &reset, OnChange: func(x float32) { set(x, false) }, OnEnd: end, OnCancel: end,
		}))
}
