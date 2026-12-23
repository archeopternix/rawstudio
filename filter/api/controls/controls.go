package controls

import (
	"fmt"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"math"
)

func Fields(e api.Editor, params ...api.Parameter) []yui.Component {
	var items []yui.Component
	for _, p := range params {
		a := e.Step(p.Default.Type)
		if p.Min == p.Max {
			items = append(items, yui.CheckboxWith(p.Label, yui.NewValue(a.Enabled), yui.CheckboxOptions{OnChange: func(v bool) { a.Enabled = v; e.Change(true) }}))
			continue
		}
		zero := float32(p.Default.Amount)
		v := yui.NewValue(float32(a.Amount))
		set := func(x float32, final bool) {
			a.Amount = max(p.Min, min(p.Max, math.Round(float64(x)*100)/100))
			a.Enabled = p.Default.Enabled || a.Amount != p.Default.Amount
			e.Change(final)
		}
		items = append(items, yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Text(p.Label).Helper()), yui.TextFunc(func() string { return fmt.Sprintf("%.2f", v.Get()) }, yui.Observe(v)).Monospace()),
			yui.SliderWithOptions(p.Label, float32(p.Min), float32(p.Max), .01, v, yui.SliderOptions{Reset: &zero, Wheel: true, OnChange: func(x float32) { set(x, false) }, OnEnd: func(x float32) { set(x, true) }, OnCancel: func(x float32) { set(x, true) }}))
	}
	return items
}
func Panel(e api.Editor, l api.Logic) yui.Component {
	params := l.Parameters()
	return WithReset(e, params, Fields(e, params...))
}

func WithReset(e api.Editor, params []api.Parameter, items []yui.Component) yui.Component {
	items = append(items, yui.Button("Reset").Secondary().Small().OnClick(func() {
		for _, p := range params {
			*e.Step(p.Default.Type) = p.Default
		}
		e.Refresh()
		e.Change(true)
	}))
	return yui.Box(yui.BoxStyle{Align: yui.Stretch, Gap: 12}, items...)
}

// GradientSlider uses integer values for both the readout and the edit.
// All manual moves, wheel events and resets share one update path.
func GradientSlider(label, format string, value yui.Value[float32], lo, hi, step, reset float32, left, right uint32, change func(bool)) yui.Component {
	display := yui.TextFunc(func() string { return fmt.Sprintf(format, int(value.Get())) }, yui.Observe(value)).Monospace()
	update := func(v float32, final bool) {
		n := lo + step*float32(math.Round(float64((v-lo)/step)))
		value.Set(max(lo, min(hi, n)))
		change(final)
	}
	slider := yui.SliderWithOptions(label, lo, hi, step, value, yui.SliderOptions{
		Wheel: true, Reset: &reset, TrackHeight: 4,
		Track:    []yui.TrackStop{{At: 0, Color: yui.RGB(left)}, {At: .5, Color: yui.RGB(0xaaaaaa)}, {At: 1, Color: yui.RGB(right)}},
		OnChange: func(v float32) { update(v, false) }, OnEnd: func(v float32) { update(v, true) }, OnCancel: func(v float32) { update(v, true) },
	})
	return yui.Box(yui.BoxStyle{Align: yui.Stretch, Gap: 4}, yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Text(label).Helper()), display), slider)
}
