package controls

import (
	"fmt"
	"math"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/gogpu/ui/core/button"
	"github.com/gogpu/ui/widget"
)

func Fields(e api.Editor, params ...api.Parameter) []yui.Component {
	var items []yui.Component
	for _, p := range params {
		a := e.Step(p.Default.Type)
		if p.Min == p.Max {
			items = append(items, yui.CheckboxWith(p.Label, yui.NewValue(a.Enabled), yui.CheckboxOptions{OnChange: func(v bool) { a.Enabled = v; e.Change(true) }}))
			continue
		}
		if a.Type != "exposure" && p.Max == 1 && p.Min >= -1 && p.Default.Amount == 0 {
			v := yui.NewValue(float32(a.Amount * 100))
			items = append(items, GradientSlider(p.Label, "%+d", v, float32(p.Min*100), 100, 1, 0, 0x444444, 0xffffff, func(final bool) {
				a.Amount = float64(v.Get()) / 100
				a.Enabled = p.Default.Enabled || a.Amount != 0
				e.Change(final)
			}))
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
			yui.SliderWithOptions(p.Label, float32(p.Min), float32(p.Max), .01, v, yui.SliderOptions{Reset: &zero, Wheel: true, Track: track(p.Label, 0x252525, 0xffffff), TrackHeight: 3, OnChange: func(x float32) { set(x, false) }, OnEnd: func(x float32) { set(x, true) }, OnCancel: func(x float32) { set(x, true) }}))
	}
	return items
}

// Correction keeps the suggested strength visible while the correction is off.
func Correction(e api.Editor, p api.Parameter, initial float32) []yui.Component {
	a := e.Step(p.Default.Type)
	enabled := yui.NewValue(a.Enabled)
	strength := yui.NewValue(float32(a.Amount * 100))
	if a.Amount == 0 {
		strength.Set(initial)
	}
	toggle := yui.CheckboxWith(p.Label, enabled, yui.CheckboxOptions{OnChange: func(on bool) {
		if on && strength.Get() == 0 {
			strength.Set(initial)
		}
		a.Enabled, a.Amount = on, float64(strength.Get())/100
		e.Change(true)
	}})
	slider := GradientSlider("Strength", "%d%%", strength, 0, float32(p.Max*100), 1, initial, 0x444444, 0xffffff, func(final bool) {
		a.Amount = float64(strength.Get()) / 100
		a.Enabled = a.Amount > 0
		enabled.Set(a.Enabled)
		e.Change(final)
	})
	return []yui.Component{toggle, slider}
}

func Panel(e api.Editor, l api.Logic) yui.Component {
	params := l.Parameters()
	return WithReset(e, params, Fields(e, params...))
}

// The native default painter keeps Reset grey in every interaction state.
func Reset(click func()) yui.Component {
	return yui.NativeWithAppearance(func(yui.AppearanceContext) widget.Widget {
		return button.New(button.TextOpt("Reset"), button.SizeOpt(button.Small), button.PainterOpt(button.DefaultPainter{}), button.OnClick(click))
	})
}

func WithReset(e api.Editor, params []api.Parameter, items []yui.Component) yui.Component {
	items = append(items, Reset(func() {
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
		Wheel: true, Reset: &reset, TrackHeight: 3,
		Track:    track(label, left, right),
		OnChange: func(v float32) { update(v, false) }, OnEnd: func(v float32) { update(v, true) }, OnCancel: func(v float32) { update(v, true) },
	})
	return yui.Box(yui.BoxStyle{Align: yui.Stretch, Gap: 4}, yui.Box(yui.BoxStyle{Horizontal: true}, yui.Expanded(yui.Text(label).Helper()), display), slider)
}
func track(label string, left, right uint32) []yui.TrackStop {
	colors := []uint32{left, 0xe8e8e8, right}
	switch label {
	case "Saturation":
		colors = []uint32{0x4a4a4a, 0x666666, 0x888888, 0xaaaaaa, 0xe8e8e8, 0xe85a50, 0xffcb45, 0x46c86a, 0x458cff}
	case "Vibrance":
		colors = []uint32{0x68676e, 0xb6aaa0, 0xff7840}
	case "Temperature":
		colors = []uint32{0x4a86c8, 0xe8e8e8, 0xe0a044}
	}
	stops := make([]yui.TrackStop, len(colors))
	for i, c := range colors {
		stops[i] = yui.TrackStop{At: float32(i) / float32(len(colors)-1), Color: yui.RGB(c)}
	}
	return stops
}

func Percent(label string, value *int, lo, reset int, change func(bool)) yui.Component {
	v := yui.NewValue(float32(*value))
	return GradientSlider(label, "%+d", v, float32(lo), 100, 1, float32(reset), 0x494949, 0xffffff, func(final bool) { *value = int(v.Get()); change(final) })
}
