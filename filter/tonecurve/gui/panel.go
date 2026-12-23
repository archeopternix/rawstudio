package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/tonecurve/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	// Narrow only the slider. Older projects can still replay gamma 0.2–5.
	params := logic.Filter{}.Parameters()
	params[0].Min, params[0].Max = .4, 1.4
	return controls.WithReset(e, params, controls.Fields(e, params...))
}
