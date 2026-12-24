package gui

import (
	filters "github.com/archeopternix/go-photofilters"
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/api/controls"
	"github.com/archeopternix/rawstudio/filter/tonecurve/logic"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"
)

type Panel struct{}

func (Panel) Panel(e api.Editor) yui.Component {
	// Narrow only the slider. Older projects can still replay gamma 0.2–5.
	params := logic.Filter{}.Parameters()
	params[0].Min, params[0].Max = .4, 1.4
	a := e.Step("curve")
	c := filters.IdentityCurve()
	if a.Curve != nil {
		c = *a.Curve
	}
	channel := yui.NewValue(0)
	point := 2
	graph := yui.NewValue[image.Image](curveGraph(c[0], point))
	slider := func() yui.Component {
		value := yui.NewValue(float32(c[channel.Get()][point]))
		return controls.GradientSlider("Point output", "%d%%", value, 0, 100, 1, float32(point*20), 0x151515, 0xffffff, func(final bool) {
			c[channel.Get()][point] = int(value.Get())
			snapshot := c
			a.Curve = &snapshot
			a.Enabled = c != filters.IdentityCurve()
			graph.Set(curveGraph(c[channel.Get()], point))
			e.Change(final)
		})
	}
	output := yui.NewRegion(slider())
	refresh := func() {
		graph.Set(curveGraph(c[channel.Get()], point))
		if err := output.Replace(slider()); err != nil {
			log.Print(err)
		}
	}
	items := []yui.Component{
		yui.DropdownWith("Channel", "Curve channel", []string{"RGB", "Red", "Green", "Blue"}, channel, func(i int, _ string) { channel.Set(i); refresh() }),
		media.ImageViewport(graph, media.ViewportOptions{Label: "Select a curve point", Height: 140, OnPick: func(p image.Point) {
			point = max(0, min(5, int(math.Round(float64(p.X-5)/38))))
			refresh()
		}}),
		output,
	}
	items = append(items, controls.Fields(e, params[0])...)
	return controls.WithReset(e, params, items)
}
func curveGraph(row [6]int, selected int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 201, 141))
	fill := func(r image.Rectangle, c color.RGBA) { draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src) }
	fill(img.Bounds(), color.RGBA{31, 31, 31, 255})
	grid := color.RGBA{65, 65, 65, 255}
	for i := range 6 {
		x, y := 5+38*i, 5+26*i
		fill(image.Rect(x, 5, x+1, 136), grid)
		fill(image.Rect(5, y, 196, y+1), grid)
	}
	white := color.RGBA{232, 232, 232, 255}
	prev := 135
	for x := 0; x <= 190; x++ {
		y := 135 - int(math.Round(130*filters.CurveValue(row, float64(x)/190)))
		if x == 0 {
			prev = y
		}
		fill(image.Rect(x+5, min(y, prev), x+6, max(y, prev)+2), white)
		prev = y
	}
	for i, v := range row {
		x, y := 5+i*38, 135-int(math.Round(1.3*float64(v)))
		c := white
		if i == selected {
			c = color.RGBA{255, 170, 60, 255}
		}
		fill(image.Rect(x-3, y-3, x+4, y+4), c)
	}
	return img
}
