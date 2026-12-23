package logic

import (
	"image"
	"math"
)

// A handle is a direction in {-1,0,1}². The center translates the frame.
func Drag(r image.Rectangle, h, d, size image.Point) image.Rectangle {
	clamp := func(v, lo, hi int) int { return max(lo, min(hi, v)) }
	if h == (image.Point{}) {
		return r.Add(image.Pt(clamp(d.X, -r.Min.X, size.X-r.Max.X), clamp(d.Y, -r.Min.Y, size.Y-r.Max.Y)))
	}
	if h.X != 0 && h.Y != 0 {
		anchor := r.Min
		limit := size.Sub(anchor)
		if h.X < 0 {
			anchor.X = r.Max.X
			limit.X = anchor.X
		}
		if h.Y < 0 {
			anchor.Y = r.Max.Y
			limit.Y = anchor.Y
		}
		w, t := float64(r.Dx()), float64(r.Dy())
		// Project the pointer movement onto the diagonal through the fixed corner.
		k := 1 + (float64(d.X*h.X)*w+float64(d.Y*h.Y)*t)/(w*w+t*t)
		k = min(float64(limit.X)/w, float64(limit.Y)/t, max(k, 1/min(w, t)))
		end := anchor.Add(image.Pt(h.X*max(1, int(math.Round(k*w))), h.Y*max(1, int(math.Round(k*t)))))
		return image.Rectangle{Min: anchor, Max: end}.Canon()
	}
	if h.X < 0 {
		r.Min.X = clamp(r.Min.X+d.X, 0, r.Max.X-1)
	}
	if h.X > 0 {
		r.Max.X = clamp(r.Max.X+d.X, r.Min.X+1, size.X)
	}
	if h.Y < 0 {
		r.Min.Y = clamp(r.Min.Y+d.Y, 0, r.Max.Y-1)
	}
	if h.Y > 0 {
		r.Max.Y = clamp(r.Max.Y+d.Y, r.Min.Y+1, size.Y)
	}
	return r
}
