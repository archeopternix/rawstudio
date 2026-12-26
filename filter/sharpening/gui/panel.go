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

func (Panel) Panel(e api.Editor) yui.Component {
	a := e.Step("sharpen")
	defaults := filters.DefaultSharpenConfig()
	c := a.Sharpen.Config()
	auto := yui.NewValue(a.Enabled && c.Mode == filters.Auto)
	amount := yui.NewValue(float32(c.Amount * 100))
	radius := yui.NewValue(float32(c.Radius))
	threshold := yui.NewValue(float32(c.Threshold * 100))
	halo := yui.NewValue(float32(c.HaloLimit * 100))
	auto.SubscribeForever(func(on bool) {
		if !on && a.Sharpen != nil && a.Sharpen.Manual {
			return
		}
		a.Enabled = on
		a.Sharpen = nil
		if on {
			amount.Set(float32(defaults.Amount * 100))
			radius.Set(float32(defaults.Radius))
			threshold.Set(float32(defaults.Threshold * 100))
			halo.Set(float32(defaults.HaloLimit * 100))
		}
		e.Change(true)
	})
	adjust := func(final bool) {
		a.Enabled = amount.Get() > 0
		a.Sharpen = &api.Sharpen{Manual: true, Amount: float64(amount.Get()) / 100,
			Radius:    math.Round(float64(radius.Get())*100) / 100,
			Threshold: float64(threshold.Get()) / 100, HaloLimit: float64(halo.Get()) / 100,
			MinConfidence: defaults.MinConfidence}
		auto.Set(false)
		e.Change(final)
	}
	items := []yui.Component{
		yui.Checkbox("Auto", auto),
		slider("Amount", "%.0f%%", amount, 0, 200, 1, float32(defaults.Amount*100), adjust),
		slider("Radius", "%.2f px", radius, .11, 10, .01, float32(defaults.Radius), adjust),
		slider("Threshold", "%.0f%%", threshold, 0, 100, 1, float32(defaults.Threshold*100), adjust),
		slider("Halo limit", "%.0f%%", halo, 0, 100, 1, float32(defaults.HaloLimit*100), adjust),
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
