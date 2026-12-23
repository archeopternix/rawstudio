package gui

import (
	"fmt"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/geometry/logic"
	"image"
	"math"
	"strconv"
	"strings"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	a := e.Step("rotate")
	auto := yui.NewValue(a.Autoscale == nil || *a.Autoscale)
	angle := yui.NewValue(float32(a.Amount))
	text := yui.NewValue(fmt.Sprintf("%.2f", a.Amount))
	set := func(x float64, final bool) {
		x = math.Round(max(-180, min(180, x))*100) / 100
		v := auto.Get()
		a.Amount, a.Enabled, a.Autoscale = x, x != 0, &v
		if x == 0 && v {
			a.Autoscale = nil
		}
		angle.Set(float32(x))
		text.Set(fmt.Sprintf("%.2f", x))
		if e.Editing {
			e.EditCrop(false)
		} else {
			e.Change(final)
		}
	}
	label := "Edit crop"
	if e.Editing {
		label = "Finish crop"
	}
	items := []yui.Component{
		yui.Button("Detect black borders").OnClick(e.Detect),
		yui.Button(label).OnClick(func() { e.EditCrop(!e.Editing) }),
		yui.Button("Reset crop").Secondary().Small().OnClick(func() { *e.Crop = image.Rectangle{}; e.Change(true) }),
	}
	if e.Editing {
		items = append(items, yui.Text("Drag corners to keep proportions.").Helper(), yui.Text("Drag outside the frame to pan.").Helper())
	}
	zero := float32(0)
	items = append(items, yui.Separator(), yui.Text("Rotation (°)").Helper(),
		yui.Box(yui.BoxStyle{Horizontal: true, Gap: 4},
			yui.Button("−").Small().OnClick(func() { set(a.Amount-.01, true) }),
			yui.Expanded(yui.TextField("Degrees").HideLabel().Bind(text).OnSubmit(func(s string) {
				x, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
				if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
					text.Set(fmt.Sprintf("%.2f", a.Amount))
					return
				}
				set(x, true)
			})),
			yui.Button("+").Small().OnClick(func() { set(a.Amount+.01, true) })),
		yui.SliderWithOptions("Rotation", -180, 180, .01, angle, yui.SliderOptions{Wheel: true, Reset: &zero, OnChange: func(v float32) { set(float64(v), false) }, OnEnd: func(v float32) { set(float64(v), true) }, OnCancel: func(v float32) { set(float64(v), true) }}),
		yui.CheckboxWith("Autoscale", auto, yui.CheckboxOptions{OnChange: func(v bool) {
			a.Autoscale = &v
			if v && a.Amount == 0 {
				a.Autoscale = nil
			}
			e.Change(true)
		}}),
		yui.Button("Reset rotation").Small().Secondary().OnClick(func() { auto.Set(true); set(0, true) }))
	params := logic.Filter{}.Parameters()
	items = append(items, controls.Fields(e, params[1], params[3], params[4])...)
	items = append(items, yui.Button("Reset geometry").OnClick(func() {
		*e.Crop = image.Rectangle{}
		for _, p := range params {
			*e.Step(p.Default.Type) = p.Default
		}
		e.EditCrop(false)
	}))
	return yui.Box(yui.BoxStyle{Gap: 10, Align: yui.Stretch}, items...)
}
