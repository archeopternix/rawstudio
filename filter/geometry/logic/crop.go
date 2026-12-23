package logic

import (
	"context"
	"image"

	filters "github.com/archeopternix/go-photofilters"
)

func Detect(ctx context.Context, src image.Image) (filters.FrameEstimate, error) {
	return filters.DetectScanFrame(ctx, src)
}
func ScanCrop(r, b image.Rectangle) image.Rectangle { return filters.ScanCrop(r, b) }
func Crop(rect image.Rectangle) (filters.Filter, error) {
	return filters.NewCrop(filters.CropConfig{Rect: rect})
}

// Map rounds outward to keep every selected source pixel.
func Map(r image.Rectangle, size image.Point, b image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X*b.Dx()/size.X, r.Min.Y*b.Dy()/size.Y, (r.Max.X*b.Dx()+size.X-1)/size.X, (r.Max.Y*b.Dy()+size.Y-1)/size.Y).Add(b.Min)
}
