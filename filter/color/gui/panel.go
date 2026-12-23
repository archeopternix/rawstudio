package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/color/logic"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	params := logic.Filter{}.Parameters()
	items := controls.Fields(e, params[0], params[1])
	items = append(items, yui.Separator(), yui.Button("Correct Color Cast").OnClick(func() { e.Analyze("color_cast") }))
	a := e.Step("color_cast")
	var offsets [3]int
	if a.Cast != nil {
		offsets = *a.Cast
	}
	for i, axis := range []struct {
		label       string
		left, right uint32
	}{
		{"Cyan – Red", 0x38d2df, 0xf05454},
		{"Magenta – Green", 0xe557ce, 0x46c86a},
		{"Yellow – Blue", 0xffcb45, 0x458cff},
	} {
		value := yui.NewValue(float32(offsets[i]))
		items = append(items, controls.GradientSlider(axis.label, "%+d", value, -100, 100, 1, 0, axis.left, axis.right, func(final bool) {
			offsets[i] = int(value.Get())
			snapshot := offsets
			a.Cast = &snapshot
			a.Enabled = snapshot != [3]int{}
			e.Change(final)
		}))
	}
	return controls.WithReset(e, params, items)
}
