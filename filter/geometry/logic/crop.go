package logic

import "image"

// Map rounds outward to keep every selected source pixel.
func Map(r image.Rectangle, size image.Point, b image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X*b.Dx()/size.X, r.Min.Y*b.Dy()/size.Y, (r.Max.X*b.Dx()+size.X-1)/size.X, (r.Max.Y*b.Dy()+size.Y-1)/size.Y).Add(b.Min)
}
