package gui

import (
	yui "github.com/archeopternix/goyui"
	"github.com/archeopternix/goyui/media"
	"github.com/archeopternix/rawstudio/filter/api"
	"github.com/archeopternix/rawstudio/filter/geometry/logic"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"golang.org/x/image/draw"
	"image"
	"image/color"
	"math"
)

type overlay struct {
	*primitives.ImageWidget
	editor                    api.Editor
	record                    func(image.Rectangle)
	src                       image.Image
	view                      yui.Value[media.ViewportState]
	frame, clip, initial      image.Rectangle
	background                *image.RGBA
	raster                    *image.RGBA
	start, handle, pan        image.Point
	dragging, panning, sample bool
}

func (CropPanel) Canvas(e api.Editor, src image.Image, view yui.Value[media.ViewportState], record func(image.Rectangle)) yui.Component {
	return yui.Native(func() widget.Widget {
		return &overlay{ImageWidget: primitives.Image(nil).Alt("Crop frame"), editor: e, src: src, view: view, record: record}
	})
}

// SampleCanvas draws a fresh selection on each drag using the crop viewport transform.
func SampleCanvas(e api.Editor, src image.Image, view yui.Value[media.ViewportState], record func(image.Rectangle)) yui.Component {
	return yui.Native(func() widget.Widget {
		return &overlay{ImageWidget: primitives.Image(nil).Alt("Sky sample"), editor: e, src: src, view: view, record: record, sample: true}
	})
}

type unsubscribe func()

func (u unsubscribe) Unbind() { u() }
func (o *overlay) Mount(ctx widget.Context) {
	o.AddBinding(unsubscribe(o.view.SubscribeForever(func(media.ViewportState) { o.SetNeedsRedraw(true); ctx.Invalidate() })))
}
func (o *overlay) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Constrain(geometry.Sz(c.MaxWidth, c.MaxHeight))
	o.SetBounds(geometry.FromPointSize(o.Bounds().Min, size))
	return size
}
func (o *overlay) selection() image.Rectangle {
	if o.editor.Crop.Empty() {
		return image.Rectangle{Max: o.editor.Size}
	}
	return *o.editor.Crop
}
func point(p geometry.Point) image.Point { return image.Pt(int(p.X), int(p.Y)) }
func (o *overlay) bounds() image.Rectangle {
	return image.Rectangle{Max: image.Pt(int(o.Bounds().Width()), int(o.Bounds().Height()))}
}
func (o *overlay) extent(v media.ViewportState) image.Rectangle {
	size := o.src.Bounds().Size()
	box := o.bounds()
	z := v.Zoom
	if z == 0 {
		z = min(float64(box.Dx())/float64(size.X), float64(box.Dy())/float64(size.Y))
	}
	size = image.Pt(max(1, int(math.Round(float64(size.X)*z))), max(1, int(math.Round(float64(size.Y)*z))))
	p := box.Size().Sub(size).Div(2).Add(v.Pan)
	return image.Rectangle{Min: p, Max: p.Add(size)}
}

var handles = []image.Point{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}, {0, -1}, {1, 0}, {0, 1}, {-1, 0}}

func location(r image.Rectangle, h image.Point) image.Point {
	return r.Min.Add(image.Pt((1+h.X)*r.Dx()/2, (1+h.Y)*r.Dy()/2))
}
func (o *overlay) Draw(_ widget.Context, c widget.Canvas) {
	f := o.extent(o.view.Get())
	clip := f.Intersect(o.bounds())
	if clip.Empty() {
		return
	}
	o.record(clip)
	if f != o.frame || clip != o.clip {
		o.frame, o.clip = f, clip
		o.background = image.NewRGBA(image.Rectangle{Max: clip.Size()})
		draw.ApproxBiLinear.Scale(o.background, f.Sub(clip.Min), o.src, o.src.Bounds(), draw.Src, nil)
	}
	// Composite in one bitmap because the GPU can batch images separately from rectangles.
	o.raster = image.NewRGBA(o.background.Bounds())
	copy(o.raster.Pix, o.background.Pix)
	offset := point(o.Bounds().Min)
	c.PushClip(o.Bounds())
	defer c.PopClip()
	p := offset.Add(clip.Min)

	fill := func(x, y, w, h int, col widget.Color) {
		if w > 0 && h > 0 {
			rect := image.Rect(x, y, x+w, y+h).Sub(clip.Min)
			draw.Draw(o.raster, rect, image.NewUniform(color.NRGBA{R: uint8(col.R * 255), G: uint8(col.G * 255), B: uint8(col.B * 255), A: uint8(col.A * 255)}), image.Point{}, draw.Over)
		}
	}
	r := logic.Map(o.selection(), o.editor.Size, f)
	if o.sample {
		if !o.editor.Crop.Empty() {
			for _, x := range []int{r.Min.X, r.Max.X - 1} {
				fill(x, r.Min.Y, 1, r.Dy(), widget.ColorWhite)
			}
			for _, y := range []int{r.Min.Y, r.Max.Y - 1} {
				fill(r.Min.X, y, r.Dx(), 1, widget.ColorWhite)
			}
		}
		c.DrawImage(o.raster, geometry.Pt(float32(p.X), float32(p.Y)))
		return
	}
	shade := widget.Color{A: .56}
	fill(f.Min.X, f.Min.Y, f.Dx(), r.Min.Y-f.Min.Y, shade)
	fill(f.Min.X, r.Max.Y, f.Dx(), f.Max.Y-r.Max.Y, shade)
	fill(f.Min.X, r.Min.Y, r.Min.X-f.Min.X, r.Dy(), shade)
	fill(r.Max.X, r.Min.Y, f.Max.X-r.Max.X, r.Dy(), shade)
	for i := 0; i <= 3; i++ {
		col := widget.ColorWhite
		if i == 1 || i == 2 {
			col.A = .45
		}
		fill(r.Min.X+i*(r.Dx()-1)/3, r.Min.Y, 1, r.Dy(), col)
		fill(r.Min.X, r.Min.Y+i*(r.Dy()-1)/3, r.Dx(), 1, col)
	}
	for _, h := range handles {
		p := location(r, h)
		fill(p.X-5, p.Y-5, 11, 11, widget.Color{A: .8})
		fill(p.X-4, p.Y-4, 9, 9, widget.ColorWhite)
	}
	c.DrawImage(o.raster, geometry.Pt(float32(p.X), float32(p.Y)))
}
func (o *overlay) Event(ctx widget.Context, e event.Event) bool {
	v := o.view.Get()
	f := o.extent(v)
	switch m := e.(type) {
	case *event.WheelEvent:
		if o.dragging || m.Delta.Y == 0 {
			return false
		}
		p := point(m.Position.Sub(o.Bounds().Min))
		if !p.In(o.bounds()) {
			return false
		}
		factor := 1.2
		if m.Delta.Y > 0 {
			factor = 1 / factor
		}
		v.Zoom = max(.01, min(64, float64(f.Dx())*factor/float64(o.src.Bounds().Dx())))
		n := o.extent(v)
		d := p.Sub(f.Min)
		v.Pan = v.Pan.Add(p.Sub(n.Min)).Sub(image.Pt(d.X*n.Dx()/f.Dx(), d.Y*n.Dy()/f.Dy()))
		o.view.Set(v)
		return true
	case *event.MouseEvent:
		if !o.dragging {
			p := point(m.Position.Sub(o.Bounds().Min))
			if !m.IsPress() || !m.IsLeftButton() || !p.In(o.bounds()) {
				return false
			}
			o.initial, o.start, o.pan = o.selection(), p, v.Pan
			r := logic.Map(o.initial, o.editor.Size, f)
			o.handle, o.panning = image.Point{}, !p.In(r)
			best := 121
			for _, h := range handles {
				d := location(r, h).Sub(p)
				if dist := d.X*d.X + d.Y*d.Y; dist < best {
					best, o.handle, o.panning = dist, h, false
				}
			}
			if o.sample {
				if !p.In(f) {
					return false
				}
				o.panning = false
			}
			o.dragging = true
			if pc, ok := ctx.(widget.PointerCapturer); ok {
				pc.CapturePointer(o)
			}
			return true
		}
		if m.IsRelease() && m.IsLeftButton() {
			o.dragging = false
			if pc, ok := ctx.(widget.PointerCapturer); ok {
				pc.ReleasePointer(o)
			}
			if !o.panning && (o.selection() != o.initial || o.sample && !o.editor.Crop.Empty()) {
				o.editor.Change(true)
			}
			return true
		}
		if m.IsMove() {
			d := point(m.GlobalPosition.Sub(o.ScreenBounds().Min)).Sub(o.start)
			if o.sample {
				end := o.start.Add(d)
				r := image.Rect(o.start.X, o.start.Y, end.X, end.Y).Intersect(f)
				if !r.Empty() {
					*o.editor.Crop = logic.Map(r.Sub(f.Min), f.Size(), image.Rectangle{Max: o.editor.Size})
				}
				o.SetNeedsRedraw(true)
				ctx.Invalidate()
			} else if o.panning {
				v.Pan = o.pan.Add(d)
				o.view.Set(v)
			} else {
				size := o.editor.Size
				r := logic.Drag(o.initial, o.handle, image.Pt(d.X*size.X/f.Dx(), d.Y*size.Y/f.Dy()), size)
				if r.Size() == size {
					r = image.Rectangle{}
				}
				*o.editor.Crop = r
				o.SetNeedsRedraw(true)
				ctx.Invalidate()
			}
			return true
		}
	}
	return false
}
