package logic

import (
	"context"
	filters "github.com/archeopternix/go-photofilters"
	"image"
)

// Detect prefers exact opaque black borders. Statistical detection also
// handles scanned frames with grain or uneven illumination.
func Detect(ctx context.Context, src image.Image) (filters.FrameEstimate, error) {
	b := src.Bounds()
	cfg := filters.DefaultBlackFrameConfig()
	cfg.Safety = 0
	cfg.DetectGray = false
	estimate, err := filters.DetectBlackFrame(ctx, src, cfg)
	if err != nil {
		return estimate, err
	}
	// A flat interior supplies no texture for the statistical detector.
	// Stop at the first non-black pixel, rejecting unbounded dark areas.
	edge := func(start, along, in image.Point, length, depth int) int {
		for n := 0; n <= depth/4; n++ {
			if ctx.Err() != nil {
				return 0
			}
			p := start.Add(in.Mul(n))
			for i := 0; i < length; i++ {
				r, g, b, a := src.At(p.X, p.Y).RGBA()
				if a != 65535 || r|g|b != 0 {
					return n
				}
				p = p.Add(along)
			}
		}
		return 0
	}
	x, y := image.Pt(1, 0), image.Pt(0, 1)
	r := estimate.Rect
	if r.Min.X == b.Min.X {
		r.Min.X += edge(b.Min, y, x, b.Dy(), b.Dx())
	}
	if r.Min.Y == b.Min.Y {
		r.Min.Y += edge(b.Min, x, y, b.Dx(), b.Dy())
	}
	if r.Max.X == b.Max.X {
		r.Max.X -= edge(image.Pt(b.Max.X-1, b.Min.Y), y, x.Mul(-1), b.Dy(), b.Dx())
	}
	if r.Max.Y == b.Max.Y {
		r.Max.Y -= edge(image.Pt(b.Min.X, b.Max.Y-1), x, y.Mul(-1), b.Dx(), b.Dy())
	}
	if r != estimate.Rect {
		estimate.Rect = r
		estimate.Warnings = nil
		if estimate.Confidence == 0 {
			estimate.Confidence = 1
		}
	}
	return estimate, ctx.Err()
}

func Crop(rect image.Rectangle) (filters.Filter, error) {
	return filters.NewCrop(filters.CropConfig{Rect: rect})
}

// Map rounds outward to keep every selected source pixel.
func Map(r image.Rectangle, size image.Point, b image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X*b.Dx()/size.X, r.Min.Y*b.Dy()/size.Y, (r.Max.X*b.Dx()+size.X-1)/size.X, (r.Max.Y*b.Dy()+size.Y-1)/size.Y).Add(b.Min)
}
