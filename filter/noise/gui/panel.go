package gui

import (
	filters "github.com/archeopternix/go-photofilters"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/noise/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	params := logic.Filter{}.Parameters()
	a := e.Step("noise")
	c := filters.NoiseReduction{Color: 25, Detail: 50}
	if a.Noise != nil {
		c = *a.Noise
	}
	enabled := yui.NewValue(a.Enabled)
	change := func(final bool) {
		snapshot := c
		a.Noise = &snapshot
		a.Enabled = snapshot.Luminance != 0 || snapshot.Color != 0
		enabled.Set(a.Enabled)
		e.Change(final)
	}
	items := []yui.Component{
		yui.CheckboxWith("Noise reduction", enabled, yui.CheckboxOptions{OnChange: func(on bool) {
			snapshot := c
			a.Noise = &snapshot
			a.Enabled = on
			e.Change(true)
		}}),
		controls.Percent("Luminance", &c.Luminance, 0, 0, change), controls.Percent("Color", &c.Color, 0, 25, change), controls.Percent("Detail", &c.Detail, 0, 50, change)}
	return controls.WithReset(e, params, items)
}
