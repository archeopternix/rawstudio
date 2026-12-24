package gui

import (
	filters "github.com/archeopternix/go-photofilters"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/hsl/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	params := logic.Filter{}.Parameters()
	a := e.Step("hsl")
	c := filters.HSL{}
	if a.HSL != nil {
		c = *a.HSL
	}
	change := func(final bool) {
		snapshot := c
		a.HSL = &snapshot
		a.Enabled = snapshot != (filters.HSL{})
		e.Change(final)
	}
	var items []yui.Component
	for axis, label := range []string{"Hue", "Saturation", "Luminance"} {
		items = append(items, yui.Text(label).Bold())
		for i, name := range []string{"Red", "Orange", "Yellow", "Green", "Aqua", "Blue", "Purple", "Magenta"} {
			items = append(items, controls.Percent(name, &c[i][axis], -100, 0, change))
		}
	}
	return controls.WithReset(e, params, items)
}
