package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

type Panel struct{}

var presets = []struct {
	name   string
	kelvin int
}{
	{"Custom", 0}, {"Daylight", 5500}, {"Cloudy", 6500}, {"Shade", 7500},
	{"Tungsten", 3200}, {"Fluorescent", 4000}, {"Flash", 6000},
}

func (Panel) Panel(e api.Editor) yui.Component {
	a := e.Step("white_balance")
	initial := api.Balance{Kelvin: api.NeutralKelvin}
	if a.Balance != nil {
		initial = *a.Balance
	}
	temperature, tint := yui.NewValue(float32(initial.Kelvin)), yui.NewValue(float32(initial.Tint))
	selected := yui.NewValue(0)
	update := func(final bool) {
		b := api.Balance{Kelvin: int(temperature.Get()), Tint: int(tint.Get())}
		a.Enabled = b.Kelvin != api.NeutralKelvin || b.Tint != 0
		a.Balance = &b
		e.Change(final)
	}
	manual := func(final bool) { selected.Set(0); update(final) }
	names := make([]string, len(presets))
	for i, p := range presets {
		names[i] = p.name
	}
	items := []yui.Component{
		yui.Button("Pick neutral point").Secondary().OnClick(e.PickBalance),
		yui.Button("Auto White Balance").OnClick(func() { e.Analyze("white_balance") }),
		yui.DropdownWith("Preset", "White balance preset", names, selected, func(i int, _ string) {
			if i <= 0 || i >= len(presets) {
				return
			}
			temperature.Set(float32(presets[i].kelvin))
			tint.Set(0)
			update(true)
		}),
		controls.GradientSlider("Temperature", "%d K", temperature, 2500, 8500, 50, api.NeutralKelvin, 0x458cff, 0xffcb45, manual),
		controls.GradientSlider("Tint · Green – Magenta", "%+d", tint, -100, 100, 1, 0, 0x46c86a, 0xe557ce, manual),
	}
	return controls.WithReset(e, logic.Filter{}.Parameters(), items)
}
