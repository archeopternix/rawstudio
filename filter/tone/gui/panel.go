package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	exposure "github.com/archeopternix/rawstudio/filter/exposure/logic"
	"github.com/archeopternix/rawstudio/filter/tone/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	ev := exposure.Filter{}.Parameters()
	tone := logic.Filter{}.Parameters()
	items := []yui.Component{yui.Button("Auto Tune").OnClick(e.AutoTune)}
	items = append(items, controls.Fields(e, ev...)...)
	items = append(items, yui.Separator())
	items = append(items, controls.Fields(e, tone[:len(tone)-1]...)...)
	return controls.WithReset(e, append(ev, tone...), items)
}
