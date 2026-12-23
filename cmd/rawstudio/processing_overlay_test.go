package main

import (
	"testing"
	"time"

	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/widget"
)

type overlayFrame struct {
	widget.Canvas
	dots     []geometry.Point
	caption  geometry.Rect
	backdrop geometry.Rect
}

func (f *overlayFrame) PushClip(geometry.Rect)                   {}
func (f *overlayFrame) PopClip()                                 {}
func (f *overlayFrame) DrawRect(b geometry.Rect, _ widget.Color) { f.backdrop = b }
func (f *overlayFrame) DrawCircle(p geometry.Point, _ float32, _ widget.Color) {
	f.dots = append(f.dots, p)
}
func (f *overlayFrame) DrawText(_ string, b geometry.Rect, _ float32, _ widget.Color, _ bool, _ widget.TextAlign) {
	f.caption = b
}

type overlayClock struct {
	widget.Context
	now    time.Time
	frames int
}

func (c *overlayClock) Now() time.Time          { return c.now }
func (c *overlayClock) ScheduleAnimationFrame() { c.frames++ }

func TestProcessingOverlay(t *testing.T) {
	o := newProcessingOverlay("Applying Rotation")
	clock := &overlayClock{now: time.Unix(1, 0)}
	if !o.Event(clock, nil) {
		t.Fatal("input passed through during delay")
	}
	for _, size := range []geometry.Size{geometry.Sz(1180, 760), geometry.Sz(1677, 931)} {
		o.Layout(clock, geometry.Tight(size))
		o.Draw(clock, nil) // hidden during the delay
		o.started = clock.now
		for i := range 60 {
			clock.now = o.started.Add(time.Duration(i) * time.Second / 60)
			f := new(overlayFrame)
			o.Draw(clock, f)
			if len(f.dots) != 12 || f.backdrop != o.Bounds() {
				t.Fatal("incomplete frame", i)
			}
			if f.caption.Min.Y != size.Height/2+17 || f.caption.Width() != size.Width {
				t.Fatal("caption misplaced", f.caption)
			}
			for _, p := range f.dots {
				dx, dy := p.X-size.Width/2, p.Y-(size.Height/2-19)
				if dx*dx+dy*dy > 17.51*17.51 || p.Y+2.5 > f.caption.Min.Y-16 {
					t.Fatal("dot outside spinner", i, p)
				}
			}
		}
		o.started = time.Time{}
	}
	if clock.frames != 120 {
		t.Fatal("missing animation requests", clock.frames)
	}
	o.started = clock.now
	o.closed = true
	o.Draw(clock, nil)
}
