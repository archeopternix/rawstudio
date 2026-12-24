package gui

import (
	filters "github.com/archeopternix/go-photofilters"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/effects/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	params := logic.Filter{}.Parameters()
	a := e.Step("creative_vignette")
	c := filters.CreativeVignette{Midpoint: 50}
	if a.Vignette != nil {
		c = *a.Vignette
	}
	change := func(final bool) {
		snapshot := c
		a.Vignette = &snapshot
		a.Enabled = snapshot.Amount != 0
		e.Change(final)
	}
	var items []yui.Component
	items = controls.Fields(e, params[:2]...)
	items = append(items, controls.Percent("Creative vignette", &c.Amount, -100, 0, change), controls.Percent("Midpoint", &c.Midpoint, 0, 50, change))
	items = append(items, controls.Fields(e, params[3])...)
	return controls.WithReset(e, params, items)
}
