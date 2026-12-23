package main

import (
	"image"
	"testing"

	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

type frameCanvas struct {
	widget.Canvas
	offset geometry.Point
	stack  []geometry.Point
	pixels geometry.Rect
	lines  []geometry.Rect
}

func (c *frameCanvas) PushTransform(p geometry.Point) {
	c.stack = append(c.stack, c.offset)
	c.offset = c.offset.Add(p)
}
func (c *frameCanvas) PopTransform() {
	i := len(c.stack) - 1
	c.offset = c.stack[i]
	c.stack = c.stack[:i]
}
func (c *frameCanvas) TransformOffset() geometry.Point  { return c.offset }
func (c *frameCanvas) ScreenOriginBase() geometry.Point { return geometry.Point{} }
func (c *frameCanvas) PushClip(geometry.Rect)           {}
func (c *frameCanvas) PopClip()                         {}
func (c *frameCanvas) ClipBounds() geometry.Rect        { return geometry.NewRect(0, 0, 2000, 2000) }
func (c *frameCanvas) DrawRect(r geometry.Rect, _ widget.Color) {
	c.lines = append(c.lines, geometry.FromPointSize(r.Min.Add(c.offset), r.Size()))
}
func (c *frameCanvas) DrawCircle(geometry.Point, float32, widget.Color) {}
func (c *frameCanvas) DrawImage(im image.Image, p geometry.Point) {
	b := im.Bounds()
	c.pixels = geometry.FromPointSize(p.Add(c.offset), geometry.Sz(float32(b.Dx()), float32(b.Dy())))
}

func TestImageFrameTouchesVisiblePixels(t *testing.T) {
	for _, size := range []image.Point{{512, 768}, {490, 737}, {737, 490}} {
		src := yui.NewValue[image.Image](image.NewRGBA(image.Rectangle{Max: size}))
		view := yui.NewValue(media.ViewportState{})
		compare := yui.NewValue[image.Image](nil)
		node, err := framedViewport(src, media.ViewportOptions{View: view, Compare: compare}).Build()
		if err != nil {
			t.Fatal(err)
		}
		pane, err := node.Native(yui.Fluent)
		if err != nil {
			t.Fatal(err)
		}
		ctx := widget.NewContext()
		for _, area := range []geometry.Size{geometry.Sz(584, 854), geometry.Sz(700, 501)} {
			if area.Width == 700 {
				compare.Set(src.Get())
			}
			pane.Layout(ctx, geometry.Tight(area))
			for _, v := range []media.ViewportState{{}, {Zoom: 1}, {Zoom: 2, Pan: image.Pt(50, -35)}} {
				view.Set(v)
				c := &frameCanvas{}
				pane.Draw(ctx, c)
				r := c.pixels
				if compare.Get() != nil && len(c.lines) == 5 {
					c.lines = c.lines[1:]
				} // divider precedes the shared frame
				if r.IsEmpty() || len(c.lines) != 4 {
					t.Fatalf("image %v, borders %v", r, c.lines)
				}
				x, y, w, h := r.Min.X, r.Min.Y, r.Width(), r.Height()
				if v.Zoom == 0 && w < area.Width-3 && h < area.Height-3 {
					t.Fatalf("undersized fit %v in %v", r, area)
				}
				for i, want := range []geometry.Rect{
					geometry.NewRect(x-1, y-1, w+2, 1), geometry.NewRect(x-1, y+h, w+2, 1),
					geometry.NewRect(x-1, y, 1, h), geometry.NewRect(x+w, y, 1, h),
				} {
					if c.lines[i] != want {
						t.Fatalf("image %v, border %v, want %v", r, c.lines[i], want)
					}
				}
			}
		}
	}
}
