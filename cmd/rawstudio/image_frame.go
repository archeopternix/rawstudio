package main

import (
	"image"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// The viewport reports the actual sampled rectangle after fitting, panning
// and clipping. Draw outside its clip so the border never hides image pixels.
type imageFrame struct {
	visible image.Rectangle
}

func (f *imageFrame) record(visible image.Rectangle) { f.visible = visible }

func framedViewport(src yui.ReadonlyValue[image.Image], opts media.ViewportOptions) yui.Component {
	f := &imageFrame{}
	opts.Overlay = func(_ widget.Canvas, frame, box image.Rectangle) {
		f.record(frame.Intersect(box).Sub(box.Min))
	}
	return f.wrap(media.ImageViewport(src, opts))
}

func (f *imageFrame) wrap(content yui.Component) yui.Component {
	padded := yui.Box(yui.BoxStyle{Align: yui.Stretch, PaddingX: 1, PaddingY: 1}, yui.Expanded(content))
	return yui.WrapNative(padded, func(child widget.Widget) widget.Widget {
		return &framedPane{Pane: yui.Slot(child), frame: f}
	})
}

type framedPane struct {
	*yui.Pane
	frame *imageFrame
}

func (p *framedPane) Draw(ctx widget.Context, c widget.Canvas) {
	p.frame.visible = image.Rectangle{}
	p.Pane.Draw(ctx, c)
	r := p.frame.visible
	if r.Empty() {
		return
	}
	// The padded viewport starts one pixel inside the pane on each axis.
	x := p.Bounds().Min.X + float32(r.Min.X)
	y := p.Bounds().Min.Y + float32(r.Min.Y)
	w, h := float32(r.Dx()), float32(r.Dy())
	grey := widget.RGBA(.5, .5, .5, 1)
	c.DrawRect(geometry.NewRect(x, y, w+2, 1), grey)
	c.DrawRect(geometry.NewRect(x, y+h+1, w+2, 1), grey)
	c.DrawRect(geometry.NewRect(x, y+1, 1, h), grey)
	c.DrawRect(geometry.NewRect(x+w+1, y+1, 1, h), grey)
}
