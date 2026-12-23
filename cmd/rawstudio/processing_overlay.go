package main

import (
	"math"
	"time"

	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

// The overlay owns a full-window repaint boundary. All drawing uses the
// same logical coordinates, including when the window changes DPI.
type processingOverlay struct {
	widget.WidgetBase
	label        string
	started      time.Time
	closed       bool
	cancelExport func()
}

func newProcessingOverlay(label string) *processingOverlay {
	o := &processingOverlay{label: label}
	o.SetVisible(true)
	o.SetEnabled(true)
	return o
}

func (o *processingOverlay) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := geometry.Sz(c.MaxWidth, c.MaxHeight)
	o.SetBounds(geometry.FromPointSize(geometry.Point{}, size))
	return size
}

// Allow export cancellation even during modal processing.
func (o *processingOverlay) Event(_ widget.Context, e event.Event) bool {
	if k, ok := e.(*event.KeyEvent); ok && k.Key == event.KeyEscape && k.KeyType == event.KeyPress && o.cancelExport != nil {
		o.cancelExport()
	}
	return true
}

func (o *processingOverlay) Draw(ctx widget.Context, c widget.Canvas) {
	if o.closed || o.started.IsZero() || o.Bounds().IsEmpty() {
		return
	}
	b := o.Bounds()
	const diameter, gap, line = 40, 16, 22
	cx := b.Min.X + b.Width()/2
	top := b.Min.Y + (b.Height()-diameter-gap-line)/2
	cy := top + diameter/2
	c.PushClip(b)
	defer c.PopClip()
	c.DrawRect(b, widget.RGBA(0, 0, 0, .64))
	drawSpinner(c, cx, cy, diameter, ctx.Now().Sub(o.started))
	caption := geometry.NewRect(b.Min.X, top+diameter+gap, b.Width(), line)
	c.DrawText(o.label, caption, 14, widget.ColorWhite, false, widget.TextAlignCenter)
	o.SetNeedsRedraw(true)
	if scheduler, ok := ctx.(widget.AnimationScheduler); ok {
		scheduler.ScheduleAnimationFrame()
	} else {
		ctx.InvalidateRect(b)
	}
}

func drawSpinner(c widget.Canvas, cx, cy, diameter float32, elapsed time.Duration) {
	// Rotate a fading trail of dots without using the toolkit's arc painter.
	const dots = 12
	radius := diameter / 16
	orbit := diameter/2 - radius
	phase := elapsed.Seconds() * 2 * math.Pi
	for i := range dots {
		sin, cos := math.Sincos(phase - float64(i)*2*math.Pi/dots)
		center := geometry.Pt(cx+orbit*float32(cos), cy+orbit*float32(sin))
		c.DrawCircle(center, radius, widget.RGBA(1, 1, 1, 1-.075*float32(i)))
	}
}
