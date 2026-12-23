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

type CropPanel struct{}
type RotationPanel struct{ Left, Right image.Image }

func (CropPanel) Panel(e api.Editor) yui.Component {
	return yui.Box(yui.BoxStyle{Gap: 10, Align: yui.Stretch},
		yui.Button("Detect black borders").OnClick(e.Detect),
		yui.Text("Drag corners to keep proportions.").Helper(),
		yui.Text("Drag outside the frame to pan.").Helper(),
		yui.Button("Reset").Secondary().OnClick(func() { *e.Crop = image.Rectangle{}; e.Change(true) }))
}

func (p RotationPanel) Panel(e api.Editor) yui.Component {
	a := e.Step("rotate")
	auto := yui.NewValue(a.Autoscale == nil || *a.Autoscale)
	base := a.Amount
	fine := yui.NewValue(float32(0))
	text := yui.NewValue(fmt.Sprintf("%.2f", a.Amount))
	set := func(x float64, final bool) {
		x = math.Round(x*100) / 100
		if x > 180 {
			x -= 360
		} else if x < -180 {
			x += 360
		}
		v := auto.Get()
		a.Amount, a.Enabled, a.Autoscale = x, x != 0, &v
		a.SwapAxes = math.Abs(x) > 45 && math.Abs(x) < 135
		text.Set(fmt.Sprintf("%.2f", x))
		if v && x == 0 {
			a.Autoscale = nil
		}
		e.Change(final)
	}
	absolute := func(x float64) {
		base = max(-180, min(180, x))
		fine.Set(0)
		set(base, true)
	}
	turn := func(delta float64) {
		base = math.Mod(base+delta+540, 360) - 180
		set(base+float64(fine.Get()), true)
	}
	adjust := func(v float32, final bool) { set(base+float64(v), final) }
	button := func(icon image.Image, label, tip string, delta float64) yui.Component {
		b := yui.Button(label).Icon(icon).Style(yui.ButtonStyle{IconSize: 18, Gap: 6, Height: 32}).OnClick(func() { turn(delta) })
		return yui.Expanded(yui.Tooltip(b, tip, yui.TooltipOptions{}))
	}
	items := []yui.Component{
		yui.Box(yui.BoxStyle{Horizontal: true, Gap: 6}, button(p.Left, "−90°", "Rotate counterclockwise", -90), button(p.Right, "+90°", "Rotate clockwise", 90)),
		yui.Button("Auto Straighten").OnClick(func() {
			e.AutoStraighten(func(correction float64) {
				base = math.Round(a.Amount/90) * 90
				fine.Set(float32(correction))
				set(base+correction, true)
			})
		}),
	}
	zero := float32(0)
	items = append(items, yui.Separator(), yui.Text("Rotation (°)").Helper(),
		yui.Box(yui.BoxStyle{Horizontal: true, Gap: 4},
			yui.Button("−").Small().OnClick(func() { absolute(a.Amount - .01) }),
			yui.Expanded(yui.TextField("Degrees").HideLabel().Bind(text).OnSubmit(func(s string) {
				x, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
				if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
					text.Set(fmt.Sprintf("%.2f", a.Amount))
					return
				}
				absolute(x)
			})),
			yui.Button("+").Small().OnClick(func() { absolute(a.Amount + .01) })),
		yui.SliderWithOptions("Fine rotation (±5°)", -5, 5, .01, fine, yui.SliderOptions{Wheel: true, Reset: &zero, OnChange: func(v float32) { adjust(v, false) }, OnEnd: func(v float32) { adjust(v, true) }, OnCancel: func(v float32) { adjust(v, true) }}),
		yui.CheckboxWith("Autoscale", auto, yui.CheckboxOptions{OnChange: func(v bool) {
			a.Autoscale = &v
			if v && a.Amount == 0 {
				a.Autoscale = nil
			}
			e.Change(true)
		}}))
	params := logic.RotationFilter{}.Parameters()
	items = append(items, controls.Fields(e, params[2], params[3])...)
	items = append(items, yui.Button("Reset").OnClick(func() {
		for _, p := range params {
			*e.Step(p.Default.Type) = p.Default
		}
		e.Refresh()
		e.Change(true)
	}))
	return yui.Box(yui.BoxStyle{Gap: 10, Align: yui.Stretch}, items...)
}
