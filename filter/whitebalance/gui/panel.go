package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/whitebalance/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	a := e.Step("white_balance")
	initial := api.Balance{Kelvin: api.NeutralKelvin}
	if a.Balance != nil {
		initial = *a.Balance
	}
	temperature, tint := yui.NewValue(float32(initial.Kelvin)), yui.NewValue(float32(initial.Tint))
	update := func(final bool) {
		b := api.Balance{Kelvin: int(temperature.Get()), Tint: int(tint.Get())}
		a.Enabled = b.Kelvin != api.NeutralKelvin || b.Tint != 0
		a.Balance = &b
		e.Change(final)
	}
	items := []yui.Component{
		yui.Button("Pick neutral point").Secondary().OnClick(e.PickBalance),
		yui.Button("Auto White Balance").OnClick(func() { e.Analyze("white_balance") }),
		controls.GradientSlider("Temperature", "%d K", temperature, 2500, 8500, 50, api.NeutralKelvin, 0x458cff, 0xffcb45, update),
		controls.GradientSlider("Tint · Green – Magenta", "%+d", tint, -100, 100, 1, 0, 0x46c86a, 0xe557ce, update),
	}
	return controls.WithReset(e, logic.Filter{}.Parameters(), items)
}
